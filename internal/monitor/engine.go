package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"sync"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/model"
	"sismo/internal/netinfo"
	"sismo/internal/probe"
	"sismo/internal/speedtest"
	"sismo/internal/store"
)

var (
	ErrBusy = errors.New("já existe um diagnóstico em andamento")
	ErrIdle = errors.New("nenhum diagnóstico em andamento")
)

const (
	MinSeconds       = 300
	MaxSeconds       = 3 * 3600
	flushEvery       = 5
	reportEvery      = 3
	testSeconds      = 6
	finalTestSeconds = 40
	longSession      = 1500
	flushTimeout     = 10 * time.Second
)

type SpeedRunner interface {
	Run(ctx context.Context, o speedtest.Options, report func(speedtest.Progress)) (model.SpeedTest, error)
}

type Engine struct {
	Store    *store.Store
	Network  netinfo.Source
	Pinger   probe.Pinger
	Speed    SpeedRunner
	Sampler  *Sampler
	Query    func(ctx context.Context, server string, timeout time.Duration) (time.Duration, error)
	Second   time.Duration
	Awake    func(bool)
	Settings func() model.Settings
	OnLive   func(Live)
	OnDone   func(analysis.Report)
	Log      *slog.Logger

	mutex    sync.Mutex
	current  *run
	starting bool
}

type Options struct {
	Seconds  int
	MidTests bool
}

type Live struct {
	Report    analysis.Report `json:"report"`
	Remaining int             `json:"remaining"`
	Testing   bool            `json:"testing"`
}

type run struct {
	engine  *Engine
	cancel  context.CancelFunc
	done    chan struct{}
	started time.Time
	planned int
	probes  sync.WaitGroup

	mutex   sync.Mutex
	input   analysis.Input
	apps    map[string]int
	slots   map[int64]*model.TrafficSample
	slot    int
	pending store.Batch
	testing bool
}

func (e *Engine) Running() bool {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	return e.current != nil
}

func (e *Engine) Start(ctx context.Context, o Options) (model.Session, error) {
	if o.Seconds < MinSeconds || o.Seconds > MaxSeconds {
		return model.Session{}, fmt.Errorf("a duração precisa ficar entre %s e %s", analysis.Duration(MinSeconds), analysis.Duration(MaxSeconds))
	}
	if !e.reserve() {
		return model.Session{}, ErrBusy
	}
	r, err := e.prepare(ctx, o)
	e.mutex.Lock()
	defer e.mutex.Unlock()
	e.starting = false
	if err != nil {
		return model.Session{}, err
	}
	background, cancel := context.WithCancel(context.WithoutCancel(ctx))
	r.cancel, r.started = cancel, time.Now()
	e.current = r
	session := r.input.Session
	e.Log.Info("diagnóstico iniciado", "id", session.ID, "segundos", o.Seconds, "conexão", session.Adapter.Kind, "alvos", len(r.input.Targets))
	go r.loop(background, testMoments(o))
	return session, nil
}

func (e *Engine) reserve() bool {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	if e.current != nil || e.starting {
		return false
	}
	e.starting = true
	return true
}

func (e *Engine) prepare(ctx context.Context, o Options) (*run, error) {
	adapter, err := e.Network.Adapter()
	if err != nil {
		return nil, err
	}
	targets := probe.Targets(ctx, e.Pinger, adapter.Gateway)
	session := model.Session{StartedAt: time.Now(), PlannedSeconds: o.Seconds, Status: model.SessionRunning, Adapter: adapter}
	session, targets, err = e.Store.CreateSession(ctx, session, targets)
	if err != nil {
		return nil, err
	}
	r := &run{engine: e, done: make(chan struct{}), planned: o.Seconds, apps: map[string]int{}, slots: map[int64]*model.TrafficSample{}}
	r.input = analysis.Input{Session: session}
	r.applyPlan()
	for _, t := range targets {
		r.input.Targets = append(r.input.Targets, analysis.TargetSeries{Target: t})
	}
	return r, nil
}

func testMoments(o Options) []int {
	moments := []int{0}
	if o.MidTests && o.Seconds >= longSession {
		moments = append(moments, o.Seconds/3, 2*o.Seconds/3)
	}
	return append(moments, o.Seconds-finalTestSeconds)
}

func (e *Engine) Stop() error {
	e.mutex.Lock()
	r := e.current
	e.mutex.Unlock()
	if r == nil {
		return ErrIdle
	}
	r.cancel()
	<-r.done
	return nil
}

