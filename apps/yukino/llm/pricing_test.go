package llm

import (
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

func rate(value float64) *float64 { return &value }

func testPrice() *Price {
	return &Price{
		TokenRates: config.TokenRates{
			Input:      rate(3),
			Output:     rate(15),
			CacheRead:  rate(0.3),
			CacheWrite: rate(3.75),
		},
		Currency:    "USD",
		Source:      "test",
		EffectiveAt: "2025-01-01T00:00:00Z",
	}
}

func TestSnapshotPriceEffectiveWindow(t *testing.T) {
	provider := &config.ProviderConfig{Price: testPrice()}
	provider.Price.EffectiveUntil = "2026-01-01T00:00:00Z"
	at := mustParseInstant(t, "2025-01-01T00:00:00Z")
	until := mustParseInstant(t, "2026-01-01T00:00:00Z")
	if SnapshotPrice(provider, at-1) != nil {
		t.Fatal("price before effective_at must be nil")
	}
	if SnapshotPrice(provider, at) == nil {
		t.Fatal("price at effective_at must be available")
	}
	if SnapshotPrice(provider, until-1) == nil {
		t.Fatal("price before effective_until must be available")
	}
	if SnapshotPrice(provider, until) != nil {
		t.Fatal("price at effective_until must be nil")
	}
	if SnapshotPrice(&config.ProviderConfig{}, at) != nil {
		t.Fatal("missing price must be nil")
	}
}

func mustParseInstant(t *testing.T, value string) int64 {
	t.Helper()
	instant, ok := priceInstant(value)
	if !ok {
		t.Fatalf("bad instant %s", value)
	}
	return instant
}

func TestEstimateUsageBasicRates(t *testing.T) {
	usage := UsageInfo{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000, CacheCreationTokens: 1_000_000}
	currency, amount := EstimateUsage(usage, testPrice(), 0)
	if currency != "USD" || amount == nil {
		t.Fatalf("expected USD amount, got %s %v", currency, amount)
	}
	want := 3.0 + 15.0 + 0.3 + 3.75
	if *amount != want {
		t.Fatalf("amount = %v, want %v", *amount, want)
	}
}

func TestEstimateUsageMissingRateIsUnknown(t *testing.T) {
	price := testPrice()
	price.Output = nil
	_, amount := EstimateUsage(UsageInfo{InputTokens: 10, OutputTokens: 5}, price, 0)
	if amount != nil {
		t.Fatal("nonzero output with missing rate must be unknown")
	}
	_, amount = EstimateUsage(UsageInfo{InputTokens: 10}, price, 0)
	if amount == nil {
		t.Fatal("zero output with missing rate must still price")
	}
	_, amount = EstimateUsage(UsageInfo{CacheCreationTokens: 10}, &Price{TokenRates: config.TokenRates{Input: rate(3)}, Currency: "USD", EffectiveAt: "2025-01-01T00:00:00Z"}, 0)
	if amount != nil {
		t.Fatal("nonzero writes with missing cache_write must be unknown")
	}
	_, amount = EstimateUsage(UsageInfo{InputTokens: 10}, nil, 0)
	if amount != nil {
		t.Fatal("nil price must be unknown")
	}
	currency, amount := EstimateUsage(UsageInfo{InputTokens: 10}, &Price{TokenRates: config.TokenRates{Input: rate(3)}, EffectiveAt: "2025-01-01T00:00:00Z"}, 0)
	if currency != "" || amount != nil {
		t.Fatal("null currency must be unknown")
	}
}

func TestEstimateUsageTierSelection(t *testing.T) {
	price := testPrice()
	price.Tiers = []config.PriceTier{
		{AboveInputTokens: 200_000, TokenRates: config.TokenRates{Input: rate(6), Output: rate(22.5), CacheRead: rate(0.6), CacheWrite: rate(7.5)}},
		{AboveInputTokens: 500_000, TokenRates: config.TokenRates{Input: rate(9)}},
	}
	usage := UsageInfo{InputTokens: 300_000}
	_, amount := EstimateUsage(usage, price, 0)
	if amount == nil {
		t.Fatal("expected amount")
	}
	want := 300_000 * 6.0 / TokensPerPriceUnit
	if *amount != want {
		t.Fatalf("tier 200k amount = %v, want %v", *amount, want)
	}
	usage = UsageInfo{InputTokens: 600_000}
	_, amount = EstimateUsage(usage, price, 0)
	want = 600_000 * 9.0 / TokensPerPriceUnit
	if amount == nil || *amount != want {
		t.Fatalf("tier 500k amount = %v, want %v", amount, want)
	}
	usage = UsageInfo{InputTokens: 200_000}
	_, amount = EstimateUsage(usage, price, 0)
	want = 200_000 * 3.0 / TokensPerPriceUnit
	if amount == nil || *amount != want {
		t.Fatalf("boundary must use base rate, got %v want %v", amount, want)
	}
}

func TestEstimateUsageTTLBreakdown(t *testing.T) {
	price := testPrice()
	price.CacheCreationTTL = []config.CacheCreationRate{
		{TTLSeconds: 300, Rate: rate(3.75)},
		{TTLSeconds: 3600, Rate: rate(6)},
	}
	usage := UsageInfo{CacheCreationTokens: 1000, CacheCreationByTTL: map[string]int{"300": 400, "3600": 600}}
	_, amount := EstimateUsage(usage, price, 0)
	want := (400*3.75 + 600*6.0) / TokensPerPriceUnit
	if amount == nil || *amount != want {
		t.Fatalf("ttl breakdown amount = %v, want %v", amount, want)
	}
	usage = UsageInfo{CacheCreationTokens: 1000, CacheCreationByTTL: map[string]int{"300": 999}}
	if _, amount := EstimateUsage(usage, price, 0); amount != nil {
		t.Fatal("breakdown not summing to writes must be unknown")
	}
	usage = UsageInfo{CacheCreationTokens: 1000}
	_, amount = EstimateUsage(usage, price, 3600)
	want = 1000 * 6.0 / TokensPerPriceUnit
	if amount == nil || *amount != want {
		t.Fatalf("ttl fallback amount = %v, want %v", amount, want)
	}
	if _, amount := EstimateUsage(usage, price, 0); amount != nil {
		t.Fatal("writes without breakdown or ttl must be unknown when ttl rates exist")
	}
	usage = UsageInfo{CacheCreationTokens: 1000, CacheCreationByTTL: map[string]int{"7200": 1000}}
	if _, amount := EstimateUsage(usage, price, 0); amount != nil {
		t.Fatal("unpriced ttl bucket must be unknown")
	}
}
