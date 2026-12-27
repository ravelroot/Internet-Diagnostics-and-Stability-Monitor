package analysis

import (
	"math"
	"slices"
	"time"

	"sismo/internal/model"
)

const (
	outageMinSeconds    = 3
	outageMergeGap      = 2
	lossWindow          = 30
	lossMinPct          = 4.0
	lossMinProbes       = 3
	latencyMergeGap     = 5
	latencyMinSeconds   = 5
	latencyFactor       = 1.8
	latencyMarginMS     = 35.0
	jitterWindow        = 10
	jitterFloorMS       = 15.0
	jitterFactor        = 4.0
	jitterMinSeconds    = 10
	dnsMinFailures      = 2
	localThresholdMS    = 25.0
	localFactor         = 5.0
	congestionUsagePct  = 65.0
	culpritMinSharePct  = 40.0
	gatewayLossPct      = 20.0
	severityMajorSecond = 30
)

type detector struct {
	in        Input
	f         frame
	internet  []float64
	smooth    []float64
	gateway   []float64
	baseline  float64
	threshold float64
	gwBase    float64
	taken     []span
}

func newDetector(in Input, f frame) *detector {
	d := &detector{in: in, f: f}
	d.internet = f.clean(f.internet.rtt)
	d.smooth = rollingMedian(d.internet, 5)
	d.gateway = rollingMedian(f.clean(f.gateway.rtt), 5)
	d.baseline = median(d.internet)
	d.threshold = math.Max(d.baseline*latencyFactor, d.baseline+latencyMarginMS)
	d.gwBase = median(d.gateway)
	return d
}

func (d *detector) run() []Incident {
	var out []Incident
	for _, s := range d.outages() {
		out = append(out, d.describe(KindOutage, s))
		d.taken = append(d.taken, s)
	}
	for _, s := range d.latencies() {
		out = append(out, d.describe(KindLatency, s))
		d.taken = append(d.taken, s)
	}
	for _, s := range d.losses() {
		if d.busy(s) {
			continue
		}
		out = append(out, d.describe(KindLoss, s))
		d.taken = append(d.taken, s)
	}
	for _, s := range d.jitters() {
		if d.busy(s) {
			continue
		}
		out = append(out, d.describe(KindJitter, s))
		d.taken = append(d.taken, s)
	}
	for _, s := range d.locals() {
		if d.busy(s) {
			continue
		}
		out = append(out, d.describe(KindLocal, s))
		d.taken = append(d.taken, s)
	}
	for _, s := range d.dnsFailures() {
		if d.busy(s) {
			continue
		}
		out = append(out, d.describe(KindDNS, s))
	}
	slices.SortFunc(out, func(a, b Incident) int { return a.From - b.From })
	return out
}

func (d *detector) busy(s span) bool {
	return slices.ContainsFunc(d.taken, s.overlaps)
}

func (d *detector) fullLoss(i int) bool {
	return !d.f.skip[i] && d.f.internet.sent[i] > 0 && d.f.internet.lost[i] == d.f.internet.sent[i]
}

func (d *detector) outages() []span {
	return spansWhere(d.f.n, d.fullLoss, outageMergeGap, outageMinSeconds)
}

func (d *detector) latencies() []span {
	return spansWhere(d.f.n, func(i int) bool {
		return !d.f.skip[i] && valid(d.smooth[i]) && d.smooth[i] > d.threshold
	}, latencyMergeGap, latencyMinSeconds)
}

func (d *detector) losses() []span {
	outages := d.outages()
	counts := func(i int) (int, int) {
		if d.f.skip[i] || slices.ContainsFunc(outages, func(s span) bool { return i >= s.from && i <= s.to }) {
			return 0, 0
		}
		return d.f.internet.sent[i], d.f.internet.lost[i]
	}
	marked := make([]bool, d.f.n)
	sent, lost := 0, 0
	for i := range d.f.n {
		s, l := counts(i)
		sent += s
		lost += l
		if i >= lossWindow {
			s, l = counts(i - lossWindow)
			sent -= s
			lost -= l
		}
		if sent == 0 || lost < lossMinProbes || 100*float64(lost)/float64(sent) < lossMinPct {
			continue
		}
		for j := max(0, i-lossWindow+1); j <= i; j++ {
			if _, l := counts(j); l > 0 {
				marked[j] = true
			}
		}
	}
	return spansWhere(d.f.n, func(i int) bool { return marked[i] }, lossWindow, 1)
}

func (d *detector) jitters() []span {
	wobble := rollingJitter(d.internet, jitterWindow)
	limit := math.Max(jitterFloorMS, jitterFactor*Jitter(d.internet))
	return spansWhere(d.f.n, func(i int) bool {
		return !d.f.skip[i] && valid(wobble[i]) && wobble[i] > limit
	}, latencyMergeGap, jitterMinSeconds)
}

