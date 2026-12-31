package config

import (
	"os"
	"strings"
	"sync"
	"testing"
)

func TestDefaultRuntimePreferences(t *testing.T) {
	p := DefaultRuntimePreferences()
	if p.Theme != "auto" || !p.AutoCompaction || !p.AutoRetry || p.SteeringMode != "all" || p.FollowUpMode != "one-at-a-time" {
		t.Fatalf("defaults = %#v", p)
	}
	if !p.Display.ShowThinking || p.Display.ExpandedTools || p.Display.EditorPadding != 1 || p.Display.AutocompleteMaxVisible != 8 {
		t.Fatalf("display defaults = %#v", p.Display)
	}
}

func TestParsePreferencesPatch(t *testing.T) {
	patch, err := ParsePreferencesPatch([]byte(`{"theme":"dark","auto_retry":false,"steering_mode":"one-at-a-time","display":{"show_thinking":false,"editor_padding":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	if patch.Theme == nil || *patch.Theme != "dark" || patch.AutoRetry == nil || *patch.AutoRetry || patch.SteeringMode == nil || *patch.SteeringMode != "one-at-a-time" {
		t.Fatalf("patch = %#v", patch)
	}
	if patch.Display == nil || *patch.Display.ShowThinking || *patch.Display.EditorPadding != 2 {
		t.Fatalf("display patch = %#v", patch.Display)
	}
	for _, bad := range []string{
		`{"theme":"neon"}`,
		`{"auto_retry":"yes"}`,
		`{"steering_mode":"batch"}`,
		`{"follow_up_mode":"all","unknown":1}`,
		`{"display":{"editor_padding":9}}`,
		`{"display":{"autocomplete_max_visible":1}}`,
		`{"display":{"bogus":true}}`,
		`{"display":null}`, `{"code_mode":{"mode":null}}`, `{"code_mode":{"mode":"auto"}}`, `{"code_mode":{"inline_budget":-1}}`, `{"auto_retry":null}`, `not json`,
	} {
		if _, err := ParsePreferencesPatch([]byte(bad)); err == nil {
			t.Fatalf("accepted invalid patch %s", bad)
		}
	}
}

func TestMergePreferences(t *testing.T) {
	base := DefaultRuntimePreferences()
	retry := false
	merged := MergePreferences(base, &PreferencesPatch{AutoRetry: &retry})
	if merged.AutoRetry || !merged.AutoCompaction || merged.Theme != "auto" {
		t.Fatalf("merged = %#v", merged)
	}
	if MergePreferences(base, nil) != base {
		t.Fatal("nil patch should return base")
	}
}

func TestSaveLoadPreferences(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if got := LoadPreferences(); got != DefaultRuntimePreferences() {
		t.Fatalf("empty load = %#v", got)
	}
	theme := "light"
	retry := false
	saved, err := SavePreferences("", &PreferencesPatch{Theme: &theme, AutoRetry: &retry})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Theme != "light" || saved.AutoRetry {
		t.Fatalf("saved = %#v", saved)
	}
	loaded := LoadPreferences()
	if loaded.Theme != "light" || loaded.AutoRetry || !loaded.AutoCompaction {
		t.Fatalf("loaded = %#v", loaded)
	}
	if _, err := os.Stat(GlobalConfigPath()); err != nil {
		t.Fatalf("preferences file not written: %v", err)
	}
	// A second patch merges over the persisted state.
	compaction := false
	if _, err := SavePreferences("", &PreferencesPatch{AutoCompaction: &compaction}); err != nil {
		t.Fatal(err)
	}
	merged := LoadPreferences()
	if merged.Theme != "light" || merged.AutoRetry || merged.AutoCompaction {
		t.Fatalf("merged load = %#v", merged)
	}
}

func TestConcurrentPreferencePatches(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := withConfigLock(GlobalConfigPath(), func() error {
		return os.WriteFile(GlobalConfigPath(), []byte("providers:\n  - name: retained\n"), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, raw := range []string{`{"display":{"editor_padding":2}}`, `{"display":{"expanded_tools":true}}`, `{"code_mode":{"mode":"only"}}`, `{"code_mode":{"inline_budget":0}}`, `{"auto_retry":false}`} {
		wg.Go(func() {
			patch, err := ParsePreferencesPatch([]byte(raw))
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := SavePreferences("", patch); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	p := LoadPreferences()
	if p.Display.EditorPadding != 2 || !p.Display.ExpandedTools || p.CodeMode.Mode != "only" || p.CodeMode.InlineBudget != 0 || p.AutoRetry {
		t.Fatal(p)
	}
	data, err := os.ReadFile(GlobalConfigPath())
	if err != nil || !strings.Contains(string(data), "retained") {
		t.Fatal(string(data), err)
	}
}
