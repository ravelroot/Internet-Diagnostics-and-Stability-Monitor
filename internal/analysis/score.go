package analysis

import "math"

const (
	GradeStable   = "stable"
	GradeGood     = "good"
	GradeUnstable = "unstable"
	GradeBad      = "bad"
)

func score(r Report) int {
	if r.Measured == 0 || !r.Latency.Responsive {
		return 0
	}
	points := 100.0
	points -= math.Min(30, r.Latency.LossPct*8)
	points -= math.Min(15, math.Max(0, r.Latency.Median-40)*0.25)
	points -= math.Min(15, math.Max(0, r.Latency.Jitter-10)*0.6)
	points -= math.Min(35, float64(countKind(r.Incidents, KindOutage))*6+float64(r.OutageSeconds)*0.2)
	points -= math.Min(20, float64(len(r.Incidents)-countKind(r.Incidents, KindOutage))*2.5)
	points -= math.Min(25, 60*float64(r.BadSeconds)/float64(r.Measured))
	points -= math.Min(8, r.DNS.FailedPct*0.5)
	if r.Speed.PlanDownPct > 0 && r.Speed.PlanDownPct < 70 {
		points -= math.Min(10, (70-r.Speed.PlanDownPct)*0.25)
	}
	return int(math.Round(math.Max(0, math.Min(100, points))))
}

func Grade(score int) string {
	switch {
	case score >= 90:
		return GradeStable
	case score >= 75:
		return GradeGood
	case score >= 50:
		return GradeUnstable
	default:
		return GradeBad
	}
}
