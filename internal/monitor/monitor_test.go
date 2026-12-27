package monitor_test

import (
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/model"
	"sismo/internal/monitor"
	"sismo/internal/netinfo"
	"sismo/internal/simulate"
	"sismo/internal/store"
)

type offline struct{}

func (offline) Adapter() (model.Adapter, error)      { return model.Adapter{}, netinfo.ErrOffline }
func (offline) Counters(int) (uint64, uint64, error) { return 0, 0, netinfo.ErrOffline }
func (offline) Signal() int                          { return 0 }

func engine(t *testing.T, scene simulate.Scene, second time.Duration) (*monitor.Engine, *simulate.World, chan analysis.Report) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "sismo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	world := &simulate.World{Scene: scene, Second: second}
	done := make(chan analysis.Report, 1)
	log := slog.New(slog.DiscardHandler)
	return &monitor.Engine{Store: db, Network: world, Pinger: world, Speed: world, Query: world.Query, Second: second, Log: log,
		Sampler: &monitor.Sampler{Network: world, NewMeter: world.NewMeter, Interval: second, Log: log},
		OnDone:  func(r analysis.Report) { done <- r }}, world, done
}

func wait(t *testing.T, done chan analysis.Report) analysis.Report {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(60 * time.Second):
		t.Fatal("o diagnóstico não terminou")
		return analysis.Report{}
	}
}

func TestSessionRunsToTheEndAndIsStored(t *testing.T) {
	scene := simulate.Scene{Seed: 5, DownMbps: 300, UpMbps: 150, Events: []simulate.Event{{Kind: simulate.EventISPOutage, From: 120, To: 150}}}
	e, world, done := engine(t, scene, 20*time.Millisecond)
	world.Restart()
	session, err := e.Start(t.Context(), monitor.Options{Seconds: monitor.MinSeconds})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Start(t.Context(), monitor.Options{Seconds: monitor.MinSeconds}); !errors.Is(err, monitor.ErrBusy) {
		t.Fatalf("segundo início: %v", err)
	}
	if live, ok := e.Live(); !ok || live.Report.Session.ID != session.ID {
		t.Fatal("sem visão ao vivo")
	}
	report := wait(t, done)
	if report.Session.Status != model.SessionCompleted || report.OutageSeconds < 15 {
		t.Fatalf("situação %s, queda de %d s", report.Session.Status, report.OutageSeconds)
	}
	if len(report.SpeedTests) != 2 || report.Session.ISP == "" || !report.Session.PerApp {
		t.Fatalf("%d testes, operadora %q, por programa %v", len(report.SpeedTests), report.Session.ISP, report.Session.PerApp)
	}
	stored, err := e.Store.Load(t.Context(), session.ID)
	if err != nil {
		t.Fatal(err)
	}
	again := analysis.Analyze(stored)
	if again.Score != report.Score || len(again.Incidents) != len(report.Incidents) || again.TotalDown != report.TotalDown || !stored.Session.PerApp {
		t.Fatalf("o banco diverge da memória: nota %d e %d, tráfego %d e %d", again.Score, report.Score, again.TotalDown, report.TotalDown)
	}
	if e.Running() {
		t.Fatal("continua em andamento")
	}
}

func TestStopKeepsWhatWasMeasured(t *testing.T) {
	e, _, done := engine(t, simulate.Calm(), 10*time.Millisecond)
	if _, err := e.Start(t.Context(), monitor.Options{Seconds: 3600}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(600 * time.Millisecond)
	if err := e.Stop(); err != nil {
		t.Fatal(err)
	}
	report := wait(t, done)
	if report.Session.Status != model.SessionStopped || report.Measured == 0 {
		t.Fatalf("%s com %d segundos", report.Session.Status, report.Measured)
	}
	if err := e.Stop(); !errors.Is(err, monitor.ErrIdle) {
		t.Fatalf("parar de novo: %v", err)
	}
}

func TestRecoverClosesAbandonedSessions(t *testing.T) {
	e, _, _ := engine(t, simulate.Calm(), time.Second)
	session, targets, err := e.Store.CreateSession(t.Context(), model.Session{StartedAt: time.Now().Add(-time.Hour), PlannedSeconds: 3600, Status: model.SessionRunning, Adapter: simulate.Adapter()}, simulate.Targets())
	if err != nil {
		t.Fatal(err)
	}
	batch := store.Batch{Elapsed: 60}
	for s := range 60 {
		batch.Pings = append(batch.Pings, model.PingSample{TargetID: targets[2].ID, Second: s, RTT: 12})
	}
	if err := e.Store.Append(t.Context(), session.ID, batch); err != nil {
		t.Fatal(err)
	}
	if err := e.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	sessions, err := e.Store.Sessions(t.Context(), 10, 0)
	if err != nil || len(sessions) != 1 || sessions[0].Status != model.SessionInterrupted || sessions[0].Score == 0 {
		t.Fatalf("%+v %v", sessions, err)
	}
}

func TestInvalidStart(t *testing.T) {
	e, _, _ := engine(t, simulate.Calm(), time.Second)
	for _, seconds := range []int{0, -5, 60, 99999} {
		if _, err := e.Start(t.Context(), monitor.Options{Seconds: seconds}); err == nil {
			t.Errorf("aceitou %d segundos", seconds)
		}
	}
	e.Network = offline{}
	if _, err := e.Start(t.Context(), monitor.Options{Seconds: 3600}); !errors.Is(err, netinfo.ErrOffline) {
		t.Fatalf("%v", err)
	}
}

func TestSamplerStartsAndStopsWithSubscribers(t *testing.T) {
	world := &simulate.World{Scene: simulate.Calm(), Second: 5 * time.Millisecond}
	s := &monitor.Sampler{Network: world, NewMeter: world.NewMeter, Interval: 5 * time.Millisecond, Log: slog.New(slog.DiscardHandler)}
	for range 3 {
		ticks := make(chan monitor.Tick, 64)
		first := s.Subscribe(func(t monitor.Tick) {
			select {
			case ticks <- t:
			default:
			}
		})
		second := s.Subscribe(func(monitor.Tick) {})
		if tick := <-ticks; !tick.PerApp || len(tick.Usages) == 0 {
			t.Fatalf("%+v", tick)
		}
		first()
		second()
		second()
	}
}
