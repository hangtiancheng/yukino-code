package config

import (
	"encoding/json"
	"fmt"
	"maps"
)

func ParseSamplingParams(value any) (map[string]any, error) {
	params, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a JSON object")
	}
	if _, err := json.Marshal(params); err != nil {
		return nil, err
	}
	return params, nil
}

func ParseSamplingByLevel(value any) (map[string]map[string]any, error) {
	levels, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a mapping")
	}
	result := make(map[string]map[string]any, len(levels))
	for level, entry := range levels {
		if !IsValidThinkingLevel(level) {
			return nil, fmt.Errorf("invalid thinking level %q", level)
		}
		params, err := ParseSamplingParams(entry)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", level, err)
		}
		result[level] = params
	}
	return result, nil
}

func ResolveSamplingParams(p *ProviderConfig, level string, request map[string]any) map[string]any {
	if len(p.SamplingParams) == 0 && len(p.SamplingParamsByThinkingLevel) == 0 && len(request) == 0 {
		return nil
	}
	params := make(map[string]any, len(p.SamplingParams)+len(request))
	maps.Copy(params, p.SamplingParams)
	if len(p.SamplingParamsByThinkingLevel) > 0 {
		maps.Copy(params, p.SamplingParamsByThinkingLevel[ClampThinkingLevel(p, level)])
	}
	maps.Copy(params, request)
	return params
}
