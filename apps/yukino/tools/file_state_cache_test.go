package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func TestHomePathAcrossTools(t *testing.T) {
	home, work := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cache := NewFileStateCache()
	ctx := WithExecutionContext(t.Context(), ExecutionContext{WorkDir: work, IsAgentRuntime: true, FileStateCache: cache})
	path := fixtureFile(t, home, "notes.txt", "Original note")
	const file = "~/notes.txt"
	if r := (&ReadFileTool{}).Execute(ctx, map[string]any{"file_path": file}); r.IsError || r.Output != "1\tOriginal note" || !cache.Has(path) {
		t.Fatal(r)
	}
	if r := (&EditFileTool{}).Execute(ctx, map[string]any{"file_path": file, "edits": []any{change("Original", "Edited")}}); r.IsError {
		t.Fatal(r)
	}
	if r := (&WriteFileTool{}).Execute(ctx, map[string]any{"file_path": file, "content": "Final note"}); r.IsError {
		t.Fatal(r)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "Final note" {
		t.Fatalf("%s %v", data, err)
	}
	if r := (&GrepTool{}).Execute(ctx, map[string]any{"path": "~", "pattern": "Final"}); r.IsError || !strings.Contains(r.Output, "notes.txt:1:Final note") {
		t.Fatal(r)
	}
	if r := (&GlobTool{}).Execute(ctx, map[string]any{"path": "~", "pattern": "*.txt"}); r.IsError || r.Output != "notes.txt" {
		t.Fatal(r)
	}
	if got := utils.ResolveToolPath(work, "~someone/file"); got != filepath.Join(work, "~someone", "file") {
		t.Fatal(got)
	}
}

func TestFileStateUsesFullModificationTime(t *testing.T) {
	cache := NewFileStateCache()
	path := fixtureFile(t, t.TempDir(), "file", "a")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	modified := info.ModTime()
	previous := modified.Truncate(time.Millisecond)
	if previous.Equal(modified) {
		previous = previous.Add(time.Microsecond)
	}
	cache.Record(path, previous)
	if ok, reason := cache.Check(path); ok || reason != FileModifiedError {
		t.Fatalf("same millisecond: %v %q", ok, reason)
	}
	cache.Update(path)
	if ok, reason := cache.Check(path); !ok {
		t.Fatal(reason)
	}
}
