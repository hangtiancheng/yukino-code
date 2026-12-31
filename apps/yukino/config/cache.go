package config

import (
	"bytes"
	"encoding/json"
	"errors"
)

type CacheWindow struct {
	TTLSeconds int  `json:"ttl_seconds" yaml:"ttl_seconds"`
	MinTokens  *int `json:"min_tokens" yaml:"min_tokens"`
}
type CacheCapabilities struct {
	Verified   bool         `json:"verified" yaml:"verified"`
	Mapping    string       `json:"mapping" yaml:"mapping"`
	Short      *CacheWindow `json:"short,omitempty" yaml:"short,omitempty"`
	Long       *CacheWindow `json:"long,omitempty" yaml:"long,omitempty"`
	Replayable bool         `json:"replayable" yaml:"replayable"`
}
type ProviderCache struct {
	Mode         string             `json:"mode" yaml:"mode"`
	Capabilities *CacheCapabilities `json:"capabilities,omitempty" yaml:"capabilities,omitempty"`
}

func parseProviderCache(input any) (*ProviderCache, error) {
	fields, ok := input.(map[string]any)
	if !ok {
		return nil, errors.New("expected a cache mapping")
	}
	for key, value := range fields {
		if value == nil || key != "mode" && key != "capabilities" {
			return nil, errors.New("invalid cache field")
		}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	cfg := ProviderCache{Mode: "off"}
	if err = d.Decode(&cfg); err != nil {
		return nil, err
	}
	if cfg.Mode != "off" && cfg.Mode != "short" && cfg.Mode != "long" {
		return nil, errors.New("invalid cache mode")
	}
	if c := cfg.Capabilities; c != nil {
		if !c.Verified || c.Mapping != "anthropic_ephemeral" && c.Mapping != "openai_retention" {
			return nil, errors.New("invalid cache capabilities")
		}
		for _, w := range []*CacheWindow{c.Short, c.Long} {
			if w != nil && (w.TTLSeconds <= 0 || w.MinTokens == nil || *w.MinTokens < 0) {
				return nil, errors.New("invalid cache window")
			}
		}
	}
	return &cfg, nil
}

func (p *ProviderConfig) CacheMode() string {
	if p.Cache == nil || p.Cache.Capabilities == nil {
		return "off"
	}
	mode, c := p.Cache.Mode, p.Cache.Capabilities
	w := c.Short
	switch mode {
	case "short":
	case "long":
		w = c.Long
	default:
		return "off"
	}
	if !c.Verified || w == nil || w.TTLSeconds <= 0 || w.MinTokens == nil || *w.MinTokens < 0 {
		return "off"
	}
	switch p.Protocol {
	case "anthropic":
		if c.Mapping == "anthropic_ephemeral" && (mode == "short" && w.TTLSeconds == 300 || mode == "long" && w.TTLSeconds == 3600) {
			return mode
		}
	case "openai", "openai-compat":
		if c.Mapping == "openai_retention" && (mode == "short" || w.TTLSeconds == 86400) {
			return mode
		}
	}
	return "off"
}
