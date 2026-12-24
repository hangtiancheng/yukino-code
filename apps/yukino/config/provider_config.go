package config

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func GlobalConfigPath() string {
	return storage.YukinoPath(GlobalConfigFilename)
}

// ExtraField is one unrecognized provider field, retained so provider-login
// round-trips preserve future capability metadata.
type ExtraField struct {
	Key   string
	Value any
}

// LevelOverride is one thinking_level_map entry: a null value disables the
// level, a string maps it to a provider-native reasoning effort.
type LevelOverride struct {
	Null   bool
	Effort string
}

type ProviderConfig struct {
	Cache    *ProviderCache
	Price    *ProviderPrice
	Warming  *ProviderWarming
	Name     string
	Protocol string
	BaseURL  string
	Model    string
	APIKey   string
	// Effective logical thinking level; empty means unset.
	Thinking string
	// Explicit capability metadata, never inferred from model names.
	Reasoning        *bool
	ThinkingLevelMap map[string]LevelOverride
	// Only Anthropic uses the adaptive mode; existing configurations use budgets.
	ThinkingMode string
	// Raw configured values; non-integer or non-positive entries fall back to
	// the defaults in GetContextWindow / GetMaxOutputTokens.
	ContextWindow   float64
	MaxOutputTokens float64
	// Unrecognized fields, retained so provider-login round-trips preserve
	// future capability metadata.
	Extra []ExtraField
}

var reasoningEfforts = map[string]bool{
	"none": true, "minimal": true, "low": true, "medium": true,
	"high": true, "xhigh": true, "max": true,
}

var anthropicEfforts = map[string]bool{
	"low": true, "medium": true, "high": true, "xhigh": true, "max": true,
}

// ResolveDefaultProvider returns the provider selected by default_provider,
// falling back to the first entry when the recorded index is out of range
// (e.g. a hand-edited config). Callers guarantee a non-empty list.
func ResolveDefaultProvider(providers []ProviderConfig, defaultProvider int) *ProviderConfig {
	if defaultProvider >= 0 && defaultProvider < len(providers) {
		return &providers[defaultProvider]
	}
	return &providers[0]
}

func IsValidThinkingLevel(value string) bool {
	for _, level := range ThinkingLevels {
		if level == value {
			return true
		}
	}
	return false
}

// GetThinkingLevel resolves the effective logical level, including explicit
// capability limits.
func GetThinkingLevel(provider *ProviderConfig) string {
	level := provider.Thinking
	if level == "" {
		level = DefaultThinkingLevel
	}
	return ClampThinkingLevel(provider, level)
}

// ThinkingBudgetForLevel returns the thinking token budget for a level; 0 when
// thinking is off.
func ThinkingBudgetForLevel(level string) int {
	if level == "off" {
		return 0
	}
	return ThinkingBudgets[level]
}

func ThinkingBudgetForProvider(provider *ProviderConfig, level string) int {
	effort := ToReasoningEffort(level, provider)
	if effort == "" || effort == "none" {
		return 0
	}
	return ThinkingBudgetForLevel(effort)
}

// ToReasoningEffort maps a logical level using configured capabilities, not
// model-name guesses. The empty string is the null (disabled) result.
func ToReasoningEffort(level string, provider *ProviderConfig) string {
	if provider != nil && provider.Reasoning != nil && !*provider.Reasoning {
		return ""
	}
	// Omitting reasoning can enable a server default. Off must explicitly
	// disable it, even when an off:null override was provided.
	if level == "off" {
		return "none"
	}
	if provider != nil && provider.ThinkingLevelMap != nil {
		if override, ok := provider.ThinkingLevelMap[level]; ok {
			if override.Null {
				return ""
			}
			return override.Effort
		}
	}
	if provider != nil && provider.Protocol == "anthropic" && provider.ThinkingMode == "adaptive" {
		switch level {
		case "minimal":
			return "low"
		case "xhigh":
			return "high"
		}
	}
	return level
}

