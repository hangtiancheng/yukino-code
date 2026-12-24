package llm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/openai/openai-go/option"
)

type cacheScope struct{ Project, Branch string }

func WithCacheScope(ctx context.Context, project, branch string) context.Context {
	return context.WithValue(ctx, cacheScope{}, cacheScope{project, branch})
}

func cacheScopeFrom(ctx context.Context) (cacheScope, bool) {
	scope, ok := ctx.Value(cacheScope{}).(cacheScope)
	return scope, ok
}

// cacheIdentityHash mirrors createCacheIdentity: sha256 over the stable
// (sorted-key) JSON of the identity fields.
func cacheIdentityHash(provider, endpoint, model, system string, tools []map[string]any, project, branch string) string {
	identity := map[string]any{"provider": provider, "endpoint": endpoint, "model": model, "system": system, "tools": tools, "project": project, "branch": branch}
	var raw bytes.Buffer
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(identity); err != nil {
		return ""
	}
	hash := sha256.Sum256(bytes.TrimSuffix(raw.Bytes(), []byte("\n")))
	return hex.EncodeToString(hash[:])
}

// CreateCacheIdentity exposes the identity hash for the warming scheduler.
func CreateCacheIdentity(provider, endpoint, model, system string, tools []map[string]any, project, branch string) string {
	return cacheIdentityHash(provider, endpoint, model, system, tools, project, branch)
}

func cacheIdentityFor(ctx context.Context, cfg *config.ProviderConfig, system string, tools []map[string]any) (string, bool) {
	if identity, ok := ctx.Value(cacheIdentityKey{}).(string); ok && identity != "" {
		return identity, true
	}
	scope, ok := cacheScopeFrom(ctx)
	if !ok {
		return "", false
	}
	return cacheIdentityHash(cfg.Name, cfg.BaseURL, cfg.Model, system, tools, scope.Project, scope.Branch), true
}

// hasCacheIdentity mirrors prepareCacheOptions: caching is disabled when no
// identity (scope or explicit) is present.
func hasCacheIdentity(ctx context.Context) bool {
	if identity, ok := ctx.Value(cacheIdentityKey{}).(string); ok && identity != "" {
		return true
	}
	_, ok := cacheScopeFrom(ctx)
	return ok
}

func openAICacheOptions(ctx context.Context, cfg *config.ProviderConfig, system string, tools []map[string]any) []option.RequestOption {
	mode := cfg.CacheMode()
	if mode == "off" {
		return nil
	}
	identity, ok := cacheIdentityFor(ctx, cfg, system, tools)
	if !ok || identity == "" {
		return nil
	}
	retention := "in_memory"
	if mode == "long" {
		retention = "24h"
	}
	return []option.RequestOption{option.WithJSONSet("prompt_cache_key", identity), option.WithJSONSet("prompt_cache_retention", retention)}
}

// CachePolicy mirrors cache/policy.ts CachePolicy.
type CachePolicy struct {
	Mode       string `json:"mode"`
	Reason     string `json:"reason,omitempty"`
	TTLSeconds *int   `json:"ttlSeconds,omitempty"`
	MinTokens  *int   `json:"minTokens,omitempty"`
	Mapping    string `json:"mapping,omitempty"`
	BestEffort bool   `json:"bestEffort"`
}

// ResolveCachePolicy mirrors resolveCachePolicy: only verified capability
// metadata whose mapping and TTL match the protocol enables caching.
func ResolveCachePolicy(provider *config.ProviderConfig, requested string) CachePolicy {
	if requested == "" && provider.Cache != nil {
		requested = provider.Cache.Mode
	}
	if requested == "" || requested == "off" {
		return CachePolicy{Mode: "off", BestEffort: true, Reason: "disabled"}
	}
	off := CachePolicy{Mode: "off", BestEffort: true, Reason: "unverified_or_unsupported"}
	var capability *config.CacheCapabilities
	if provider.Cache != nil {
		capability = provider.Cache.Capabilities
	}
	if capability == nil || !capability.Verified {
		return off
	}
	var window *config.CacheWindow
	switch requested {
	case "short":
		window = capability.Short
	case "long":
		window = capability.Long
	default:
		return off
	}
	if window == nil || window.TTLSeconds <= 0 || window.MinTokens == nil || *window.MinTokens < 0 {
		return off
	}
	protocolMatches := capability.Mapping == "openai_retention"
	if provider.Protocol == "anthropic" {
		protocolMatches = capability.Mapping == "anthropic_ephemeral"
	}
	ttlMatches := requested != "long" || window.TTLSeconds == 86400
	if capability.Mapping == "anthropic_ephemeral" {
		expected := 3600
		if requested == "short" {
			expected = 300
		}
		ttlMatches = window.TTLSeconds == expected
	}
	if !protocolMatches || !ttlMatches {
		return off
	}
	ttl, minTokens := window.TTLSeconds, *window.MinTokens
	return CachePolicy{
		Mode:       requested,
		TTLSeconds: &ttl,
		MinTokens:  &minTokens,
		Mapping:    capability.Mapping,
		BestEffort: true,
	}
}
