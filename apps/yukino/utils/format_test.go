package utils

import "testing"

func TestFormatTokens(t *testing.T) {
	for n, want := range map[float64]string{-5: "0", 0: "0", 999: "999", 999.5: "1K", 1000: "1K", 1049: "1K", 1050: "1.1K", 1234: "1.2K", 1250: "1.3K", 1750: "1.8K", 2250: "2.3K", 9999: "10K", 10000: "10K", 12500: "12.5K", 45678: "45.7K", 999949: "999.9K", 999950: "1M", 999999: "1M", 1_000_000: "1M", 1_250_000: "1.3M", 1_523_456: "1.5M", 2_250_000: "2.3M", 1e9: "1B", 1e12: "1T"} {
		if got := FormatTokens(n); got != want {
			t.Errorf("FormatTokens(%v) = %q, want %q", n, got, want)
		}
	}
}
