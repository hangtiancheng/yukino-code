package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

const (
	MaxDisplayPadding = 3
	MinCompletionRows = 3
	MaxCompletionRows = 20
)

type DisplayPreferences struct {
	ShowThinking           bool `json:"show_thinking"`
	ExpandedTools          bool `json:"expanded_tools"`
	EditorPadding          int  `json:"editor_padding"`
	OutputPadding          int  `json:"output_padding"`
	AutocompleteMaxVisible int  `json:"autocomplete_max_visible"`
}

func DefaultDisplayPreferences() DisplayPreferences {
	return DisplayPreferences{ShowThinking: true, ExpandedTools: false, EditorPadding: 1, OutputPadding: 1, AutocompleteMaxVisible: 8}
}

type RuntimePreferences struct {
	CodeMode       CodeModeConfig     `json:"code_mode"`
	Theme          string             `json:"theme"`
	Display        DisplayPreferences `json:"display"`
	AutoCompaction bool               `json:"auto_compaction"`
	AutoRetry      bool               `json:"auto_retry"`
	SteeringMode   string             `json:"steering_mode"`
	FollowUpMode   string             `json:"follow_up_mode"`
}

func DefaultRuntimePreferences() RuntimePreferences {
	return RuntimePreferences{
		CodeMode: CodeModeConfig{Mode: "off", InlineBudget: 12000}, Theme: "auto", Display: DefaultDisplayPreferences(),
		AutoCompaction: true, AutoRetry: true, SteeringMode: "all", FollowUpMode: "one-at-a-time",
	}
}

type DisplayPatch struct {
	ShowThinking           *bool `json:"show_thinking,omitempty"`
	ExpandedTools          *bool `json:"expanded_tools,omitempty"`
	EditorPadding          *int  `json:"editor_padding,omitempty"`
	OutputPadding          *int  `json:"output_padding,omitempty"`
	AutocompleteMaxVisible *int  `json:"autocomplete_max_visible,omitempty"`
}
type CodeModePatch struct {
	Mode         *string `json:"mode,omitempty"`
	InlineBudget *int    `json:"inline_budget,omitempty"`
}
type PreferencesPatch struct {
	CodeMode       *CodeModePatch `json:"code_mode,omitempty"`
	Theme          *string        `json:"theme,omitempty"`
	Display        *DisplayPatch  `json:"display,omitempty"`
	AutoCompaction *bool          `json:"auto_compaction,omitempty"`
	AutoRetry      *bool          `json:"auto_retry,omitempty"`
	SteeringMode   *string        `json:"steering_mode,omitempty"`
	FollowUpMode   *string        `json:"follow_up_mode,omitempty"`
}

func validMode(mode string) bool { return mode == "all" || mode == "one-at-a-time" }

func ParsePreferencesPatch(raw []byte) (*PreferencesPatch, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, errors.New("invalid preferences patch")
	}
	var patch PreferencesPatch
	if err := json.Unmarshal(raw, &patch); err != nil {
		return nil, err
	}
	for key, value := range fields {
		if string(value) == "null" {
			return nil, fmt.Errorf("invalid %s", key)
		}
		switch key {
		case "theme":
			if patch.Theme == nil || !slices.Contains(ThemeModes, *patch.Theme) {
				return nil, errors.New("invalid theme")
			}
		case "auto_compaction", "auto_retry":
		case "steering_mode", "follow_up_mode":
			if key == "steering_mode" && (patch.SteeringMode == nil || !validMode(*patch.SteeringMode)) || key == "follow_up_mode" && (patch.FollowUpMode == nil || !validMode(*patch.FollowUpMode)) {
				return nil, fmt.Errorf("invalid %s", key)
			}
		case "display", "code_mode":
			var nested map[string]json.RawMessage
			if err := json.Unmarshal(value, &nested); err != nil {
				return nil, err
			}
			for k, v := range nested {
				if string(v) == "null" {
					return nil, fmt.Errorf("invalid %s.%s", key, k)
				}
				switch key + "." + k {
				case "display.show_thinking", "display.expanded_tools":
				case "display.editor_padding", "display.output_padding", "display.autocomplete_max_visible", "code_mode.inline_budget":
					lo, hi := 0, MaxDisplayPadding
					if k == "autocomplete_max_visible" {
						lo, hi = MinCompletionRows, MaxCompletionRows
					}
					if k == "inline_budget" {
						hi = 2 << 20
					}
					var n int
					if json.Unmarshal(v, &n) != nil || n < lo || n > hi {
						return nil, fmt.Errorf("%s.%s: expected integer from %d to %d", key, k, lo, hi)
					}
				case "code_mode.mode":
					if patch.CodeMode == nil || patch.CodeMode.Mode == nil {
						return nil, errors.New("invalid code_mode.mode")
					}
					switch *patch.CodeMode.Mode {
					case "off", "on", "only":
					default:
						return nil, errors.New("code_mode.mode: expected off, on or only")
					}
				default:
					return nil, fmt.Errorf("unknown %s option %q", key, k)
				}
			}
		default:
			return nil, fmt.Errorf("unknown preference %q", key)
		}
	}
	return &patch, nil
}

