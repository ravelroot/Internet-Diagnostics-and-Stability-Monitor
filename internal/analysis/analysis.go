package analysis

import (
	"math"
	"slices"

	"sismo/internal/model"
)

const tracePoints = 1800

func Analyze(in Input) Report {
	f := buildFrame(in)
	d := newDetector(in, f)
	incidents := d.run()
	r := Report{
		Session:    in.Session,
		Seconds:    f.n,
		Baseline:   d.baseline,
		Threshold:  d.threshold,
		Incidents:  incidents,
		SpeedTests: in.SpeedTests,
	}
	for _, s := range f.skip {
		if !s {
			r.Measured++
		}
	}
	for _, t := range in.Targets {
		r.Targets = append(r.Targets, targetStats(t, f))
	}
	r.Latency = lineStats(f)
	r.DNS = dnsStats(in.DNS)
	bad := make([]bool, f.n)
	for _, inc := range incidents {
		for i := inc.From; i <= inc.To && i < f.n; i++ {
			bad[i] = true
		}
		if inc.Kind == KindOutage {
			r.OutageSeconds += inc.Seconds
		}
	}
	for _, b := range bad {
		if b {
			r.BadSeconds++
		}
	}
	r.AvailabilityPct = 100
	if r.Measured > 0 {
		r.AvailabilityPct = 100 * (1 - math.Min(1, float64(r.OutageSeconds)/float64(r.Measured)))
	}
	r.Speed = speedSummary(in)
	r.MOS = mos(r.Latency)
	r.Apps = analyzeApps(in, f, incidents)
	for _, a := range r.Apps {
		r.TotalDown += a.Down
		r.TotalUp += a.Up
	}
	r.Usages = Usages(Quality{
		Down: r.Speed.DownAvg, Up: r.Speed.UpAvg, Latency: r.Latency.Median, P95: r.Latency.P95,
		Jitter: r.Latency.Jitter, LossPct: r.Latency.LossPct, Outages: countKind(incidents, KindOutage),
		KnownSpeed: r.Speed.Tests > 0,
	})
	r.Score = score(r)
	r.Grade = Grade(r.Score)
	r.Headline, r.Summary = headline(r)
	r.Advice = advise(r, in)
	r.ISPText = ispText(r)
	r.Trace = trace(f)
	r.Session.Score, r.Session.Grade, r.Session.Incidents = r.Score, r.Grade, len(incidents)
	return r
}

func statsOf(rtt []float64, sent, lost int) TargetStats {
	sorted := compact(rtt)
	slices.Sort(sorted)
	s := TargetStats{Sent: sent, Lost: lost, Avg: mean(rtt), Jitter: Jitter(rtt)}
	if sent > 0 {
		s.LossPct = 100 * float64(lost) / float64(sent)
	}
	if len(sorted) > 0 {
		s.Min, s.Max = sorted[0], sorted[len(sorted)-1]
		s.Median, s.P95, s.P99 = percentile(sorted, 0.5), percentile(sorted, 0.95), percentile(sorted, 0.99)
	}
	s.Responsive = sent > 0 && s.LossPct < unresponsiveLossPct
	return s
}

func targetStats(t TargetSeries, f frame) TargetStats {
	rtt := make([]float64, f.n)
	for i := range rtt {
		rtt[i] = gap
	}
	sent, lost := 0, 0
	for _, s := range t.Samples {
		if s.Second < 0 || s.Second >= f.n || f.skip[s.Second] {
			continue
		}
		sent++
		if s.Lost {
			lost++
			continue
		}
		rtt[s.Second] = s.RTT
	}
	s := statsOf(rtt, sent, lost)
	s.Target = t.Target
	return s
}

func lineStats(f frame) TargetStats {
	sent, lost := 0, 0
	for i := range f.n {
		if f.skip[i] {
			continue
		}
		sent += f.internet.sent[i]
		lost += f.internet.lost[i]
	}
	return statsOf(f.clean(f.internet.rtt), sent, lost)
}

