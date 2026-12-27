package analysis

import (
	"math"
	"slices"

	"sismo/internal/model"
)

const (
	activeMinMbps      = 1.0
	activeCapacityPct  = 10.0
	suspectMinSlots    = 6
	suspectMarginMS    = 15.0
	suspectRatio       = 1.4
	heavySharePct      = 25.0
	sparkPoints        = 60
	bytesToMegabitSlot = 8.0 / 1e6 / model.SlotSeconds
)

func analyzeApps(in Input, f frame, incidents []Incident) []AppReport {
	slots := f.n/model.SlotSeconds + 1
	latency := make([]float64, slots)
	clean := f.clean(f.internet.rtt)
	for s := range slots {
		from := s * model.SlotSeconds
		latency[s] = median(clean[min(from, f.n):min(from+model.SlotSeconds, f.n)])
		if latency[s] == 0 {
			latency[s] = gap
		}
	}
	total := int64(0)
	for _, a := range in.Apps {
		for _, t := range a.Samples {
			total += t.Down + t.Up
		}
	}
	activeAt := math.Max(activeMinMbps, f.capacityDown*activeCapacityPct/100)
	activeUpAt := activeMinMbps
	if f.capacityUp > 0 {
		activeUpAt = math.Max(activeMinMbps/2, f.capacityUp*activeCapacityPct/100)
	}
	out := make([]AppReport, 0, len(in.Apps))
	for _, a := range in.Apps {
		r := AppReport{App: a.App, Spark: make([]float64, sparkPoints)}
		active := make([]bool, slots)
		for _, t := range a.Samples {
			if t.Slot < 0 || t.Slot >= slots {
				continue
			}
			r.Down += t.Down
			r.Up += t.Up
			r.Local += t.Local
			r.Retransmits += t.Retransmits
			down, up := float64(t.Down)*bytesToMegabitSlot, float64(t.Up)*bytesToMegabitSlot
			r.PeakMbps = math.Max(r.PeakMbps, down+up)
			active[t.Slot] = down >= activeAt || up >= activeUpAt
			r.Spark[min(sparkPoints-1, t.Slot*sparkPoints/slots)] += float64(t.Down + t.Up)
		}
		var with, without []float64
		for s := range slots {
			if !valid(latency[s]) {
				continue
			}
			if active[s] {
				r.ActiveSeconds += model.SlotSeconds
				with = append(with, latency[s])
				continue
			}
			without = append(without, latency[s])
		}
		r.LatencyActive, r.LatencyInactive = median(with), median(without)
		if total > 0 {
			r.SharePct = 100 * float64(r.Down+r.Up) / float64(total)
		}
		for _, inc := range incidents {
			if inc.AppID == a.App.ID && inc.Origin == OriginCongestion {
				r.Incidents++
			}
		}
		r.Verdict = appVerdict(r, len(with))
		r.Explanation = appText(r)
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b AppReport) int {
		return cmpInt64(b.Down+b.Up, a.Down+a.Up)
	})
	return out
}

func appVerdict(r AppReport, activeSlots int) Verdict {
	delta := r.LatencyActive - r.LatencyInactive
	switch {
	case r.Incidents > 0:
		return VerdictCulprit
	case activeSlots >= suspectMinSlots && r.LatencyInactive > 0 && delta >= suspectMarginMS && r.LatencyActive >= r.LatencyInactive*suspectRatio:
		return VerdictSuspect
	case r.SharePct >= heavySharePct:
		return VerdictHeavy
	default:
		return VerdictClear
	}
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
