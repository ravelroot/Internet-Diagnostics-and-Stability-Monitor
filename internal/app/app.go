package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/model"
	"sismo/internal/monitor"
	"sismo/internal/netinfo"
	"sismo/internal/probe"
	"sismo/internal/remedy"
	"sismo/internal/report"
	"sismo/internal/speedtest"
	"sismo/internal/store"
	"sismo/internal/traffic"
)

const (
	pageSize       = 50
	remedyHistory  = 30
	checkPings     = 12
	checkInterval  = 120 * time.Millisecond
	checkTimeout   = 900 * time.Millisecond
	settleTimeout  = 40 * time.Second
	settleInterval = time.Second
	saveTimeout    = 10 * time.Second
	checkAddress   = "1.1.1.1"
)

type Host struct {
	Elevated   bool
	Elevate    func() error
	ReportsDir func() (string, error)
	Open       func(string) error
	Reveal     func(string) error
	Theme      func(string)
}

type Config struct {
	Version string
	Store   *store.Store
	Network netinfo.Source
	Pinger  probe.Pinger
	Speed   monitor.SpeedRunner
	Engine  *monitor.Engine
	Sampler *monitor.Sampler
	Shell   remedy.Shell
	Host    Host
	Emit    func(event string, payload any)
	Log     *slog.Logger
}

type App struct {
	Config
	methods map[string]func(context.Context, json.RawMessage) (any, error)

	mutex       sync.Mutex
	settings    model.Settings
	cancelSpeed context.CancelFunc
	stopTraffic func()
	exported    map[string]bool
	fixing      sync.Mutex
}

var (
	errBusySpeed  = errors.New("espere o teste atual terminar")
	errBusyFixing = errors.New("espere a correção atual terminar")
	errMeasuring  = errors.New("espere o diagnóstico terminar: essa correção derruba a internet por alguns segundos")
	errParameters = errors.New("pedido inválido")
	errUnexpected = errors.New("algo deu errado. O detalhe ficou registrado no arquivo de log")
)

func New(ctx context.Context, c Config) (*App, error) {
	a := &App{Config: c, exported: map[string]bool{}}
	settings, err := c.Store.Settings(ctx)
	if err != nil {
		return nil, err
	}
	a.settings = settings
	a.Engine.Settings = a.currentSettings
	a.Engine.OnLive = func(l monitor.Live) { a.Emit("session.live", l) }
	a.Engine.OnDone = func(r analysis.Report) { a.Emit("session.done", r) }
	if err := a.Engine.Recover(ctx); err != nil {
		return nil, err
	}
	if _, err := c.Store.Purge(ctx, time.Now().AddDate(0, 0, -settings.RetentionDays)); err != nil {
		c.Log.Warn("limpeza do histórico", "erro", err)
	}
	a.bind()
	return a, nil
}

func (a *App) Close() {
	a.mutex.Lock()
	cancel, stop := a.cancelSpeed, a.stopTraffic
	a.stopTraffic = nil
	a.mutex.Unlock()
	if cancel != nil {
		cancel()
	}
	if stop != nil {
		stop()
	}
	if err := a.Engine.Stop(); err != nil && !errors.Is(err, monitor.ErrIdle) {
		a.Log.Error("encerrar diagnóstico", "erro", err)
	}
}

func (a *App) currentSettings() model.Settings {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	return a.settings
}

func (a *App) Call(ctx context.Context, method string, params json.RawMessage) (any, error) {
	handler, ok := a.methods[method]
	if !ok {
		return nil, a.explain(method, errParameters)
	}
	result, err := handler(ctx, params)
	if err != nil {
		return nil, a.explain(method, err)
	}
	return result, nil
}

func (a *App) explain(method string, err error) error {
	known := []error{monitor.ErrBusy, monitor.ErrIdle, netinfo.ErrOffline, store.ErrNotFound, remedy.ErrNeedsAdmin, remedy.ErrNoAdapter,
		remedy.ErrInvalidTarget, remedy.ErrNotUndoable, remedy.ErrUnknown, errBusySpeed, errBusyFixing, errMeasuring, errParameters}
	for _, k := range known {
		if errors.Is(err, k) {
			return friendly(capitalize(k.Error()) + ".")
		}
	}
	a.Log.Error("falha", "pedido", method, "erro", err)
	var shown friendly
	if errors.As(err, &shown) {
		return shown
	}
	return friendly(capitalize(errUnexpected.Error()) + ".")
}