func dnsStats(samples []model.DNSSample) DNSStats {
	var s DNSStats
	var ok []float64
	for _, q := range samples {
		s.Queries++
		if q.Failed {
			s.Failures++
			continue
		}
		ok = append(ok, q.MS)
	}
	if s.Queries > 0 {
		s.FailedPct = 100 * float64(s.Failures) / float64(s.Queries)
	}
	slices.Sort(ok)
	s.Median, s.P95 = percentile(ok, 0.5), percentile(ok, 0.95)
	return s
}

func speedSummary(in Input) SpeedSummary {
	s := SpeedSummary{Tests: len(in.SpeedTests)}
	if s.Tests == 0 {
		return s
	}
	s.DownMin, s.UpMin = math.Inf(1), math.Inf(1)
	for _, t := range in.SpeedTests {
		s.DownAvg += t.DownMbps / float64(s.Tests)
		s.UpAvg += t.UpMbps / float64(s.Tests)
		s.DownMin, s.DownMax = math.Min(s.DownMin, t.DownMbps), math.Max(s.DownMax, t.DownMbps)
		s.UpMin, s.UpMax = math.Min(s.UpMin, t.UpMbps), math.Max(s.UpMax, t.UpMbps)
		s.LoadedMS = math.Max(s.LoadedMS, math.Max(t.LoadedDownMS, t.LoadedUpMS))
		s.IdleMS += t.PingMS / float64(s.Tests)
	}
	s.BloatGrade = BloatGrade(s.IdleMS, s.LoadedMS)
	if in.PlanDown > 0 {
		s.PlanDownPct = 100 * s.DownAvg / in.PlanDown
	}
	if in.PlanUp > 0 {
		s.PlanUpPct = 100 * s.UpAvg / in.PlanUp
	}
	return s
}

func BloatGrade(idle, loaded float64) string {
	if loaded <= 0 {
		return ""
	}
	switch extra := loaded - idle; {
	case extra < 15:
		return "A"
	case extra < 40:
		return "B"
	case extra < 100:
		return "C"
	case extra < 250:
		return "D"
	default:
		return "F"
	}
}

func mos(s TargetStats) float64 {
	if !s.Responsive {
		return 1
	}
	effective := s.Avg + 2*s.Jitter + 10
	r := 93.2 - effective/40
	if effective >= 160 {
		r = 93.2 - (effective-120)/10
	}
	r -= 2.5 * s.LossPct
	if r <= 0 {
		return 1
	}
	return math.Max(1, math.Min(4.5, 1+0.035*r+0.000007*r*(r-60)*(100-r)))
}

func countKind(incidents []Incident, kind IncidentKind) int {
	n := 0
	for _, i := range incidents {
		if i.Kind == kind {
			n++
		}
	}
	return n
}

func trace(f frame) Trace {
	step := max(1, int(math.Ceil(float64(f.n)/tracePoints)))
	t := Trace{StepSeconds: step}
	point := func(values []float64) *float64 {
		peak := gap
		for _, v := range values {
			if valid(v) && (!valid(peak) || v > peak) {
				peak = v
			}
		}
		if !valid(peak) {
			return nil
		}
		rounded := math.Round(peak*10) / 10
		return &rounded
	}
	for from := 0; from < f.n; from += step {
		to := min(from+step, f.n)
		t.Latency = append(t.Latency, point(f.internet.rtt[from:to]))
		t.Gateway = append(t.Gateway, point(f.gateway.rtt[from:to]))
		t.Loss = append(t.Loss, math.Round(f.internet.lossBetween(from, to-1)*10)/10)
		t.Down = append(t.Down, math.Round(mean(f.down[from:to])*100)/100)
		t.Up = append(t.Up, math.Round(mean(f.up[from:to])*100)/100)
		t.Signal = append(t.Signal, slices.Max(f.signal[from:to]))
		t.Testing = append(t.Testing, slices.Contains(f.testing[from:to], true))
	}
	return t
}
