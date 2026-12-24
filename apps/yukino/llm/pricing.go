package llm

import (
	"strconv"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

// Price is the validated provider price snapshot (ProviderPriceSchema output).
type Price = config.ProviderPrice

type PriceEstimate struct {
	Currency string
	Amount   *float64
}

func priceInstant(value string) (int64, bool) {
	if value == "" {
		return 0, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return 0, false
	}
	return parsed.UnixMilli(), true
}

// SnapshotPrice returns a copy of the provider price when now falls inside its
// effective window, otherwise nil.
func SnapshotPrice(provider *config.ProviderConfig, now int64) *Price {
	if provider == nil || provider.Price == nil {
		return nil
	}
	price := provider.Price
	at, ok := priceInstant(price.EffectiveAt)
	if !ok || now < at {
		return nil
	}
	if until, ok := priceInstant(price.EffectiveUntil); ok && now >= until {
		return nil
	}
	return clonePrice(price)
}

func clonePrice(price *Price) *Price {
	if price == nil {
		return nil
	}
	out := *price
	out.TokenRates = cloneTokenRates(price.TokenRates)
	if price.Tiers != nil {
		out.Tiers = make([]config.PriceTier, len(price.Tiers))
		for i, tier := range price.Tiers {
			out.Tiers[i] = config.PriceTier{AboveInputTokens: tier.AboveInputTokens, TokenRates: cloneTokenRates(tier.TokenRates)}
		}
	}
	return &out
}

func cloneTokenRates(rates config.TokenRates) config.TokenRates {
	out := rates
	if rates.CacheCreationTTL != nil {
		out.CacheCreationTTL = append([]config.CacheCreationRate(nil), rates.CacheCreationTTL...)
	}
	return out
}

func mergeRates(base config.TokenRates, tier config.TokenRates) config.TokenRates {
	if tier.Input != nil {
		base.Input = tier.Input
	}
	if tier.Output != nil {
		base.Output = tier.Output
	}
	if tier.CacheRead != nil {
		base.CacheRead = tier.CacheRead
	}
	if tier.CacheWrite != nil {
		base.CacheWrite = tier.CacheWrite
	}
	if tier.CacheCreationTTL != nil {
		base.CacheCreationTTL = tier.CacheCreationTTL
	}
	return base
}

// EstimateUsage mirrors pricing.ts estimateUsage: rates are currency units per
// million tokens, the tier is selected by context tokens, and any missing rate
// for nonzero tokens yields an unknown amount (never free).
func EstimateUsage(usage UsageInfo, price *Price, ttlSeconds int) (string, *float64) {
	currency := ""
	if price != nil {
		currency = price.Currency
	}
	if price == nil || currency == "" {
		return currency, nil
	}
	if usage.InputTokens < 0 || usage.OutputTokens < 0 || usage.CacheReadTokens < 0 || usage.CacheCreationTokens < 0 {
		return currency, nil
	}
	contextTokens := usage.InputTokens + usage.CacheReadTokens + usage.CacheCreationTokens
	rates := price.TokenRates
	best := -1
	for _, tier := range price.Tiers {
		if contextTokens > tier.AboveInputTokens && tier.AboveInputTokens > best {
			best = tier.AboveInputTokens
			rates = mergeRates(price.TokenRates, tier.TokenRates)
		}
	}
	total := 0.0
	for _, category := range []struct {
		tokens int
		rate   *float64
	}{
		{usage.InputTokens, rates.Input},
		{usage.OutputTokens, rates.Output},
		{usage.CacheReadTokens, rates.CacheRead},
	} {
		if category.tokens > 0 && category.rate == nil {
			return currency, nil
		}
		if category.rate != nil {
			total += float64(category.tokens) * *category.rate
		}
	}
	writes := usage.CacheCreationTokens
	if writes > 0 {
		byTTL := usage.CacheCreationByTTL
		if byTTL == nil && ttlSeconds > 0 {
			byTTL = map[string]int{strconv.Itoa(ttlSeconds): writes}
		}
		if len(rates.CacheCreationTTL) > 0 {
			if byTTL == nil {
				return currency, nil
			}
			sum := 0
			for _, tokens := range byTTL {
				if tokens < 0 {
					return currency, nil
				}
				sum += tokens
			}
			if sum != writes {
				return currency, nil
			}
			for ttl, tokens := range byTTL {
				ttlSeconds, err := strconv.Atoi(ttl)
				if err != nil {
					return currency, nil
				}
				var rate *float64
				for _, item := range rates.CacheCreationTTL {
					if item.TTLSeconds == ttlSeconds {
						rate = item.Rate
						break
					}
				}
				if tokens > 0 && rate == nil {
					return currency, nil
				}
				if rate != nil {
					total += float64(tokens) * *rate
				}
			}
		} else {
			if rates.CacheWrite == nil {
				return currency, nil
			}
			total += float64(writes) * *rates.CacheWrite
		}
	}
	amount := total / TokensPerPriceUnit
	return currency, &amount
}
