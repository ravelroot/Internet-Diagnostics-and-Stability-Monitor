package analysis

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func Whole(v float64) string {
	return group(strconv.FormatInt(int64(math.Round(v)), 10))
}

func Decimal(v float64) string {
	if math.Abs(v) >= 100 {
		return Whole(v)
	}
	digits := 1
	if math.Abs(v) < 1 {
		digits = 2
	}
	text := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', digits, 64), "0"), ".")
	if text == "" || text == "-" || text == "-0" {
		return "0"
	}
	return strings.Replace(text, ".", ",", 1)
}

func group(digits string) string {
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	return sign + strings.Join(append([]string{digits}, parts...), ".")
}

func Bytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1000
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return Decimal(v) + " " + units[i]
}

func Duration(seconds int) string {
	h, m, s := seconds/3600, seconds%3600/60, seconds%60
	var parts []string
	if h > 0 {
		parts = append(parts, fmt.Sprintf("%d h", h))
	}
	if m > 0 {
		parts = append(parts, fmt.Sprintf("%d min", m))
	}
	if (s > 0 && h == 0) || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%d s", s))
	}
	return strings.Join(parts, " ")
}

func Times(n int) string {
	if n == 1 {
		return "1 vez"
	}
	return fmt.Sprintf("%d vezes", n)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
