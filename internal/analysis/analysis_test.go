package analysis_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/model"
	"sismo/internal/simulate"
)

func session(seconds int) model.Session {
	return model.Session{ID: 1, StartedAt: time.Date(2026, 5, 4, 20, 0, 0, 0, time.UTC), PlannedSeconds: seconds, ElapsedSeconds: seconds,
		Status: model.SessionCompleted, Adapter: simulate.Adapter(), ISP: "Operadora Exemplo", PerApp: true}
}

func speed(down, up float64) []model.SpeedTest {
	return []model.SpeedTest{{DownMbps: down, UpMbps: up, PingMS: 11, LoadedDownMS: 90, LoadedUpMS: 130}}
}

func demoReport(t *testing.T) analysis.Report {
	t.Helper()
	scene := simulate.Demo()
	in := scene.Input(session(3600))
	in.SpeedTests = speed(scene.DownMbps, scene.UpMbps)
	return analysis.Analyze(in)
}

func find(r analysis.Report, second int) *analysis.Incident {
	for i, inc := range r.Incidents {
		if second >= inc.From && second <= inc.To {
			return &r.Incidents[i]
		}
	}
	return nil
}

func TestCalmSessionHasNoIncidents(t *testing.T) {
	scene := simulate.Calm()
	in := scene.Input(session(3600))
	in.SpeedTests = speed(scene.DownMbps, scene.UpMbps)
	r := analysis.Analyze(in)
	if len(r.Incidents) != 0 {
		t.Fatalf("esperava nenhum incidente, obtive %+v", r.Incidents)
	}
	if r.Grade != analysis.GradeStable {
		t.Fatalf("nota %d (%s)", r.Score, r.Grade)
	}
	for _, a := range r.Apps {
		if a.Verdict == analysis.VerdictCulprit || a.Verdict == analysis.VerdictSuspect {
			t.Fatalf("%s acusado sem motivo: %s", a.App.Name, a.Verdict)
		}
	}
}

func TestDemoSessionFindsEveryEventWithItsOrigin(t *testing.T) {
	r := demoReport(t)
	cases := []struct {
		second int
		kind   analysis.IncidentKind
		origin analysis.Origin
		app    string
	}{
		{510, analysis.KindLatency, analysis.OriginCongestion, "Microsoft OneDrive"},
		{1280, analysis.KindOutage, analysis.OriginISP, ""},
		{2005, analysis.KindLatency, analysis.OriginLocal, ""},
		{2800, analysis.KindLatency, analysis.OriginCongestion, "Atualizações do Windows"},
		{3100, analysis.KindLoss, analysis.OriginISP, ""},
		{3312, analysis.KindDNS, analysis.OriginDNS, ""},
	}
	if len(r.Incidents) != len(cases) {
		t.Errorf("esperava %d incidentes, obtive %d", len(cases), len(r.Incidents))
	}
	for _, c := range cases {
		inc := find(r, c.second)
		if inc == nil {
			t.Errorf("segundo %d: nenhum incidente", c.second)
			continue
		}
		if inc.Kind != c.kind || inc.Origin != c.origin || inc.AppName != c.app {
			t.Errorf("segundo %d: obtive %s/%s/%q, esperava %s/%s/%q", c.second, inc.Kind, inc.Origin, inc.AppName, c.kind, c.origin, c.app)
		}
	}
}

func TestDemoVerdictsAndAdvice(t *testing.T) {
	r := demoReport(t)
	verdicts := map[string]analysis.Verdict{}
	for _, a := range r.Apps {
		verdicts[a.App.Name] = a.Verdict
	}
	for _, name := range []string{"Microsoft OneDrive", "Atualizações do Windows"} {
		if verdicts[name] != analysis.VerdictCulprit {
			t.Errorf("%s: %s", name, verdicts[name])
		}
	}
	for _, name := range []string{"Discord", "Spotify", "Google Chrome"} {
		if v := verdicts[name]; v == analysis.VerdictCulprit || v == analysis.VerdictSuspect {
			t.Errorf("%s acusado sem motivo: %s", name, v)
		}
	}
	ids := map[string]bool{}
	for _, a := range r.Advice {
		ids[a.ID] = true
	}
	for _, id := range []string{"wifi-position", "congestion", "updates", "isp", "dns"} {
		if !ids[id] {
			t.Errorf("faltou a recomendação %s", id)
		}
	}
	if !strings.Contains(r.ISPText, "internet caiu") {
		t.Error("o texto para a operadora não cita a queda")
	}
}

