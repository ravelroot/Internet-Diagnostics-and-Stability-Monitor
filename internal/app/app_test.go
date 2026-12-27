package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/model"
	"sismo/internal/monitor"
	"sismo/internal/remedy"
	"sismo/internal/simulate"
	"sismo/internal/store"
)

type recorder struct {
	mutex  sync.Mutex
	events map[string][]any
	signal chan string
}

func (r *recorder) emit(name string, payload any) {
	r.mutex.Lock()
	r.events[name] = append(r.events[name], payload)
	r.mutex.Unlock()
	select {
	case r.signal <- name:
	default:
	}
}

func (r *recorder) wait(t *testing.T, name string) any {
	t.Helper()
	deadline := time.After(40 * time.Second)
	for {
		r.mutex.Lock()
		found := r.events[name]
		r.mutex.Unlock()
		if len(found) > 0 {
			return found[len(found)-1]
		}
		select {
		case <-r.signal:
		case <-deadline:
			t.Fatalf("o evento %s não chegou", name)
		}
	}
}

func setup(t *testing.T, elevated bool) (*App, *recorder, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(t.Context(), filepath.Join(dir, "sismo.db"))
	if err != nil {
		t.Fatal(err)
	}
	const second = 10 * time.Millisecond
	world := &simulate.World{Scene: simulate.Demo(), Second: second}
	log := slog.New(slog.DiscardHandler)
	sampler := &monitor.Sampler{Network: world, NewMeter: world.NewMeter, Interval: second, Log: log}
	engine := &monitor.Engine{Store: db, Network: world, Pinger: world, Speed: world, Sampler: sampler, Query: world.Query, Second: second, Log: log}
	events := &recorder{events: map[string][]any{}, signal: make(chan string, 1024)}
	a, err := New(t.Context(), Config{Version: "teste", Store: db, Network: world, Pinger: world, Speed: world, Engine: engine, Sampler: sampler, Shell: simulate.Shell{}, Emit: events.emit, Log: log,
		Host: Host{Elevated: elevated, Elevate: func() error { return errors.New("cancelado") }, ReportsDir: func() (string, error) { return dir, nil },
			Open: func(string) error { return nil }, Reveal: func(string) error { return nil }}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Close()
		db.Close()
	})
	return a, events, dir
}

func says(err, known error) bool {
	return err != nil && strings.EqualFold(err.Error(), known.Error()+".")
}

func call[R any](t *testing.T, a *App, method, params string) (R, error) {
	t.Helper()
	var zero R
	result, err := a.Call(t.Context(), method, json.RawMessage(params))
	if err != nil {
		return zero, err
	}
	typed, ok := result.(R)
	if !ok {
		t.Fatalf("%s devolveu %T", method, result)
	}
	return typed, nil
}