// ToAnthropicThinkingEffort narrows adaptive efforts to the Anthropic SDK's
// legal values; the empty string is null.
func ToAnthropicThinkingEffort(level string, provider *ProviderConfig) string {
	effort := ToReasoningEffort(level, provider)
	if anthropicEfforts[effort] {
		return effort
	}
	return ""
}

// GetSupportedThinkingLevels lists the available logical levels; missing
// metadata preserves the existing defaults.
func GetSupportedThinkingLevels(provider *ProviderConfig) []string {
	if (provider.Reasoning != nil && !*provider.Reasoning) ||
		(provider.Protocol == "anthropic" && provider.ThinkingMode != "adaptive" &&
			GetMaxOutputTokens(provider) < MinThinkingBudgetTokens+MinThinkingAnswerTokens) {
		return []string{"off"}
	}
	supported := make([]string, 0, len(ThinkingLevels))
	for _, level := range ThinkingLevels {
		if level == "off" {
			supported = append(supported, level)
			continue
		}
		if provider.Protocol == "anthropic" && provider.ThinkingMode == "adaptive" {
			if ToAnthropicThinkingEffort(level, provider) != "" {
				supported = append(supported, level)
			}
			continue
		}
		effort := ToReasoningEffort(level, provider)
		if effort != "" && effort != "none" {
			supported = append(supported, level)
		}
	}
	return supported
}

// ClampThinkingLevel lowers unsupported requests to the nearest available
// level, never higher.
func ClampThinkingLevel(provider *ProviderConfig, level string) string {
	supported := map[string]bool{}
	for _, candidate := range GetSupportedThinkingLevels(provider) {
		supported[candidate] = true
	}
	effective := "off"
	for _, candidate := range ThinkingLevels {
		if supported[candidate] {
			effective = candidate
		}
		if candidate == level {
			break
		}
	}
	return effective
}

func WithProviderDefaults(provider ProviderConfig) ProviderConfig {
	out := provider
	out.Thinking = GetThinkingLevel(&provider)
	out.ContextWindow = float64(GetContextWindow(&provider))
	out.MaxOutputTokens = float64(GetMaxOutputTokens(&provider))
	return out
}

func isSafeInteger(value float64) bool {
	return value == math.Trunc(value) && math.Abs(value) <= float64(1<<53)
}

func GetContextWindow(provider *ProviderConfig) int {
	if isSafeInteger(provider.ContextWindow) && provider.ContextWindow > 0 {
		return int(provider.ContextWindow)
	}
	return DefaultContextWindow
}

// GetMaxOutputTokens returns the effective output cap for a provider. The
// configured value wins, otherwise the 128k fallback applies; the result never
// exceeds the context window (PI's clampMaxTokensToContext).
func GetMaxOutputTokens(provider *ProviderConfig) int {
	maxOutput := DefaultMaxOutputTokens
	if isSafeInteger(provider.MaxOutputTokens) && provider.MaxOutputTokens > 0 {
		maxOutput = int(provider.MaxOutputTokens)
	}
	if window := GetContextWindow(provider); maxOutput > window {
		return window
	}
	return maxOutput
}