func (e *Engine) Live() (Live, bool) {
	e.mutex.Lock()
	r := e.current
	e.mutex.Unlock()
	if r == nil {
		return Live{}, false
	}
	return r.live(), true
}

func (e *Engine) Recover(ctx context.Context) error {
	sessions, err := e.Store.RunningSessions(ctx)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		in, err := e.Store.Load(ctx, s.ID)
		if err != nil {
			return err
		}
		report := analysis.Analyze(in)
		if err := e.Store.FinishSession(ctx, report, model.SessionInterrupted, s.StartedAt.Add(time.Duration(report.Seconds)*time.Second)); err != nil {
			return err
		}
	}
	return nil
}

func (r *run) applyPlan() {
	if r.engine.Settings == nil {
		return
	}
	settings := r.engine.Settings()
	r.input.PlanDown, r.input.PlanUp = settings.PlanDown, settings.PlanUp
}

func (r *run) second(now time.Time) int { return int(now.Sub(r.started) / r.engine.Second) }

func (r *run) loop(ctx context.Context, moments []int) {
	e := r.engine
	defer close(r.done)
	if e.Awake != nil {
		e.Awake(true)
		defer e.Awake(false)
	}
	release := e.Sampler.Subscribe(r.onTick)
	ticker := time.NewTicker(e.Second)
	defer ticker.Stop()
	last := -1
	for ctx.Err() == nil {
		second := r.second(time.Now())
		if second >= r.planned {
			break
		}
		if second > last {
			r.probe(ctx, second)
			if len(moments) > 0 && second >= moments[0] {
				moments = moments[1:]
				r.speed(ctx, second)
			}
			if second/flushEvery > last/flushEvery {
				r.flush(ctx, second)
			}
			if second/reportEvery > last/reportEvery && e.OnLive != nil {
				e.OnLive(r.live())
			}
			last = second
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	status := model.SessionCompleted
	if ctx.Err() != nil {
		status = model.SessionStopped
	}
	r.cancel()
	release()
	r.probes.Wait()
	r.finish(status)
}

func (r *run) probe(ctx context.Context, second int) {
	timeout := time.Duration(float64(r.engine.Second) * 1.8)
	r.mutex.Lock()
	targets := make([]model.Target, len(r.input.Targets))
	for i, t := range r.input.Targets {
		targets[i] = t.Target
	}
	servers := r.input.Session.Adapter.DNS
	r.mutex.Unlock()
	for i, t := range targets {
		address, err := netip.ParseAddr(t.Address)
		if err != nil {
			continue
		}
		r.probes.Go(func() {
			reply, err := r.engine.Pinger.Ping(ctx, address, 0, timeout)
			if ctx.Err() != nil {
				return
			}
			sample := model.PingSample{TargetID: t.ID, Second: second, RTT: probe.Milliseconds(reply.RTT), Lost: err != nil}
			r.mutex.Lock()
			defer r.mutex.Unlock()
			r.input.Targets[i].Samples = append(r.input.Targets[i].Samples, sample)
			r.pending.Pings = append(r.pending.Pings, sample)
		})
	}
	if second%model.SlotSeconds != 0 || len(servers) == 0 {
		return
	}
	r.probes.Go(func() {
		elapsed, err := r.engine.Query(ctx, servers[0], 2*timeout)
		if ctx.Err() != nil {
			return
		}
		sample := model.DNSSample{Second: second, MS: probe.Milliseconds(elapsed), Failed: err != nil}
		r.mutex.Lock()
		defer r.mutex.Unlock()
		r.input.DNS = append(r.input.DNS, sample)
		r.pending.DNS = append(r.pending.DNS, sample)
	})
}

func (r *run) speed(ctx context.Context, second int) {
	r.mutex.Lock()
	if r.testing {
		r.mutex.Unlock()
		return
	}
	r.testing = true
	options := speedtest.Options{Mode: speedtest.ModeMulti, Seconds: testSeconds, Connection: r.input.Session.Adapter.Kind}
	id := r.input.Session.ID
	r.mutex.Unlock()
	r.probes.Go(func() {
		result, err := r.engine.Speed.Run(ctx, options, func(speedtest.Progress) {})
		r.mutex.Lock()
		r.testing = false
		r.mutex.Unlock()
		if err != nil {
			if ctx.Err() == nil {
				r.engine.Log.Warn("teste de velocidade do diagnóstico", "erro", err)
			}
			return
		}
		result.SessionID, result.Second = id, second
		saving, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
		defer cancel()
		saved, err := r.engine.Store.SaveSpeedTest(saving, result)
		if err != nil {
			r.engine.Log.Error("gravar teste de velocidade", "erro", err)
			return
		}
		r.mutex.Lock()
		r.input.SpeedTests = append(r.input.SpeedTests, saved)
		learned := r.input.Session.ISP == "" && saved.ISP != ""
		if learned {
			r.input.Session.ISP = saved.ISP
		}
		r.mutex.Unlock()
		if learned {
			if err := r.engine.Store.UpdateISP(saving, id, saved.ISP); err != nil {
				r.engine.Log.Error("gravar operadora", "erro", err)
			}
		}
	})
}

func (r *run) onTick(t Tick) {
	second := r.second(t.At)
	if second < 0 || second >= r.planned {
		return
	}
	r.mutex.Lock()
	defer r.mutex.Unlock()
	link := model.LinkSample{Second: second, Down: t.Down, Up: t.Up, Signal: t.Signal, Testing: r.testing}
	if n := len(r.input.Link); n > 0 && r.input.Link[n-1].Second >= second {
		return
	}
	r.input.Link = append(r.input.Link, link)
	r.pending.Links = append(r.pending.Links, link)
	r.input.Session.PerApp = r.input.Session.PerApp || t.PerApp
	if slot := second / model.SlotSeconds; slot != r.slot {
		r.closeSlot()
		r.slot = slot
	}
	for _, u := range t.Usages {
		if u.Down == 0 && u.Up == 0 && u.Local == 0 && u.Retransmits == 0 {
			continue
		}
		index, err := r.appIndex(u.App)
		if err != nil {
			r.engine.Log.Error("registrar programa", "erro", err)
			continue
		}
		id := r.input.Apps[index].App.ID
		sample := r.slots[id]
		if sample == nil {
			sample = &model.TrafficSample{AppID: id, Slot: r.slot}
			r.slots[id] = sample
		}
		sample.Down += u.Down
		sample.Up += u.Up
		sample.Local += u.Local
		sample.Retransmits += u.Retransmits
	}
}

func (r *run) appIndex(app model.App) (int, error) {
	if i, ok := r.apps[app.Key]; ok {
		return i, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	saved, err := r.engine.Store.EnsureApp(ctx, app)
	if err != nil {
		return 0, err
	}
	r.input.Apps = append(r.input.Apps, analysis.AppSeries{App: saved})
	r.apps[app.Key] = len(r.input.Apps) - 1
	return r.apps[app.Key], nil
}

func (r *run) closeSlot() {
	for _, id := range slices.Sorted(maps.Keys(r.slots)) {
		sample := *r.slots[id]
		i := slices.IndexFunc(r.input.Apps, func(a analysis.AppSeries) bool { return a.App.ID == id })
		r.input.Apps[i].Samples = append(r.input.Apps[i].Samples, sample)
		r.pending.Traffic = append(r.pending.Traffic, sample)
	}
	clear(r.slots)
}

func (r *run) flush(ctx context.Context, elapsed int) {
	r.mutex.Lock()
	batch := r.pending
	r.pending = store.Batch{}
	id := r.input.Session.ID
	r.mutex.Unlock()
	batch.Elapsed = elapsed
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()
	if err := r.engine.Store.Append(ctx, id, batch); err != nil {
		r.engine.Log.Error("gravar medições", "erro", err)
	}
}

func (r *run) report() analysis.Report {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.input.Session.ElapsedSeconds = min(r.planned, r.second(time.Now()))
	for i := range r.input.Targets {
		slices.SortFunc(r.input.Targets[i].Samples, func(a, b model.PingSample) int { return a.Second - b.Second })
	}
	return analysis.Analyze(r.input)
}

func (r *run) live() Live {
	report := r.report()
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return Live{Report: report, Remaining: max(0, r.planned-report.Session.ElapsedSeconds), Testing: r.testing}
}

func (r *run) finish(status model.SessionStatus) {
	e := r.engine
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	r.mutex.Lock()
	r.closeSlot()
	r.mutex.Unlock()
	report := r.report()
	r.flush(ctx, report.Seconds)
	report.Session.Status, report.Session.EndedAt = status, time.Now()
	if err := e.Store.FinishSession(ctx, report, status, report.Session.EndedAt); err != nil {
		e.Log.Error("concluir diagnóstico", "erro", err)
	}
	e.Log.Info("diagnóstico encerrado", "id", report.Session.ID, "situação", status, "segundos", report.Seconds, "nota", report.Score, "instabilidades", len(report.Incidents), "programas", len(report.Apps))
	e.mutex.Lock()
	e.current = nil
	e.mutex.Unlock()
	if e.OnDone != nil {
		e.OnDone(report)
	}
}