func (d *detector) locals() []span {
	if !d.f.gateway.responsive {
		return nil
	}
	limit := math.Max(localThresholdMS, d.gwBase*localFactor)
	return spansWhere(d.f.n, func(i int) bool {
		return !d.f.skip[i] && valid(d.gateway[i]) && d.gateway[i] > limit
	}, latencyMergeGap, latencyMinSeconds)
}

func (d *detector) dnsFailures() []span {
	var out []span
	first, last, count := -1, -1, 0
	flush := func() {
		if count >= dnsMinFailures {
			out = append(out, span{first, min(last, d.f.n-1)})
		}
		first, last, count = -1, -1, 0
	}
	for _, s := range d.in.DNS {
		if s.Second >= d.f.n {
			continue
		}
		if !s.Failed {
			flush()
			continue
		}
		if first < 0 {
			first = s.Second
		}
		last = s.Second
		count++
	}
	flush()
	return out
}

func (d *detector) describe(kind IncidentKind, s span) Incident {
	inc := Incident{
		Kind:      kind,
		From:      s.from,
		To:        s.to,
		Seconds:   s.seconds(),
		StartedAt: d.in.Session.StartedAt.Add(time.Duration(s.from) * time.Second),
		LossPct:   d.f.internet.lossBetween(s.from, s.to),
	}
	source := d.f.internet
	if kind == KindLocal {
		source = d.f.gateway
	}
	for _, v := range source.between(s.from, s.to) {
		if valid(v) {
			inc.PeakMS = math.Max(inc.PeakMS, v)
		}
	}
	usage, uploading := d.f.usage(s.from, s.to)
	inc.LinkUsagePct = usage
	app, share := d.topApp(s, uploading)
	if app != nil && share >= culpritMinSharePct {
		inc.AppID, inc.AppName, inc.AppSharePct = app.ID, app.Name, share
	}
	inc.Origin = d.origin(kind, s, usage)
	if inc.Origin != OriginCongestion {
		inc.AppID, inc.AppName, inc.AppSharePct = 0, "", 0
	}
	inc.Severity = d.severity(inc)
	inc.Title, inc.Explanation = incidentText(inc, d.baseline)
	return inc
}

func (d *detector) origin(kind IncidentKind, s span, usage float64) Origin {
	switch kind {
	case KindDNS:
		return OriginDNS
	case KindLocal:
		return OriginLocal
	}
	if d.f.gateway.responsive {
		gatewayLoss := d.f.gateway.lossBetween(s.from, s.to)
		gatewayMedian := median(d.f.gateway.between(s.from, s.to))
		slow := kind != KindOutage && gatewayMedian > math.Max(localThresholdMS, d.gwBase*localFactor)
		if gatewayLoss >= gatewayLossPct || slow {
			return OriginLocal
		}
	}
	if usage >= congestionUsagePct {
		return OriginCongestion
	}
	if d.f.isp.responsive {
		ispLoss := d.f.isp.lossBetween(s.from, s.to)
		ispMedian := median(d.f.isp.between(s.from, s.to))
		ispBase := median(d.f.clean(d.f.isp.rtt))
		if ispLoss >= gatewayLossPct || ispMedian > math.Max(ispBase*latencyFactor, ispBase+latencyMarginMS/2) {
			return OriginISP
		}
		if kind == KindLoss && ispLoss >= lossMinPct {
			return OriginISP
		}
		return OriginRoute
	}
	if d.f.gateway.responsive {
		return OriginISP
	}
	return OriginUnknown
}

func (d *detector) topApp(s span, uploading bool) (*model.App, float64) {
	total, best := int64(0), int64(0)
	var winner *model.App
	from, to := s.from/model.SlotSeconds, s.to/model.SlotSeconds
	for i := range d.in.Apps {
		sum := int64(0)
		for _, t := range d.in.Apps[i].Samples {
			if t.Slot < from || t.Slot > to {
				continue
			}
			if uploading {
				sum += t.Up
				continue
			}
			sum += t.Down
		}
		total += sum
		if sum > best {
			best, winner = sum, &d.in.Apps[i].App
		}
	}
	if total == 0 {
		return nil, 0
	}
	return winner, 100 * float64(best) / float64(total)
}

func (d *detector) severity(inc Incident) int {
	switch {
	case inc.Kind == KindOutage:
		return 3
	case inc.Seconds >= severityMajorSecond || inc.LossPct >= 10 || inc.PeakMS >= 300:
		return 2
	default:
		return 1
	}
}
