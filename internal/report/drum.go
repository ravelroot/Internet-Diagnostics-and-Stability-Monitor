package report

import (
	"fmt"
	"math"
	"time"

	"sismo/internal/analysis"
)

type point struct{ x, y float64 }

type tone int

const (
	toneTrace tone = iota
	toneAlert
	toneMuted
	toneGrid
	toneLabel
)

type surface interface {
	line(points []point, width float64, color tone)
	block(x, y, w, h float64, color tone)
	label(x, y float64, text string, right bool)
}

var rowLengths = []int{60, 120, 300, 600, 1200}

const (
	maxRows       = 9
	quietMS       = 3.0
	softness      = 10.0
	fullScale     = 45.0
	amplitudeRate = 0.62
)

type drum struct {
	rowSeconds int
	rows       int
}

func newDrum(seconds int) drum {
	d := drum{rowSeconds: rowLengths[len(rowLengths)-1]}
	for _, length := range rowLengths {
		if (seconds+length-1)/length <= maxRows {
			d.rowSeconds = length
			break
		}
	}
	d.rows = max(1, (seconds+d.rowSeconds-1)/d.rowSeconds)
	return d
}

func amplitude(value, baseline float64) float64 {
	shift := math.Max(0, math.Abs(value-baseline)-quietMS)
	return math.Min(1, math.Log1p(shift/softness)/math.Log1p(fullScale))
}

func (d drum) draw(s surface, r analysis.Report, x, y, width, height, stroke float64) {
	t := r.Trace
	if len(t.Latency) == 0 {
		return
	}
	bad := make([]bool, len(t.Latency))
	outage := make([]bool, len(t.Latency))
	for _, inc := range r.Incidents {
		for i := inc.From / t.StepSeconds; i <= inc.To/t.StepSeconds && i < len(bad); i++ {
			bad[i] = true
			outage[i] = outage[i] || inc.Kind == analysis.KindOutage
		}
	}
	rowHeight := height / float64(d.rows)
	perSecond := width / float64(d.rowSeconds)
	for row := range d.rows {
		middle := y + rowHeight*(float64(row)+0.5)
		start := r.Session.StartedAt.Add(time.Duration(row*d.rowSeconds) * time.Second)
		s.label(x-stroke*8, middle, start.Format("15:04"), true)
		s.line([]point{{x, middle}, {x + width, middle}}, stroke*0.5, toneGrid)
		var current []point
		color := toneTrace
		flush := func() {
			if len(current) > 1 {
				s.line(current, stroke, color)
			}
			current = nil
		}
		first := row * d.rowSeconds / t.StepSeconds
		last := min(len(t.Latency), (row+1)*d.rowSeconds/t.StepSeconds)
		for i := first; i < last; i++ {
			px := x + float64(i*t.StepSeconds-row*d.rowSeconds)*perSecond
			if outage[i] {
				flush()
				from := i
				for i+1 < last && outage[i+1] {
					i++
				}
				s.block(px, middle-rowHeight*0.3, math.Max(stroke, float64((i-from+1)*t.StepSeconds)*perSecond), rowHeight*0.6, toneAlert)
				continue
			}
			if t.Latency[i] == nil {
				flush()
				continue
			}
			next := toneTrace
			switch {
			case t.Testing[i]:
				next = toneMuted
			case bad[i]:
				next = toneAlert
			}
			sway := amplitude(*t.Latency[i], r.Baseline) * rowHeight * amplitudeRate
			if t.Testing[i] {
				sway *= 0.25
			}
			if i%2 == 0 {
				sway = -sway
			}
			p := point{px, middle + sway}
			if next != color {
				if len(current) > 0 {
					bridge := current[len(current)-1]
					flush()
					current = append(current, bridge)
				}
				color = next
			}
			current = append(current, p)
			if t.Loss[i] > 0 && !t.Testing[i] {
				s.block(px, middle+rowHeight*0.34, math.Max(stroke, float64(t.StepSeconds)*perSecond*0.8), stroke*2.2, toneAlert)
			}
		}
		flush()
	}
}

func (d drum) caption() string {
	return fmt.Sprintf("Cada linha tem %s. Linha reta é conexão estável; tremor é instabilidade; bloco cheio é queda.", analysis.Duration(d.rowSeconds))
}
