package utils

import (
	"math"
	"strconv"
)

// FormatTokens follows Intl.NumberFormat's en-US compact notation with one fractional digit.
func FormatTokens[T int | int64 | float64](value T) string {
	n := math.Max(0, math.Round(float64(value)))
	if n < 1000 {
		return strconv.FormatFloat(n, 'f', 0, 64)
	}
	for _, suffix := range []string{"K", "M", "B", "T"} {
		n /= 1000
		rounded := math.Round(n*10) / 10
		if rounded < 1000 || suffix == "T" {
			return strconv.FormatFloat(rounded, 'f', -1, 64) + suffix
		}
	}
	return ""
}