func TestSpeedTestSecondsAreIgnored(t *testing.T) {
	in := simulate.Calm().Input(session(600))
	for i := 100; i < 130; i++ {
		in.Link[i].Testing = true
		for j := range in.Targets {
			in.Targets[j].Samples[i].RTT = 400
		}
	}
	if r := analysis.Analyze(in); len(r.Incidents) != 0 || r.Latency.Max > 100 {
		t.Fatalf("o teste de velocidade contaminou o resultado: %+v, máximo %.0f", r.Incidents, r.Latency.Max)
	}
}

func TestSilentTargetsDoNotCountAsLoss(t *testing.T) {
	in := simulate.Calm().Input(session(600))
	for i := range in.Targets[3].Samples {
		in.Targets[3].Samples[i].Lost = true
	}
	for i := range in.Targets[0].Samples {
		in.Targets[0].Samples[i].Lost = true
	}
	r := analysis.Analyze(in)
	if r.Latency.LossPct != 0 || len(r.Incidents) != 0 {
		t.Fatalf("perda %.1f%%, incidentes %+v", r.Latency.LossPct, r.Incidents)
	}
	if r.Targets[0].Responsive || r.Targets[3].Responsive {
		t.Fatal("alvos mudos marcados como responsivos")
	}
}

func TestSleepGapIsNotAnOutage(t *testing.T) {
	in := simulate.Calm().Input(session(900))
	for j := range in.Targets {
		in.Targets[j].Samples = append(in.Targets[j].Samples[:300:300], in.Targets[j].Samples[600:]...)
	}
	r := analysis.Analyze(in)
	if len(r.Incidents) != 0 {
		t.Fatalf("suspensão virou incidente: %+v", r.Incidents)
	}
	if r.Measured != 600 {
		t.Fatalf("medidos %d segundos, esperava 600", r.Measured)
	}
}

func TestTotalBlackoutAndEmptyInput(t *testing.T) {
	in := simulate.Calm().Input(session(120))
	for j := range in.Targets {
		for i := range in.Targets[j].Samples {
			in.Targets[j].Samples[i].Lost = true
		}
	}
	r := analysis.Analyze(in)
	if r.Score != 0 || r.Headline != "Sem acesso à internet" {
		t.Fatalf("nota %d, título %q", r.Score, r.Headline)
	}
	empty := analysis.Analyze(analysis.Input{Session: session(0)})
	if empty.Headline == "" || math.IsNaN(empty.AvailabilityPct) {
		t.Fatalf("relatório vazio inválido: %+v", empty)
	}
}

func TestUsagesReflectQuality(t *testing.T) {
	level := func(q analysis.Quality, id string) string {
		for _, u := range analysis.Usages(q) {
			if u.ID == id {
				return u.Level
			}
		}
		return ""
	}
	good := analysis.Quality{Down: 300, Up: 150, Latency: 12, P95: 20, Jitter: 2, KnownSpeed: true}
	for _, id := range []string{"browse", "video", "calls", "games", "uploads"} {
		if level(good, id) != analysis.LevelGood {
			t.Errorf("%s deveria estar bom", id)
		}
	}
	slow := good
	slow.Up = 1
	if level(slow, "calls") != analysis.LevelBad {
		t.Error("upload de 1 Mbps deveria reprovar chamadas")
	}
	lossy := good
	lossy.LossPct = 4
	if level(lossy, "games") != analysis.LevelBad {
		t.Error("4% de perda deveria reprovar jogos")
	}
}

func TestFormatting(t *testing.T) {
	cases := map[string]string{
		analysis.Decimal(0): "0", analysis.Decimal(0.256): "0,26", analysis.Decimal(0.001): "0", analysis.Decimal(0.999): "1", analysis.Decimal(10): "10", analysis.Decimal(-0.5): "-0,5", analysis.Decimal(12.34): "12,3", analysis.Decimal(1234): "1.234",
		analysis.Whole(1234567): "1.234.567", analysis.Bytes(999): "999 B", analysis.Bytes(1_500_000): "1,5 MB",
		analysis.Duration(0): "0 s", analysis.Duration(75): "1 min 15 s", analysis.Duration(3600): "1 h", analysis.Duration(3725): "1 h 2 min",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("obtive %q, esperava %q", got, want)
		}
	}
}

func BenchmarkAnalyzeOneHour(b *testing.B) {
	scene := simulate.Demo()
	in := scene.Input(session(3600))
	in.SpeedTests = speed(scene.DownMbps, scene.UpMbps)
	for b.Loop() {
		analysis.Analyze(in)
	}
}

func BenchmarkAnalyzeThreeHours(b *testing.B) {
	in := simulate.Demo().Input(session(10800))
	for b.Loop() {
		analysis.Analyze(in)
	}
}