func parseProviderConfig(raw map[string]any) (ProviderConfig, error) {
	var p ProviderConfig
	var err error
	for key, value := range raw {
		if !providerKnownKeys[key] {
			p.Extra = append(p.Extra, ExtraField{Key: key, Value: value})
		}
	}
	if v, ok, err := optionalValue(raw, "cache"); err != nil {
		return p, err
	} else if ok {
		p.Cache, err = parseProviderCache(v)
		if err != nil {
			return p, fmt.Errorf("cache: %w", err)
		}
	}
	if v, ok, err := optionalValue(raw, "price"); err != nil {
		return p, err
	} else if ok {
		p.Price, err = parseProviderPrice(v)
		if err != nil {
			return p, fmt.Errorf("price: %w", err)
		}
	}
	if v, ok, err := optionalValue(raw, "warming"); err != nil {
		return p, err
	} else if ok {
		p.Warming, err = parseProviderWarming(v)
		if err != nil {
			return p, fmt.Errorf("warming: %w", err)
		}
	}
	if p.Name, err = requireString(raw, "name"); err != nil {
		return p, err
	}
	if p.Protocol, err = requireString(raw, "protocol"); err != nil {
		return p, err
	}
	if !ValidProtocols[p.Protocol] {
		return p, fmt.Errorf("protocol: invalid enum value '%s'", p.Protocol)
	}
	if p.BaseURL, err = requireString(raw, "base_url"); err != nil {
		return p, err
	}
	if p.Model, err = requireString(raw, "model"); err != nil {
		return p, err
	}
	if v, ok, err := optionalValue(raw, "api_key"); err != nil {
		return p, err
	} else if ok {
		if p.APIKey, err = asString(v); err != nil {
			return p, fmt.Errorf("api_key: %w", err)
		}
	}
	if v, ok, err := optionalValue(raw, "thinking"); err != nil {
		return p, err
	} else if ok {
		level, err := asString(v)
		if err != nil {
			return p, fmt.Errorf("thinking: expected a thinking level string, got %T", v)
		}
		if !IsValidThinkingLevel(level) {
			return p, fmt.Errorf("thinking: invalid enum value '%s'", level)
		}
		p.Thinking = level
	}
	if v, ok, err := optionalValue(raw, "reasoning"); err != nil {
		return p, err
	} else if ok {
		reasoning, err := asBool(v)
		if err != nil {
			return p, fmt.Errorf("reasoning: %w", err)
		}
		p.Reasoning = &reasoning
	}
	if v, ok, err := optionalValue(raw, "thinking_level_map"); err != nil {
		return p, err
	} else if ok {
		block, ok := v.(map[string]any)
		if !ok {
			return p, fmt.Errorf("thinking_level_map: expected a mapping, got %T", v)
		}
		p.ThinkingLevelMap = map[string]LevelOverride{}
		for key, entry := range block {
			if !IsValidThinkingLevel(key) {
				return p, fmt.Errorf("thinking_level_map: unrecognized level '%s'", key)
			}
			if entry == nil {
				p.ThinkingLevelMap[key] = LevelOverride{Null: true}
				continue
			}
			effort, err := asString(entry)
			if err != nil {
				return p, fmt.Errorf("thinking_level_map.%s: expected a reasoning effort string or null", key)
			}
			if !reasoningEfforts[effort] {
				return p, fmt.Errorf("thinking_level_map.%s: invalid effort '%s'", key, effort)
			}
			if key == "off" && effort != "none" {
				return p, fmt.Errorf("thinking_level_map.off: only 'none' or null is allowed")
			}
			p.ThinkingLevelMap[key] = LevelOverride{Effort: effort}
		}
	}
	if v, ok, err := optionalValue(raw, "thinking_mode"); err != nil {
		return p, err
	} else if ok {
		mode, err := asString(v)
		if err != nil || (mode != "budget" && mode != "adaptive") {
			return p, fmt.Errorf("thinking_mode: invalid enum value '%v'", v)
		}
		p.ThinkingMode = mode
	}
	if v, ok, err := optionalValue(raw, "context_window"); err != nil {
		return p, err
	} else if ok {
		if p.ContextWindow, err = asCoercedNumber(v); err != nil {
			return p, fmt.Errorf("context_window: %w", err)
		}
	}
	if v, ok, err := optionalValue(raw, "max_output_tokens"); err != nil {
		return p, err
	} else if ok {
		if p.MaxOutputTokens, err = asCoercedNumber(v); err != nil {
			return p, fmt.Errorf("max_output_tokens: %w", err)
		}
	}
	return p, nil
}

var providerKnownKeys = map[string]bool{
	"cache": true, "price": true, "warming": true,
	"name": true, "protocol": true, "base_url": true, "model": true,
	"api_key": true, "thinking": true, "reasoning": true,
	"thinking_level_map": true, "thinking_mode": true,
	"context_window": true, "max_output_tokens": true,
}

const (
	DefaultWarmingFrequencyMS = 60_000
	DefaultWarmingMaxIdleMS   = 300_000
)

