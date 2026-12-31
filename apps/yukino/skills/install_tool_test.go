package skills

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallSkillFromLocalFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := t.TempDir()
	source := filepath.Join(cwd, "source.md")
	if err := os.WriteFile(source, []byte("---\nname: local\ndescription: local skill\n---\nbody"), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog := NewCatalog()
	installed := false
	tool := &InstallSkillTool{Cwd: cwd, Catalog: catalog, OnInstalled: func() { installed = true }}
	result := tool.Execute(context.Background(), map[string]any{"source": "source.md"})
	if result.IsError {
		t.Fatalf("install failed: %s", result.Output)
	}
	destination := filepath.Join(home, ".yukino", SkillsDirName, "local", SkillFileName)
	if _, err := os.Stat(destination); err != nil {
		t.Fatalf("destination missing: %v", err)
	}
	if !installed {
		t.Fatal("OnInstalled not called")
	}
	if !strings.Contains(result.Output, destination) {
		t.Fatalf("output = %q", result.Output)
	}
}

func TestInstallSkillNameOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := t.TempDir()
	source := filepath.Join(cwd, "source.md")
	if err := os.WriteFile(source, []byte("---\nname: original\ndescription: d\n---\nbody"), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := &InstallSkillTool{Cwd: cwd, Catalog: NewCatalog()}
	result := tool.Execute(context.Background(), map[string]any{"source": "source.md", "name": "renamed"})
	if result.IsError {
		t.Fatalf("install failed: %s", result.Output)
	}
	data, err := os.ReadFile(filepath.Join(home, ".yukino", SkillsDirName, "renamed", SkillFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "name: renamed") {
		t.Fatalf("frontmatter not renamed: %q", data)
	}
}

func TestInstallSkillValidation(t *testing.T) {
	cwd := t.TempDir()
	tool := &InstallSkillTool{Cwd: cwd, Catalog: NewCatalog()}
	if got := tool.Execute(context.Background(), map[string]any{}); !got.IsError || got.Output != SourceRequiredError {
		t.Fatalf("missing source = %+v", got)
	}
	if err := os.WriteFile(filepath.Join(cwd, "bad.md"), []byte("no frontmatter"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := tool.Execute(context.Background(), map[string]any{"source": "bad.md"}); !got.IsError || got.Output != InvalidSkillSourceError {
		t.Fatalf("invalid source = %+v", got)
	}
	if err := os.WriteFile(filepath.Join(cwd, "ok.md"), []byte("---\nname: ok\n---\nbody"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := tool.Execute(context.Background(), map[string]any{"source": "ok.md", "name": "bad name"}); !got.IsError || got.Output != InvalidSkillNameError {
		t.Fatalf("invalid name = %+v", got)
	}
}

func TestInstallSkillRejectsLinksAndInvalidNames(t *testing.T) {
	cwd := t.TempDir()
	source := writeSkill(t, cwd, "source", "---\nname: demo\n---\nbody")
	tool := InstallSkillTool{Cwd: cwd, Catalog: NewCatalog()}
	for _, name := range []string{".", "..", "a/../../outside", "C:\\outside", "/absolute", "a b", "demo.", "🐈"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			if result := tool.Execute(t.Context(), map[string]any{"source": source, "name": name}); !result.IsError || result.Output != InvalidSkillNameError {
				t.Fatal(result)
			}
		})
	}
	for _, part := range []string{".yukino", ".yukino/skills", ".yukino/skills/demo", ".yukino/skills/demo/SKILL.md"} {
		for _, dangling := range []bool{false, true} {
			t.Run(part, func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				destination := filepath.Join(home, part)
				if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
					t.Fatal(err)
				}
				target := t.TempDir()
				if dangling {
					target = filepath.Join(target, "missing")
				} else if strings.HasSuffix(part, ".md") {
					target = source
				}
				if err := os.Symlink(target, destination); err != nil {
					t.Fatal(err)
				}
				if result := tool.Execute(t.Context(), map[string]any{"source": source}); !result.IsError {
					t.Fatal(result)
				}
				if _, err := os.Readlink(destination); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestInstallReplacesHardlinkAndPreservesMetadata(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := t.TempDir()
	source := writeSkill(t, cwd, "source", "---\nname: original\ncustom: {enabled: true}\n---\nbody")
	other := filepath.Join(cwd, "other")
	if err := os.WriteFile(other, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(home, ".yukino", "skills", "renamed", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(other, dest); err != nil {
		t.Fatal(err)
	}
	tool := InstallSkillTool{Cwd: cwd, Catalog: LoadCatalog(cwd)}
	if result := tool.Execute(t.Context(), map[string]any{"source": source, "name": "renamed"}); result.IsError {
		t.Fatal(result)
	}
	if got, err := os.ReadFile(other); err != nil || string(got) != "original" {
		t.Fatal(string(got), err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	skill, meta, ok := ParseSkillFile(string(data))
	if !ok || skill.Meta.Name != "renamed" || meta["custom"].(map[string]any)["enabled"] != true || !tool.Catalog.Has("renamed") {
		t.Fatal(meta)
	}
}

func TestInstallCanceledBeforeIO(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, source := range []string{"missing", "https://example.com/skill"} {
		tool := InstallSkillTool{Cwd: t.TempDir(), Catalog: NewCatalog()}
		got := tool.Execute(ctx, map[string]any{"source": source})
		if !got.IsError || !strings.Contains(got.Output, context.Canceled.Error()) {
			t.Fatal(got)
		}
	}
}