type friendly string

func (f friendly) Error() string { return string(f) }

func handle[P, R any](work func(context.Context, P) (R, error)) func(context.Context, json.RawMessage) (any, error) {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var params P
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &params); err != nil {
				return nil, errParameters
			}
		}
		return work(ctx, params)
	}
}

type (
	none struct{}
	byID struct{ ID int64 }
	page struct{ Offset int }
	boot struct {
		Version  string            `json:"version"`
		Elevated bool              `json:"elevated"`
		Settings model.Settings    `json:"settings"`
		Adapter  *model.Adapter    `json:"adapter"`
		Live     *monitor.Live     `json:"live"`
		Last     *model.Session    `json:"last"`
		Speed    []model.SpeedTest `json:"speed"`
	}
	startSpeed   struct{ Mode string }
	startSession struct{ Seconds int }
	speedResult  struct {
		Test    model.SpeedTest   `json:"test"`
		Usages  []analysis.Usage  `json:"usages"`
		Advice  []analysis.Advice `json:"advice"`
		Bloat   string            `json:"bloat"`
		PlanPct float64           `json:"planPct"`
	}
	trafficView struct {
		Down   float64         `json:"down"`
		Up     float64         `json:"up"`
		PerApp bool            `json:"perApp"`
		Usages []traffic.Usage `json:"usages"`
	}
	remedies struct {
		Catalog []remedy.Remedy   `json:"catalog"`
		Runs    []model.RemedyRun `json:"runs"`
	}
	runRemedy struct {
		ID        string
		SessionID int64
		PID       uint32
		Process   string
	}
	export struct {
		ID     int64
		Format string
	}
	exported struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	file struct{ Path string }
)

func (a *App) bind() {
	a.methods = map[string]func(context.Context, json.RawMessage) (any, error){
		"boot":         handle(a.boot),
		"speed.start":  handle(a.startSpeed),
		"speed.cancel": handle(a.cancelSpeedTest),
		"speed.list": handle(func(ctx context.Context, p page) ([]model.SpeedTest, error) {
			return a.Store.SpeedTests(ctx, pageSize, max(0, p.Offset))
		}),
		"speed.get":     handle(a.speedResult),
		"speed.delete":  handle(func(ctx context.Context, p byID) (none, error) { return none{}, a.Store.DeleteSpeedTest(ctx, p.ID) }),
		"session.start": handle(a.startSession),
		"session.stop":  handle(func(context.Context, none) (none, error) { return none{}, a.Engine.Stop() }),
		"session.list": handle(func(ctx context.Context, p page) ([]model.Session, error) {
			return a.Store.Sessions(ctx, pageSize, max(0, p.Offset))
		}),
		"session.get":    handle(func(ctx context.Context, p byID) (analysis.Report, error) { return a.load(ctx, p.ID) }),
		"session.delete": handle(func(ctx context.Context, p byID) (none, error) { return none{}, a.Store.DeleteSession(ctx, p.ID) }),
		"traffic.start":  handle(a.startTraffic),
		"traffic.stop":   handle(a.endTraffic),
		"remedy.list":    handle(a.remedies),
		"remedy.run":     handle(a.runRemedy),
		"remedy.undo":    handle(a.undoRemedy),
		"report.export":  handle(a.export),
		"report.open":    handle(func(_ context.Context, f file) (none, error) { return none{}, a.withExported(f.Path, a.Host.Open) }),
		"report.reveal":  handle(func(_ context.Context, f file) (none, error) { return none{}, a.withExported(f.Path, a.Host.Reveal) }),
		"settings.save":  handle(a.saveSettings),
		"data.clear":     handle(func(ctx context.Context, _ none) (none, error) { return none{}, a.Store.DeleteAll(ctx) }),
		"app.elevate":    handle(a.elevate),
	}
}

