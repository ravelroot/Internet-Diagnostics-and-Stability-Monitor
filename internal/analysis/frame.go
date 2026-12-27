package analysis

import (
	"math"
	"slices"

	"sismo/internal/model"
)

const (
	testPadding         = 2
	unresponsiveLossPct = 90
)

type probeLine struct {
	rtt        []float64
	sent       []int
	lost       []int
	responsive bool
}

func newProbeLine(n int) probeLine {
	line := probeLine{rtt: make([]float64, n), sent: make([]int, n), lost: make([]int, n)}
	for i := range line.rtt {
		line.rtt[i] = gap
	}
	return line
}

func (l probeLine) lossBetween(from, to int) float64 {
	sent, lost := 0, 0
	for i := max(0, from); i <= min(to, len(l.sent)-1); i++ {
		sent += l.sent[i]
		lost += l.lost[i]
	}
	if sent == 0 {
		return 0
	}
	return 100 * float64(lost) / float64(sent)
}

func (l probeLine) between(from, to int) []float64 {
	return l.rtt[max(0, from):min(to+1, len(l.rtt))]
}

type frame struct {
	n            int
	internet     probeLine
	gateway      probeLine
	isp          probeLine
	skip         []bool
	testing      []bool
	down         []float64
	up           []float64
	signal       []int
	capacityDown float64
	capacityUp   float64
}

func buildFrame(in Input) frame {
	n := in.Session.ElapsedSeconds
	for _, t := range in.Targets {
		for _, s := range t.Samples {
			n = max(n, s.Second+1)
		}
	}
	f := frame{
		n:        n,
		internet: newProbeLine(n),
		gateway:  newProbeLine(n),
		isp:      newProbeLine(n),
		skip:     make([]bool, n),
		testing:  make([]bool, n),
		down:     make([]float64, n),
		up:       make([]float64, n),
		signal:   make([]int, n),
	}
	ignored := silentInternetTargets(in.Targets)
	for _, t := range in.Targets {
		line := &f.internet
		switch t.Target.Kind {
		case model.TargetGateway:
			line = &f.gateway
		case model.TargetISP:
			line = &f.isp
		}
		if ignored[t.Target.ID] {
			continue
		}
		for _, s := range t.Samples {
			if s.Second < 0 || s.Second >= n {
				continue
			}
			line.sent[s.Second]++
			if s.Lost {
				line.lost[s.Second]++
				continue
			}
			if !valid(line.rtt[s.Second]) || s.RTT < line.rtt[s.Second] {
				line.rtt[s.Second] = s.RTT
			}
		}
	}
	for _, s := range in.Link {
		if s.Second < 0 || s.Second >= n {
			continue
		}
		f.down[s.Second] = s.Down / 1e6
		f.up[s.Second] = s.Up / 1e6
		f.signal[s.Second] = s.Signal
		f.testing[s.Second] = s.Testing
	}
	for i := range n {
		if f.internet.sent[i] == 0 {
			f.skip[i] = true
		}
		if f.testing[i] {
			for j := max(0, i-testPadding); j <= min(n-1, i+testPadding); j++ {
				f.skip[j] = true
			}
		}
	}
	f.internet.responsive = f.internet.lossBetween(0, n) < unresponsiveLossPct
	f.gateway.responsive = slices.Max(append(f.gateway.sent, 0)) > 0 && f.gateway.lossBetween(0, n) < unresponsiveLossPct
	f.isp.responsive = slices.Max(append(f.isp.sent, 0)) > 0 && f.isp.lossBetween(0, n) < unresponsiveLossPct
	for _, t := range in.SpeedTests {
		f.capacityDown = math.Max(f.capacityDown, t.DownMbps)
		f.capacityUp = math.Max(f.capacityUp, t.UpMbps)
	}
	return f
}

func silentInternetTargets(targets []TargetSeries) map[int64]bool {
	silent := map[int64]bool{}
	alive := false
	for _, t := range targets {
		if t.Target.Kind != model.TargetInternet || len(t.Samples) == 0 {
			continue
		}
		lost := 0
		for _, s := range t.Samples {
			if s.Lost {
				lost++
			}
		}
		if lost*100 >= unresponsiveLossPct*len(t.Samples) {
			silent[t.Target.ID] = true
			continue
		}
		alive = true
	}
	if !alive {
		return map[int64]bool{}
	}
	return silent
}

func (f frame) clean(values []float64) []float64 {
	out := make([]float64, len(values))
	for i, v := range values {
		if f.skip[i] {
			out[i] = gap
			continue
		}
		out[i] = v
	}
	return out
}

func (f frame) usage(from, to int) (float64, bool) {
	down := mean(f.down[from : to+1])
	up := mean(f.up[from : to+1])
	downPct, upPct := 0.0, 0.0
	if f.capacityDown > 0 {
		downPct = 100 * down / f.capacityDown
	}
	if f.capacityUp > 0 {
		upPct = 100 * up / f.capacityUp
	}
	if upPct > downPct {
		return math.Min(upPct, 100), true
	}
	return math.Min(downPct, 100), false
}
