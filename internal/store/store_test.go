package store_test

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"testing"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/model"
	"sismo/internal/simulate"
	"sismo/internal/store"
)

func open(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sismo teste #1 ção.db")
	s, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func fill(t *testing.T, s *store.Store, seconds int, started time.Time) analysis.Report {
	t.Helper()
	ctx := t.Context()
	session, targets, err := s.CreateSession(ctx, model.Session{StartedAt: started, PlannedSeconds: seconds, Status: model.SessionRunning, Adapter: simulate.Adapter(), PerApp: true}, simulate.Targets())
	if err != nil {
		t.Fatal(err)
	}
	session.ElapsedSeconds = seconds
	scene := simulate.Demo()
	in := scene.Input(session)
	batch := store.Batch{Links: in.Link, DNS: in.DNS, Elapsed: seconds}
	for i := range in.Targets {
		for _, p := range in.Targets[i].Samples {
			p.TargetID = targets[i].ID
			batch.Pings = append(batch.Pings, p)
		}
	}
	for _, a := range in.Apps {
		app, err := s.EnsureApp(ctx, a.App)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range a.Samples {
			x.AppID = app.ID
			batch.Traffic = append(batch.Traffic, x)
		}
	}
	if err := s.Append(ctx, session.ID, batch); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSpeedTest(ctx, model.SpeedTest{SessionID: session.ID, StartedAt: started, Provider: "cloudflare", Mode: "multi", DownMbps: scene.DownMbps, UpMbps: scene.UpMbps, PingMS: 11}); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Load(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	report := analysis.Analyze(loaded)
	if err := s.FinishSession(ctx, report, model.SessionCompleted, started.Add(time.Duration(seconds)*time.Second)); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestRoundTripKeepsTheDiagnosis(t *testing.T) {
	s, _ := open(t)
	report := fill(t, s, 3600, time.Now())
	if len(report.Incidents) != 6 {
		t.Fatalf("esperava 6 instabilidades depois de gravar e ler, obtive %d", len(report.Incidents))
	}
	sessions, err := s.Sessions(t.Context(), 10, 0)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("lista: %v %v", sessions, err)
	}
	if sessions[0].Score != report.Score || sessions[0].Incidents != 6 || sessions[0].Adapter.WiFi == nil {
		t.Fatalf("resumo divergente: %+v", sessions[0])
	}
}

func TestOnlyOneRunningSession(t *testing.T) {
	s, _ := open(t)
	running := model.Session{StartedAt: time.Now(), PlannedSeconds: 60, Status: model.SessionRunning}
	if _, _, err := s.CreateSession(t.Context(), running, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateSession(t.Context(), running, nil); err == nil {
		t.Fatal("duas sessões em andamento ao mesmo tempo")
	}
}

func TestDeleteCascades(t *testing.T) {
	s, _ := open(t)
	report := fill(t, s, 600, time.Now())
	if err := s.DeleteSession(t.Context(), report.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(t.Context(), report.Session.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("esperava não encontrado, obtive %v", err)
	}
	if tests, _ := s.SpeedTests(t.Context(), 10, 0); len(tests) != 0 {
		t.Fatal("teste de velocidade órfão")
	}
	if err := s.DeleteSession(t.Context(), 999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("excluir inexistente: %v", err)
	}
}

func TestPurgeRemovesOnlyOldData(t *testing.T) {
	s, _ := open(t)
	fill(t, s, 60, time.Now().AddDate(0, 0, -120))
	fill(t, s, 60, time.Now())
	removed, err := s.Purge(t.Context(), time.Now().AddDate(0, 0, -90))
	if err != nil || removed != 1 {
		t.Fatalf("removidos %d, erro %v", removed, err)
	}
	if sessions, _ := s.Sessions(t.Context(), 10, 0); len(sessions) != 1 {
		t.Fatalf("restaram %d", len(sessions))
	}
}

func TestSettingsPersistAcrossReopen(t *testing.T) {
	s, path := open(t)
	want := model.DefaultSettings()
	want.PlanDown, want.Theme = 500, "dark"
	if err := s.SaveSettings(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	s.Close()
	again, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if got, err := again.Settings(t.Context()); err != nil || got != want {
		t.Fatalf("obtive %+v, erro %v", got, err)
	}
}

func TestRemedyLifecycle(t *testing.T) {
	s, _ := open(t)
	run, err := s.StartRemedy(t.Context(), model.RemedyRun{RemedyID: "fast-dns", StartedAt: time.Now(), BeforeMS: 40})
	if err != nil {
		t.Fatal(err)
	}
	run.FinishedAt, run.Outcome, run.UndoData, run.AfterMS = time.Now(), "done", `{"dhcp":true}`, 20
	if err := s.FinishRemedy(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Remedy(t.Context(), run.ID); err != nil || !got.Undoable {
		t.Fatalf("%+v %v", got, err)
	}
	if err := s.MarkUndone(t.Context(), run.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Remedy(t.Context(), run.ID); got.Undoable {
		t.Fatal("continua desfazível depois de desfeito")
	}
}

func TestNaNBecomesLoss(t *testing.T) {
	s, _ := open(t)
	session, targets, err := s.CreateSession(t.Context(), model.Session{StartedAt: time.Now(), PlannedSeconds: 60, Status: model.SessionRunning}, simulate.Targets()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Append(t.Context(), session.ID, store.Batch{Pings: []model.PingSample{{TargetID: targets[0].ID, RTT: math.NaN()}}, Elapsed: 1}); err != nil {
		t.Fatal(err)
	}
	in, err := s.Load(t.Context(), session.ID)
	if err != nil || !in.Targets[0].Samples[0].Lost {
		t.Fatalf("%+v %v", in, err)
	}
}
