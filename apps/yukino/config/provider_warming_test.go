package config

import "testing"

func TestParseProviderWarmingDefaults(t *testing.T) {
	warming, err := parseProviderWarming(map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if warming.Mode != "off" || warming.FrequencyMS != DefaultWarmingFrequencyMS || warming.MaxIdleMS != DefaultWarmingMaxIdleMS {
		t.Fatalf("bad defaults: %+v", warming)
	}
}

func TestParseProviderWarmingValues(t *testing.T) {
	warming, err := parseProviderWarming(map[string]any{
		"mode":         "idle",
		"frequency_ms": 1000, "max_idle_ms": 2000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if warming.Mode != "idle" || warming.FrequencyMS != 1000 || warming.MaxIdleMS != 2000 {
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
		{"removed_probability", func(r map[string]any) { r["reuse_probability"] = 1 }},
		{"removed_threshold", func(r map[string]any) { r["net_benefit_threshold"] = 0 }},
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

func TestParseProviderConfigWarming(t *testing.T) {
	raw := map[string]any{
		"name": "test", "protocol": "anthropic", "base_url": "https://api.anthropic.com", "model": "claude",
		"warming": map[string]any{"mode": "streaming"},
	}
	provider, err := parseProviderConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if provider.Warming == nil || provider.Warming.Mode != "streaming" {
		t.Fatalf("warming not parsed: %+v", provider)
	}
	if len(provider.Extra) != 0 {
		t.Fatalf("warming must be a known key, got extra %+v", provider.Extra)
	}
}

func TestRejectProviderPrice(t *testing.T) {
	raw := map[string]any{
		"name": "test", "protocol": "openai", "base_url": "https://example.invalid", "model": "test",
		"price": map[string]any{"currency": "USD", "source": "test", "effective_at": "2025-01-01T00:00:00Z"},
	}
	if _, err := parseProviderConfig(raw); err == nil {
		t.Fatal("unsupported price field was accepted as extra metadata")
	}
}
