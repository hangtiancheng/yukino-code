package config

import (
	"testing"
)

func validPriceRaw() map[string]any {
	return map[string]any{
		"currency":     "USD",
		"source":       "https://example.com/pricing",
		"effective_at": "2025-01-01T00:00:00Z",
		"input":        3.0,
		"output":       15.0,
		"cache_read":   0.3,
		"cache_write":  3.75,
	}
}

func TestParseProviderPrice(t *testing.T) {
	raw := validPriceRaw()
	raw["effective_until"] = "2026-01-01T00:00:00Z"
	raw["cache_creation_ttl"] = []any{
		map[string]any{"ttl_seconds": 300, "rate": 3.75},
		map[string]any{"ttl_seconds": 3600, "rate": nil},
	}
	raw["tiers"] = []any{
		map[string]any{"above_input_tokens": 200000, "input": 6.0},
	}
	price, err := parseProviderPrice(raw)
	if err != nil {
		t.Fatal(err)
	}
	if price.Currency != "USD" || price.Source == "" || price.EffectiveUntil == "" {
		t.Fatalf("bad price: %+v", price)
	}
	if price.Input == nil || *price.Input != 3 || len(price.CacheCreationTTL) != 2 || price.CacheCreationTTL[1].Rate != nil {
		t.Fatalf("bad rates: %+v", price)
	}
	if len(price.Tiers) != 1 || price.Tiers[0].AboveInputTokens != 200000 || price.Tiers[0].Input == nil {
		t.Fatalf("bad tiers: %+v", price.Tiers)
	}
}

func TestParseProviderPriceNullCurrency(t *testing.T) {
	raw := validPriceRaw()
	raw["currency"] = nil
	price, err := parseProviderPrice(raw)
	if err != nil || price.Currency != "" {
		t.Fatalf("null currency must parse to empty, got %+v err %v", price, err)
	}
}

func TestParseProviderPriceRejections(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"unknown_field", func(r map[string]any) { r["bogus"] = 1 }},
		{"bad_currency", func(r map[string]any) { r["currency"] = "usd" }},
		{"missing_currency", func(r map[string]any) { delete(r, "currency") }},
		{"missing_source", func(r map[string]any) { delete(r, "source") }},
		{"empty_source", func(r map[string]any) { r["source"] = "" }},
		{"bad_effective_at", func(r map[string]any) { r["effective_at"] = "not-a-date" }},
		{"invalid_interval", func(r map[string]any) { r["effective_until"] = "2024-01-01T00:00:00Z" }},
		{"negative_rate", func(r map[string]any) { r["input"] = -1.0 }},
		{"duplicate_tier", func(r map[string]any) {
			r["tiers"] = []any{
				map[string]any{"above_input_tokens": 100, "input": 1.0},
				map[string]any{"above_input_tokens": 100, "input": 2.0},
			}
		}},
		{"unknown_tier_field", func(r map[string]any) {
			r["tiers"] = []any{map[string]any{"above_input_tokens": 100, "bogus": 1}}
		}},
		{"bad_ttl", func(r map[string]any) {
			r["cache_creation_ttl"] = []any{map[string]any{"ttl_seconds": 0, "rate": 1.0}}
		}},
		{"missing_ttl_rate", func(r map[string]any) {
			r["cache_creation_ttl"] = []any{map[string]any{"ttl_seconds": 300}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := validPriceRaw()
			tc.mutate(raw)
			if _, err := parseProviderPrice(raw); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestParseProviderWarmingDefaults(t *testing.T) {
	warming, err := parseProviderWarming(map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if warming.Mode != "off" || warming.ReuseProbability != 0 || warming.NetBenefitThreshold != 0 ||
		warming.FrequencyMS != DefaultWarmingFrequencyMS || warming.MaxIdleMS != DefaultWarmingMaxIdleMS {
		t.Fatalf("bad defaults: %+v", warming)
	}
}

func TestParseProviderWarmingValues(t *testing.T) {
	warming, err := parseProviderWarming(map[string]any{
		"mode": "idle", "reuse_probability": 0.5, "net_benefit_threshold": 0.001,
		"frequency_ms": 1000, "max_idle_ms": 2000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if warming.Mode != "idle" || warming.ReuseProbability != 0.5 || warming.FrequencyMS != 1000 || warming.MaxIdleMS != 2000 {
		t.Fatalf("bad warming: %+v", warming)
	}
}

func TestParseProviderWarmingRejections(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"unknown_field", func(r map[string]any) { r["bogus"] = 1 }},
		{"bad_mode", func(r map[string]any) { r["mode"] = "always" }},
		{"probability_high", func(r map[string]any) { r["reuse_probability"] = 1.5 }},
		{"probability_negative", func(r map[string]any) { r["reuse_probability"] = -0.1 }},
		{"negative_threshold", func(r map[string]any) { r["net_benefit_threshold"] = -1.0 }},
		{"zero_frequency", func(r map[string]any) { r["frequency_ms"] = 0 }},
		{"fractional_frequency", func(r map[string]any) { r["frequency_ms"] = 1.5 }},
		{"zero_max_idle", func(r map[string]any) { r["max_idle_ms"] = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := map[string]any{}
			tc.mutate(raw)
			if _, err := parseProviderWarming(raw); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestParseProviderConfigPriceWarming(t *testing.T) {
	raw := map[string]any{
		"name": "test", "protocol": "anthropic", "base_url": "https://api.anthropic.com", "model": "claude",
		"price":   validPriceRaw(),
		"warming": map[string]any{"mode": "streaming", "reuse_probability": 0.8},
	}
	provider, err := parseProviderConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if provider.Price == nil || provider.Warming == nil || provider.Warming.Mode != "streaming" {
		t.Fatalf("price/warming not parsed: %+v", provider)
	}
	if len(provider.Extra) != 0 {
		t.Fatalf("price/warming must be known keys, got extra %+v", provider.Extra)
	}
}