func (a *App) boot(ctx context.Context, _ none) (boot, error) {
	b := boot{Version: a.Version, Elevated: a.Host.Elevated, Settings: a.currentSettings()}
	if adapter, err := a.Network.Adapter(); err == nil {
		b.Adapter = &adapter
	}
	if live, ok := a.Engine.Live(); ok {
		b.Live = &live
	}
	sessions, err := a.Store.Sessions(ctx, 1, 0)
	if err != nil {
		return b, err
	}
	if len(sessions) > 0 {
		b.Last = &sessions[0]
	}
	b.Speed, err = a.Store.SpeedTests(ctx, 12, 0)
	return b, err
}

func (a *App) startSpeed(_ context.Context, p startSpeed) (none, error) {
	if p.Mode != speedtest.ModeMulti && p.Mode != speedtest.ModeSingle {
		return none{}, errParameters
	}
	if a.Engine.Running() {
		return none{}, monitor.ErrBusy
	}
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if a.cancelSpeed != nil {
		return none{}, errBusySpeed
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelSpeed = cancel
	go a.measureSpeed(ctx, p.Mode)
	return none{}, nil
}

func (a *App) measureSpeed(ctx context.Context, mode string) {
	options := speedtest.Options{Mode: mode}
	if adapter, err := a.Network.Adapter(); err == nil {
		options.Connection = adapter.Kind
	}
	result, err := a.Speed.Run(ctx, options, func(p speedtest.Progress) { a.Emit("speed.progress", p) })
	a.mutex.Lock()
	a.cancelSpeed()
	a.cancelSpeed = nil
	a.mutex.Unlock()
	if errors.Is(err, speedtest.ErrCanceled) {
		a.Emit("speed.canceled", none{})
		return
	}
	if err != nil {
		a.Log.Error("teste de velocidade", "erro", err)
		a.Emit("speed.error", map[string]string{"message": "Nenhum servidor de teste respondeu. Confira se a internet está funcionando e tente de novo em um minuto."})
		return
	}
	a.Log.Info("teste de velocidade", "provedor", result.Provider, "local", result.Location, "download", result.DownMbps, "upload", result.UpMbps, "ping", result.PingMS, "perda", result.LossPct, "operadoraIdentificada", result.ISP != "")
	saving, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	saved, err := a.Store.SaveSpeedTest(saving, result)
	if err != nil {
		a.Log.Error("gravar teste de velocidade", "erro", err)
		saved = result
	}
	a.Emit("speed.done", a.describeSpeed(saved))
}

func (a *App) describeSpeed(t model.SpeedTest) speedResult {
	plan := a.currentSettings()
	r := speedResult{Test: t, Bloat: analysis.BloatGrade(t.PingMS, max(t.LoadedDownMS, t.LoadedUpMS)), Advice: analysis.AdviseSpeed(t, plan.PlanDown)}
	r.Usages = analysis.Usages(analysis.Quality{Down: t.DownMbps, Up: t.UpMbps, Latency: t.PingMS, P95: t.PingMS + 2*t.JitterMS, Jitter: t.JitterMS, LossPct: t.LossPct, KnownSpeed: true})
	if plan.PlanDown > 0 {
		r.PlanPct = 100 * t.DownMbps / plan.PlanDown
	}
	return r
}

func (a *App) speedResult(ctx context.Context, p byID) (speedResult, error) {
	tests, err := a.Store.SpeedTests(ctx, 1000, 0)
	if err != nil {
		return speedResult{}, err
	}
	i := slices.IndexFunc(tests, func(t model.SpeedTest) bool { return t.ID == p.ID })
	if i < 0 {
		return speedResult{}, store.ErrNotFound
	}
	return a.describeSpeed(tests[i]), nil
}

func (a *App) cancelSpeedTest(context.Context, none) (none, error) {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if a.cancelSpeed != nil {
		a.cancelSpeed()
	}
	return none{}, nil
}

func (a *App) startSession(ctx context.Context, p startSession) (model.Session, error) {
	a.mutex.Lock()
	testing := a.cancelSpeed != nil
	a.mutex.Unlock()
	if testing {
		return model.Session{}, errBusySpeed
	}
	return a.Engine.Start(ctx, monitor.Options{Seconds: p.Seconds, MidTests: a.currentSettings().MidTests})
}

func (a *App) load(ctx context.Context, id int64) (analysis.Report, error) {
	in, err := a.Store.Load(ctx, id)
	if err != nil {
		return analysis.Report{}, err
	}
	settings := a.currentSettings()
	in.PlanDown, in.PlanUp = settings.PlanDown, settings.PlanUp
	return analysis.Analyze(in), nil
}

func (a *App) startTraffic(context.Context, none) (none, error) {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if a.stopTraffic != nil {
		return none{}, nil
	}
	a.stopTraffic = a.Sampler.Subscribe(func(t monitor.Tick) {
		usages := t.Usages
		if usages == nil {
			usages = []traffic.Usage{}
		}
		a.Emit("traffic", trafficView{Down: t.Down / 1e6, Up: t.Up / 1e6, PerApp: t.PerApp, Usages: usages})
	})
	return none{}, nil
}

func (a *App) endTraffic(context.Context, none) (none, error) {
	a.mutex.Lock()
	stop := a.stopTraffic
	a.stopTraffic = nil
	a.mutex.Unlock()
	if stop != nil {
		stop()
	}
	return none{}, nil
}

func (a *App) remedies(ctx context.Context, _ none) (remedies, error) {
	runs, err := a.Store.Remedies(ctx, remedyHistory)
	return remedies{Catalog: remedy.Catalog(), Runs: runs}, err
}

func (a *App) runner() remedy.Runner {
	return remedy.Runner{Shell: a.Shell, Elevated: a.Host.Elevated}
}

func (a *App) target() remedy.Context {
	adapter, err := a.Network.Adapter()
	if err != nil {
		return remedy.Context{}
	}
	return remedy.Context{InterfaceIndex: adapter.Index}
}

func (a *App) runRemedy(ctx context.Context, p runRemedy) (model.RemedyRun, error) {
	chosen, err := remedy.Find(p.ID)
	if err != nil {
		return model.RemedyRun{}, err
	}
	if chosen.Effect != remedy.EffectNone && a.Engine.Running() {
		return model.RemedyRun{}, errMeasuring
	}
	if !a.fixing.TryLock() {
		return model.RemedyRun{}, errBusyFixing
	}
	defer a.fixing.Unlock()
	target := a.target()
	target.PID, target.Process = p.PID, strings.TrimSuffix(p.Process, ".exe")
	before := a.check(ctx)
	run, err := a.Store.StartRemedy(ctx, model.RemedyRun{RemedyID: p.ID, SessionID: p.SessionID, StartedAt: time.Now(), BeforeMS: before.Median, BeforeLoss: before.LossPct})
	if err != nil {
		return run, err
	}
	result, failure := a.runner().Apply(ctx, p.ID, target)
	run.FinishedAt, run.Outcome, run.UndoData = time.Now(), "done", result.UndoData
	switch {
	case failure != nil:
		run.Outcome, run.Message = "failed", capitalize(failure.Error())
	case result.Remedy.Effect == remedy.EffectRestart:
		run.Outcome, run.Message = "restart", "Reinicie o computador para concluir."
	default:
		a.settle(ctx, result.Remedy.Effect)
		after := a.check(ctx)
		run.AfterMS, run.AfterLoss = after.Median, after.LossPct
		run.Message = outcomeText(before, after)
	}
	run.Undoable = run.UndoData != "" && run.Outcome == "done"
	saving, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	if err := a.Store.FinishRemedy(saving, run); err != nil {
		return run, err
	}
	if failure != nil {
		a.Log.Error("correção", "id", p.ID, "erro", failure)
	}
	return run, nil
}

func (a *App) undoRemedy(ctx context.Context, p byID) (model.RemedyRun, error) {
	if !a.fixing.TryLock() {
		return model.RemedyRun{}, errBusyFixing
	}
	defer a.fixing.Unlock()
	run, err := a.Store.Remedy(ctx, p.ID)
	if err != nil {
		return run, err
	}
	if !run.Undoable {
		return run, remedy.ErrNotUndoable
	}
	if err := a.runner().Undo(ctx, run.RemedyID, a.target(), run.UndoData); err != nil {
		if errors.Is(err, remedy.ErrNeedsAdmin) {
			return run, err
		}
		return run, friendly(capitalize(err.Error()))
	}
	run.UndoneAt, run.Undoable = time.Now(), false
	return run, a.Store.MarkUndone(ctx, run.ID, run.UndoneAt)
}

func (a *App) check(ctx context.Context) probe.Burst {
	return probe.Measure(ctx, probe.EchoTo(a.Pinger, netip.MustParseAddr(checkAddress), checkTimeout), checkPings, checkInterval, nil)
}

func (a *App) settle(ctx context.Context, effect remedy.Effect) {
	if effect != remedy.EffectBlink {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, settleTimeout)
	defer cancel()
	echo := probe.EchoTo(a.Pinger, netip.MustParseAddr(checkAddress), checkTimeout)
	for ctx.Err() == nil {
		if _, err := echo(ctx); err == nil {
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(settleInterval):
		}
	}
}

func outcomeText(before, after probe.Burst) string {
	switch {
	case after.LossPct >= 100:
		return "Aplicada, mas a internet ainda não respondeu. Espere um minuto e teste de novo."
	case before.LossPct >= 100:
		return "Aplicada. A internet voltou a responder."
	case before.Median-after.Median >= 5 && after.Median <= before.Median*0.85:
		return fmt.Sprintf("Aplicada. A resposta caiu de %s ms para %s ms.", analysis.Whole(before.Median), analysis.Whole(after.Median))
	default:
		return fmt.Sprintf("Aplicada. A resposta está em %s ms.", analysis.Whole(after.Median))
	}
}

func capitalize(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return ""
	}
	return strings.ToUpper(string(runes[0])) + string(runes[1:])
}