// CacheCreationRate prices one explicit cache-write TTL bucket. A nil Rate is
// an unknown price, never free.
type CacheCreationRate struct {
	TTLSeconds int      `json:"ttl_seconds" yaml:"ttl_seconds"`
	Rate       *float64 `json:"rate" yaml:"rate"`
}

// TokenRates holds currency units per million tokens; nil means unknown.
type TokenRates struct {
	Input            *float64            `json:"input,omitempty" yaml:"input,omitempty"`
	Output           *float64            `json:"output,omitempty" yaml:"output,omitempty"`
	CacheRead        *float64            `json:"cache_read,omitempty" yaml:"cache_read,omitempty"`
	CacheWrite       *float64            `json:"cache_write,omitempty" yaml:"cache_write,omitempty"`
	CacheCreationTTL []CacheCreationRate `json:"cache_creation_ttl,omitempty" yaml:"cache_creation_ttl,omitempty"`
}

type PriceTier struct {
	AboveInputTokens int `json:"above_input_tokens" yaml:"above_input_tokens"`
	TokenRates
}

// ProviderPrice mirrors ProviderPriceSchema. Currency is empty when null.
type ProviderPrice struct {
	TokenRates
	Currency       string      `json:"currency" yaml:"currency"`
	Source         string      `json:"source" yaml:"source"`
	EffectiveAt    string      `json:"effective_at" yaml:"effective_at"`
	EffectiveUntil string      `json:"effective_until,omitempty" yaml:"effective_until,omitempty"`
	Tiers          []PriceTier `json:"tiers,omitempty" yaml:"tiers,omitempty"`
}

type ProviderWarming struct {
	Mode                string  `json:"mode" yaml:"mode"`
	ReuseProbability    float64 `json:"reuse_probability" yaml:"reuse_probability"`
	NetBenefitThreshold float64 `json:"net_benefit_threshold" yaml:"net_benefit_threshold"`
	FrequencyMS         int     `json:"frequency_ms" yaml:"frequency_ms"`
	MaxIdleMS           int     `json:"max_idle_ms" yaml:"max_idle_ms"`
}

var priceRateKeys = map[string]bool{
	"input": true, "output": true, "cache_read": true, "cache_write": true,
	"cache_creation_ttl": true,
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

func parseISODatetime(value string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid ISO datetime '%s'", value)
	}
	return t, nil
}

func parseNullableRate(v any) (*float64, error) {
	if v == nil {
		return nil, nil
	}
	n, err := asNumber(v)
	if err != nil {
		return nil, err
	}
	if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return nil, fmt.Errorf("rate must be a nonnegative number")
	}
	return &n, nil
}

func parseTokenRates(raw map[string]any) (TokenRates, error) {
	var rates TokenRates
	for key := range raw {
		if !priceRateKeys[key] {
			return rates, fmt.Errorf("unrecognized key '%s'", key)
		}
	}
	var err error
	if v, ok := raw["input"]; ok {
		if rates.Input, err = parseNullableRate(v); err != nil {
			return rates, fmt.Errorf("input: %w", err)
		}
	}
	if v, ok := raw["output"]; ok {
		if rates.Output, err = parseNullableRate(v); err != nil {
			return rates, fmt.Errorf("output: %w", err)
		}
	}
	if v, ok := raw["cache_read"]; ok {
		if rates.CacheRead, err = parseNullableRate(v); err != nil {
			return rates, fmt.Errorf("cache_read: %w", err)
		}
	}
	if v, ok := raw["cache_write"]; ok {
		if rates.CacheWrite, err = parseNullableRate(v); err != nil {
			return rates, fmt.Errorf("cache_write: %w", err)
		}
	}
	if v, ok := raw["cache_creation_ttl"]; ok {
		list, ok := v.([]any)
		if !ok {
			return rates, fmt.Errorf("cache_creation_ttl: expected a list, got %T", v)
		}
		rates.CacheCreationTTL = make([]CacheCreationRate, 0, len(list))
		for _, item := range list {
			entry, ok := item.(map[string]any)
			if !ok {
				return rates, fmt.Errorf("cache_creation_ttl: expected a mapping, got %T", item)
			}
			for key := range entry {
				if key != "ttl_seconds" && key != "rate" {
					return rates, fmt.Errorf("cache_creation_ttl: unrecognized key '%s'", key)
				}
			}
			ttl, err := asNumber(entry["ttl_seconds"])
			if err != nil || ttl <= 0 || ttl != math.Trunc(ttl) {
				return rates, fmt.Errorf("cache_creation_ttl: ttl_seconds must be a positive integer")
			}
			rateValue, present := entry["rate"]
			if !present {
				return rates, fmt.Errorf("cache_creation_ttl: rate is required")
			}
			rate, err := parseNullableRate(rateValue)
			if err != nil {
				return rates, fmt.Errorf("cache_creation_ttl: rate: %w", err)
			}
			rates.CacheCreationTTL = append(rates.CacheCreationTTL, CacheCreationRate{TTLSeconds: int(ttl), Rate: rate})
		}
	}
	return rates, nil
}

