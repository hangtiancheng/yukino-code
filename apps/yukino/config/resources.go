package config

import (
	"fmt"
	"slices"
)

func ParseIntegerAtLeast(value any, min int) (*int, error) {
	n, err := asNumber(value)
	if err != nil || !isSafeInteger(n) || n < float64(min) {
		return nil, fmt.Errorf("expected a safe integer >= %d", min)
	}
	return new(int(n)), nil
}

type ExtensionConfig struct {
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
}

type Limits struct {
	MaxTurns        *int
	ContextWindow   *int
	MaxOutputTokens *int
}

func ParseLimits(value any) (*Limits, error) {
	record, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a mapping, got %T", value)
	}
	limits := &Limits{}
	for key, item := range record {
		var err error
		switch key {
		case "max_turns":
			limits.MaxTurns, err = ParseIntegerAtLeast(item, 1)
		case "context_window":
			limits.ContextWindow, err = ParseIntegerAtLeast(item, 1)
		case "max_output_tokens":
			limits.MaxOutputTokens, err = ParseIntegerAtLeast(item, 1)
		default:
			err = fmt.Errorf("unrecognized key")
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return limits, nil
}

func ParseExtensions(value any) ([]ExtensionConfig, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("expected a list, got %T", value)
	}
	out := make([]ExtensionConfig, 0, len(list))
	for i, item := range list {
		record, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("[%d]: expected a mapping", i)
		}
		extension := ExtensionConfig{}
		for key, entry := range record {
			var err error
			switch key {
			case "name", "path":
				var text string
				text, err = asString(entry)
				if err == nil && text == "" {
					err = fmt.Errorf("must not be empty")
				}
				if key == "name" {
					extension.Name = text
				} else {
					extension.Path = text
				}
			case "enabled":
				var enabled bool
				enabled, err = asBool(entry)
				extension.Enabled = &enabled
			default:
				err = fmt.Errorf("unrecognized key")
			}
			if err != nil {
				return nil, fmt.Errorf("[%d].%s: %w", i, key, err)
			}
		}
		if extension.Name == "" {
			return nil, fmt.Errorf("[%d].name: required", i)
		}
		out = append(out, extension)
	}
	return out, nil
}

func (l *Limits) Clone() *Limits {
	if l == nil {
		return nil
	}
	return &Limits{MaxTurns: copyValue(l.MaxTurns), ContextWindow: copyValue(l.ContextWindow), MaxOutputTokens: copyValue(l.MaxOutputTokens)}
}

func (s ResourceSettings) Clone() ResourceSettings {
	s.Paths = slices.Clone(s.Paths)
	s.Disabled = slices.Clone(s.Disabled)
	return s
}

func CloneExtensions(items []ExtensionConfig) []ExtensionConfig {
	out := slices.Clone(items)
	for i := range out {
		out[i].Enabled = copyValue(out[i].Enabled)
	}
	return out
}