// MergePreferences applies a patch over base preferences.
func MergePreferences(base RuntimePreferences, patch *PreferencesPatch) RuntimePreferences {
	if patch == nil {
		return base
	}
	if patch.Theme != nil {
		base.Theme = *patch.Theme
	}
	if patch.AutoCompaction != nil {
		base.AutoCompaction = *patch.AutoCompaction
	}
	if patch.AutoRetry != nil {
		base.AutoRetry = *patch.AutoRetry
	}
	if patch.SteeringMode != nil {
		base.SteeringMode = *patch.SteeringMode
	}
	if patch.FollowUpMode != nil {
		base.FollowUpMode = *patch.FollowUpMode
	}
	if d := patch.Display; d != nil {
		if d.ShowThinking != nil {
			base.Display.ShowThinking = *d.ShowThinking
		}
		if d.ExpandedTools != nil {
			base.Display.ExpandedTools = *d.ExpandedTools
		}
		if d.EditorPadding != nil {
			base.Display.EditorPadding = *d.EditorPadding
		}
		if d.OutputPadding != nil {
			base.Display.OutputPadding = *d.OutputPadding
		}
		if d.AutocompleteMaxVisible != nil {
			base.Display.AutocompleteMaxVisible = *d.AutocompleteMaxVisible
		}
	}
	if c := patch.CodeMode; c != nil {
		if c.Mode != nil {
			base.CodeMode.Mode = *c.Mode
		}
		if c.InlineBudget != nil {
			base.CodeMode.InlineBudget = *c.InlineBudget
		}
	}
	return base
}

func preferencesFromConfig(raw map[string]any) (RuntimePreferences, error) {
	patch, err := ConfigPreferencesPatch(raw)
	return MergePreferences(DefaultRuntimePreferences(), patch), err
}

func ConfigPreferencesPatch(raw map[string]any) (*PreferencesPatch, error) {
	values := map[string]any{}
	for _, key := range []string{"theme", "display", "code_mode", "auto_retry", "auto_compaction", "steering_mode", "follow_up_mode"} {
		if v, ok := raw[key]; ok {
			values[key] = v
		}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	return ParsePreferencesPatch(data)
}

func LoadPreferences() RuntimePreferences {
	data, err := storage.ReadPrivateFileSync(GlobalConfigPath())
	var raw map[string]any
	if err != nil || yaml.Unmarshal(data, &raw) != nil {
		return DefaultRuntimePreferences()
	}
	prefs, _ := preferencesFromConfig(raw)
	return prefs
}

func withConfigLock(path string, fn func() error) error {
	if err := storage.MkdirPrivateSync(filepath.Dir(path)); err != nil {
		return err
	}
	return storage.WithFileSyncLock(path, fn)
}

func SavePreferences(path string, patch *PreferencesPatch) (RuntimePreferences, error) {
	data, err := json.Marshal(patch)
	if err != nil {
		return RuntimePreferences{}, err
	}
	if _, err = ParsePreferencesPatch(data); err != nil {
		return RuntimePreferences{}, err
	}
	var updates map[string]any
	if err = json.Unmarshal(data, &updates); err != nil {
		return RuntimePreferences{}, err
	}
	if path == "" {
		path = GlobalConfigPath()
	}
	var result RuntimePreferences
	err = withConfigLock(path, func() error {
		raw, err := readConfigRaw(path)
		if err != nil {
			return err
		}
		for k, v := range updates {
			if nested, ok := v.(map[string]any); ok {
				current := rawNode(raw, k)
				if current == nil {
					current = emptyMapping()
					rawSetNode(raw, k, current)
				}
				if current.Kind != yaml.MappingNode {
					return fmt.Errorf("%s: expected a mapping", k)
				}
				for field, val := range nested {
					rawSet(current, field, val)
				}
			} else {
				rawSet(raw, k, v)
			}
		}
		var fields map[string]any
		if err := raw.Decode(&fields); err != nil {
			return err
		}
		result, err = preferencesFromConfig(fields)
		if err != nil {
			return err
		}
		return writeConfigAtomic(path, raw)
	})
	return result, err
}

func (p PreferencesPatch) Has(field string) bool {
	switch field {
	case "theme":
		return p.Theme != nil
	case "code_mode":
		return p.CodeMode != nil
	case "display":
		return p.Display != nil
	case "auto_retry":
		return p.AutoRetry != nil
	case "auto_compaction":
		return p.AutoCompaction != nil
	case "steering_mode":
		return p.SteeringMode != nil
	case "follow_up_mode":
		return p.FollowUpMode != nil
	default:
		return false
	}
}