func TestSpeedTestFlow(t *testing.T) {
	a, events, _ := setup(t, true)
	if _, err := call[none](t, a, "speed.start", `{"mode":"multi"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := call[none](t, a, "speed.start", `{"mode":"multi"}`); !says(err, errBusySpeed) {
		t.Fatalf("dois testes juntos: %v", err)
	}
	if _, err := call[model.Session](t, a, "session.start", `{"seconds":3600}`); !says(err, errBusySpeed) {
		t.Fatalf("diagnóstico durante o teste: %v", err)
	}
	result := events.wait(t, "speed.done").(speedResult)
	if result.Test.ID == 0 || len(result.Usages) != 5 {
		t.Fatalf("%+v", result)
	}
	list, err := call[[]model.SpeedTest](t, a, "speed.list", `{}`)
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
}

func TestSessionExportAndOpen(t *testing.T) {
	a, events, dir := setup(t, true)
	session, err := call[model.Session](t, a, "session.start", `{"seconds":300}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := call[model.RemedyRun](t, a, "remedy.run", `{"id":"restart-adapter"}`); !says(err, errMeasuring) {
		t.Fatalf("correção que derruba a rede durante a medição: %v", err)
	}
	report := events.wait(t, "session.done").(analysis.Report)
	if report.Session.ID != session.ID {
		t.Fatal("relatório de outra sessão")
	}
	for _, format := range []string{"pdf", "html", "csv"} {
		file, err := call[exported](t, a, "report.export", `{"id":1,"format":"`+format+`"}`)
		if err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(file.Path); err != nil || info.Size() == 0 || filepath.Dir(file.Path) != dir {
			t.Fatalf("%+v %v", file, err)
		}
		if strings.ContainsAny(file.Name, `:/\`) {
			t.Fatalf("nome inválido no Windows: %s", file.Name)
		}
		path, _ := json.Marshal(map[string]string{"path": file.Path})
		if _, err := call[none](t, a, "report.open", string(path)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := call[none](t, a, "report.open", `{"path":"C:\\Windows\\System32\\calc.exe"}`); !says(err, errParameters) {
		t.Fatalf("abriu um arquivo que não gerou: %v", err)
	}
	if _, err := call[exported](t, a, "report.export", `{"id":1,"format":"../../x"}`); err == nil {
		t.Fatal("aceitou formato inventado")
	}
	if _, err := call[none](t, a, "session.delete", `{"id":1}`); err != nil {
		t.Fatal(err)
	}
	if _, err := call[analysis.Report](t, a, "session.get", `{"id":1}`); !says(err, store.ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestRemedyRunsAndUndoes(t *testing.T) {
	a, _, _ := setup(t, true)
	run, err := call[model.RemedyRun](t, a, "remedy.run", `{"id":"fast-dns"}`)
	if err != nil || run.Outcome != "done" || !run.Undoable || run.AfterMS == 0 {
		t.Fatalf("%+v %v", run, err)
	}
	if undone, err := call[model.RemedyRun](t, a, "remedy.undo", `{"id":1}`); err != nil || undone.Undoable {
		t.Fatalf("%+v %v", undone, err)
	}
	if _, err := call[model.RemedyRun](t, a, "remedy.undo", `{"id":1}`); !says(err, remedy.ErrNotUndoable) {
		t.Fatalf("desfez duas vezes: %v", err)
	}
	list, err := call[remedies](t, a, "remedy.list", ``)
	if err != nil || len(list.Runs) != 1 || len(list.Catalog) < 8 {
		t.Fatalf("%+v %v", list, err)
	}
}

func TestLimitedModeExplainsWhatIsMissing(t *testing.T) {
	a, _, _ := setup(t, false)
	run, err := call[model.RemedyRun](t, a, "remedy.run", `{"id":"restart-adapter"}`)
	if err != nil || run.Outcome != "failed" || !strings.Contains(run.Message, "administrador") {
		t.Fatalf("%+v %v", run, err)
	}
	if _, err := call[none](t, a, "app.elevate", ``); err == nil || !strings.Contains(err.Error(), "permissão") {
		t.Fatalf("%v", err)
	}
}

func TestSettingsAreValidated(t *testing.T) {
	a, _, _ := setup(t, true)
	if _, err := call[model.Settings](t, a, "settings.save", `{"theme":"dark","view":"technical","planDown":500,"planUp":250,"retentionDays":30}`); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"theme":"<b>","view":"simple","retentionDays":30}`, `{"theme":"dark","view":"simple","retentionDays":0}`, `{"theme":"dark","view":"simple","retentionDays":30,"planDown":-1}`, `[]`} {
		if _, err := call[model.Settings](t, a, "settings.save", bad); !says(err, errParameters) {
			t.Errorf("aceitou %s: %v", bad, err)
		}
	}
	if a.currentSettings().PlanDown != 500 {
		t.Fatal("ajuste perdido")
	}
}

func TestLiveTrafficStartsAndStops(t *testing.T) {
	a, events, _ := setup(t, true)
	for range 2 {
		if _, err := call[none](t, a, "traffic.start", ``); err != nil {
			t.Fatal(err)
		}
	}
	if view := events.wait(t, "traffic").(trafficView); !view.PerApp || len(view.Usages) == 0 {
		t.Fatalf("%+v", view)
	}
	for range 2 {
		if _, err := call[none](t, a, "traffic.stop", ``); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBridgeSurvivesGarbage(t *testing.T) {
	a, _, _ := setup(t, true)
	answers := make(chan string, 4)
	reply := func(b []byte) { answers <- string(b) }
	a.Handle(t.Context(), "não é json", reply)
	a.Handle(t.Context(), `{"id":0,"method":"boot"}`, reply)
	a.methods["explode"] = func(context.Context, json.RawMessage) (any, error) { panic("teste") }
	a.Handle(t.Context(), `{"id":7,"method":"explode"}`, reply)
	if got := <-answers; !strings.Contains(got, `"id":7`) || !strings.Contains(got, "error") {
		t.Fatalf("%s", got)
	}
	a.Handle(t.Context(), `{"id":8,"method":"inexistente"}`, reply)
	if got := <-answers; !strings.Contains(got, `"id":8`) || !strings.Contains(got, "Pedido inválido") {
		t.Fatalf("%s", got)
	}
	if len(answers) != 0 {
		t.Fatal("respondeu a uma mensagem inválida")
	}
}