func parseProviderPrice(input any) (*ProviderPrice, error) {
	raw, ok := input.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a mapping, got %T", input)
	}
	for key := range raw {
		if !priceRateKeys[key] && key != "currency" && key != "source" && key != "effective_at" && key != "effective_until" && key != "tiers" {
			return nil, fmt.Errorf("unrecognized key '%s'", key)
		}
	}
	price := &ProviderPrice{}
	currency, present := raw["currency"]
	if !present {
		return nil, fmt.Errorf("currency is required")
	}
	if currency != nil {
		value, err := asString(currency)
		if err != nil || !currencyRe.MatchString(value) {
			return nil, fmt.Errorf("currency must be a three-letter uppercase code or null")
		}
		price.Currency = value
	}
	source, err := asString(raw["source"])
	if err != nil || source == "" {
		return nil, fmt.Errorf("source must be a nonempty string")
	}
	price.Source = source
	effectiveAt, err := asString(raw["effective_at"])
	if err != nil {
		return nil, fmt.Errorf("effective_at: %w", err)
	}
	at, err := parseISODatetime(effectiveAt)
	if err != nil {
		return nil, fmt.Errorf("effective_at: %w", err)
	}
	price.EffectiveAt = effectiveAt
	if v, ok := raw["effective_until"]; ok {
		untilValue, err := asString(v)
		if err != nil {
			return nil, fmt.Errorf("effective_until: %w", err)
		}
		until, err := parseISODatetime(untilValue)
		if err != nil {
			return nil, fmt.Errorf("effective_until: %w", err)
		}
		if !until.After(at) {
			return nil, fmt.Errorf("Invalid price effective interval")
		}
		price.EffectiveUntil = untilValue
	}
	ratesRaw := make(map[string]any)
	for key, value := range raw {
		if priceRateKeys[key] {
			ratesRaw[key] = value
		}
	}
	if price.TokenRates, err = parseTokenRates(ratesRaw); err != nil {
		return nil, err
	}
	if v, ok := raw["tiers"]; ok {
		list, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("tiers: expected a list, got %T", v)
		}
		seen := map[int]bool{}
		price.Tiers = make([]PriceTier, 0, len(list))
		for _, item := range list {
			entry, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("tiers: expected a mapping, got %T", item)
			}
			for key := range entry {
				if !priceRateKeys[key] && key != "above_input_tokens" {
					return nil, fmt.Errorf("tiers: unrecognized key '%s'", key)
				}
			}
			above, err := asNumber(entry["above_input_tokens"])
			if err != nil || above < 0 || above != math.Trunc(above) {
				return nil, fmt.Errorf("tiers: above_input_tokens must be a nonnegative integer")
			}
			threshold := int(above)
			if seen[threshold] {
				return nil, fmt.Errorf("Duplicate price tier threshold")
			}
			seen[threshold] = true
			ratesRaw := make(map[string]any, len(entry))
			for key, value := range entry {
				if key != "above_input_tokens" {
					ratesRaw[key] = value
				}
			}
			rates, err := parseTokenRates(ratesRaw)
			if err != nil {
				return nil, fmt.Errorf("tiers: %w", err)
			}
			price.Tiers = append(price.Tiers, PriceTier{AboveInputTokens: threshold, TokenRates: rates})
		}
	}
	return price, nil
}