func (a *App) export(ctx context.Context, p export) (exported, error) {
	r, err := a.load(ctx, p.ID)
	if err != nil {
		return exported{}, err
	}
	if a.currentSettings().RedactReports {
		r = report.Redact(r)
	}
	content, err := report.Render(p.Format, r, a.Version)
	if err != nil {
		return exported{}, err
	}
	dir, err := a.Host.ReportsDir()
	if err != nil {
		return exported{}, err
	}
	name := fmt.Sprintf("Sismo %s.%s", r.Session.StartedAt.Format("2006-01-02 15h04"), report.Extension(p.Format))
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return exported{}, errors.Join(friendly("Não foi possível salvar. Se o relatório anterior estiver aberto, feche e tente de novo."), err)
	}
	a.mutex.Lock()
	a.exported[path] = true
	a.mutex.Unlock()
	return exported{Path: path, Name: name}, nil
}

func (a *App) withExported(path string, action func(string) error) error {
	a.mutex.Lock()
	known := a.exported[path]
	a.mutex.Unlock()
	if !known {
		return errParameters
	}
	return action(path)
}

func (a *App) saveSettings(ctx context.Context, s model.Settings) (model.Settings, error) {
	valid := slices.Contains([]string{"system", "light", "dark"}, s.Theme) && slices.Contains([]string{"simple", "technical"}, s.View) &&
		s.PlanDown >= 0 && s.PlanDown <= 100_000 && s.PlanUp >= 0 && s.PlanUp <= 100_000 && s.RetentionDays >= 7 && s.RetentionDays <= 3650
	if !valid {
		return s, errParameters
	}
	if err := a.Store.SaveSettings(ctx, s); err != nil {
		return s, err
	}
	a.mutex.Lock()
	changed := a.settings.Theme != s.Theme
	a.settings = s
	a.mutex.Unlock()
	if changed && a.Host.Theme != nil {
		a.Host.Theme(s.Theme)
	}
	return s, nil
}

func (a *App) elevate(context.Context, none) (none, error) {
	if a.Engine.Running() {
		return none{}, monitor.ErrBusy
	}
	if err := a.Host.Elevate(); err != nil {
		return none{}, errors.Join(friendly("O Sismo não recebeu a permissão de administrador."), err)
	}
	return none{}, nil
}
