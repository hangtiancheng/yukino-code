package config

import (
	"reflect"
	"testing"
)

func TestProviderModelOverrides(t *testing.T) {
	p := ProviderConfig{Name: "local", Protocol: "anthropic", BaseURL: "https://example.invalid/v1", APIKey: "fresh", Model: "B", Thinking: "low", Reasoning: new(true), ThinkingLevelMap: map[string]LevelOverride{"low": {Effort: "low"}}, ContextWindow: 64000, MaxOutputTokens: 8192,
		Warming: &ProviderWarming{Mode: "auto"},
		Cache:   &ProviderCache{Mode: "short", Capabilities: &CacheCapabilities{Short: &CacheWindow{MinTokens: new(10)}}}}
	cloned := p.Clone()
	if !reflect.DeepEqual(cloned.WithModel("B"), p) {
		t.Fatal("same-model override lost settings")
	}
	*cloned.Reasoning = false
	cloned.ThinkingLevelMap["low"] = LevelOverride{Null: true}
	cloned.Warming.Mode = "off"
	*cloned.Cache.Capabilities.Short.MinTokens = 12
	if !*p.Reasoning || p.ThinkingLevelMap["low"].Null || p.Warming.Mode != "auto" || *p.Cache.Capabilities.Short.MinTokens != 10 {
		t.Fatal("editing a snapshot changed the original provider")
	}
	want := ProviderConfig{Name: p.Name, Protocol: p.Protocol, BaseURL: p.BaseURL, APIKey: p.APIKey, Model: "A"}
	if !reflect.DeepEqual(p.WithModel("A"), want) {
		t.Fatal("model-specific metadata carried across model change")
	}
}