func parseProviderWarming(input any) (*ProviderWarming, error) {
	raw, ok := input.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a mapping, got %T", input)
	}
	known := map[string]bool{
		"mode": true, "reuse_probability": true, "net_benefit_threshold": true,
		"frequency_ms": true, "max_idle_ms": true,
	}
	for key := range raw {
		if !known[key] {
			return nil, fmt.Errorf("unrecognized key '%s'", key)
		}
	}
	warming := &ProviderWarming{
		Mode:        "off",
		FrequencyMS: DefaultWarmingFrequencyMS,
		MaxIdleMS:   DefaultWarmingMaxIdleMS,
	}
	if v, ok := raw["mode"]; ok {
		mode, err := asString(v)
		if err != nil || (mode != "off" && mode != "streaming" && mode != "idle") {
			return nil, fmt.Errorf("mode: invalid enum value '%v'", v)
		}
		warming.Mode = mode
	}
	if v, ok := raw["reuse_probability"]; ok {
		n, err := asNumber(v)
		if err != nil || n < 0 || n > 1 {
			return nil, fmt.Errorf("reuse_probability must be between 0 and 1")
		}
		warming.ReuseProbability = n
	}
	if v, ok := raw["net_benefit_threshold"]; ok {
		n, err := asNumber(v)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("net_benefit_threshold must be nonnegative")
		}
		warming.NetBenefitThreshold = n
	}
	for _, entry := range []struct {
		key  string
		dest *int
	}{{"frequency_ms", &warming.FrequencyMS}, {"max_idle_ms", &warming.MaxIdleMS}} {
		if v, ok := raw[entry.key]; ok {
			n, err := asNumber(v)
			if err != nil || n <= 0 || n != math.Trunc(n) {
				return nil, fmt.Errorf("%s must be a positive integer", entry.key)
			}
			*entry.dest = int(n)
		}
	}
	return warming, nil
}

func (p ProviderConfig) WithModel(model string) ProviderConfig {
	if p.Model == model {
		return p
	}
	return ProviderConfig{Name: p.Name, Protocol: p.Protocol, BaseURL: p.BaseURL, APIKey: p.APIKey, Model: model}
}

func (p ProviderConfig) Clone() ProviderConfig {
	p.Reasoning = copyValue(p.Reasoning)
	p.ThinkingLevelMap = maps.Clone(p.ThinkingLevelMap)
	p.Extra = slices.Clone(p.Extra)
	p.Warming = copyValue(p.Warming)
	if p.Cache != nil {
		p.Cache = new(*p.Cache)
		if c := p.Cache.Capabilities; c != nil {
			p.Cache.Capabilities = new(*c)
			p.Cache.Capabilities.Short = cloneWindow(c.Short)
			p.Cache.Capabilities.Long = cloneWindow(c.Long)
		}
	}
	if p.Price != nil {
		p.Price = new(*p.Price)
		p.Price.TokenRates = p.Price.TokenRates.clone()
		p.Price.Tiers = slices.Clone(p.Price.Tiers)
		for i, tier := range p.Price.Tiers {
			p.Price.Tiers[i].TokenRates = tier.TokenRates.clone()
		}
	}
	return p
}

func copyValue[T any](v *T) *T {
	if v == nil {
		return nil
	}
	return new(*v)
}

func cloneWindow(w *CacheWindow) *CacheWindow {
	if w == nil {
		return nil
	}
	return &CacheWindow{TTLSeconds: w.TTLSeconds, MinTokens: copyValue(w.MinTokens)}
}

func (r TokenRates) clone() TokenRates {
	r.Input, r.Output = copyValue(r.Input), copyValue(r.Output)
	r.CacheRead, r.CacheWrite = copyValue(r.CacheRead), copyValue(r.CacheWrite)
	r.CacheCreationTTL = slices.Clone(r.CacheCreationTTL)
	for i, rate := range r.CacheCreationTTL {
		r.CacheCreationTTL[i].Rate = copyValue(rate.Rate)
	}
	return r
}
