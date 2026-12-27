package analysis

import (
	"math"
	"slices"
)

var gap = math.NaN()

func valid(v float64) bool { return !math.IsNaN(v) }

func compact(values []float64) []float64 {
	out := make([]float64, 0, len(values))
	for _, v := range values {
		if valid(v) {
			out = append(out, v)
		}
	}
	return out
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := p * float64(len(sorted)-1)
	low := int(math.Floor(pos))
	high := int(math.Ceil(pos))
	return sorted[low] + (sorted[high]-sorted[low])*(pos-float64(low))
}

func median(values []float64) float64 {
	v := compact(values)
	slices.Sort(v)
	return percentile(v, 0.5)
}

func mean(values []float64) float64 {
	sum, n := 0.0, 0
	for _, v := range values {
		if valid(v) {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func Jitter(values []float64) float64 {
	sum, n := 0.0, 0
	for i := 1; i < len(values); i++ {
		if valid(values[i]) && valid(values[i-1]) {
			sum += math.Abs(values[i] - values[i-1])
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func rollingMedian(values []float64, width int) []float64 {
	out := make([]float64, len(values))
	window := make([]float64, 0, width)
	for i := range values {
		window = window[:0]
		for j := max(0, i-width/2); j <= min(len(values)-1, i+width/2); j++ {
			if valid(values[j]) {
				window = append(window, values[j])
			}
		}
		if len(window) == 0 {
			out[i] = gap
			continue
		}
		slices.Sort(window)
		out[i] = percentile(window, 0.5)
	}
	return out
}

func rollingJitter(values []float64, width int) []float64 {
	out := make([]float64, len(values))
	sum, n := 0.0, 0
	diff := func(i int) (float64, bool) {
		if i < 1 || i >= len(values) || !valid(values[i]) || !valid(values[i-1]) {
			return 0, false
		}
		return math.Abs(values[i] - values[i-1]), true
	}
	for i := range values {
		if d, ok := diff(i); ok {
			sum += d
			n++
		}
		if d, ok := diff(i - width); ok {
			sum -= d
			n--
		}
		if n < width/2 {
			out[i] = gap
			continue
		}
		out[i] = sum / float64(n)
	}
	return out
}

type span struct{ from, to int }

func (s span) seconds() int { return s.to - s.from + 1 }

func (s span) overlaps(o span) bool { return s.from <= o.to && o.from <= s.to }

func spansWhere(n int, match func(int) bool, maxGap, minLength int) []span {
	var out []span
	current := span{-1, -1}
	flush := func() {
		if current.from >= 0 && current.seconds() >= minLength {
			out = append(out, current)
		}
	}
	for i := range n {
		if !match(i) {
			continue
		}
		if current.from >= 0 && i-current.to-1 <= maxGap {
			current.to = i
			continue
		}
		flush()
		current = span{i, i}
	}
	flush()
	return out
}
