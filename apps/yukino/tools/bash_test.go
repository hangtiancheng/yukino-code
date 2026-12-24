//go:build unix

package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBashFallback(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink("/bin/sh", filepath.Join(dir, "sh")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	tool := BashTool{WorkDir: dir}
	run := func(command string) ToolResult {
		return tool.Execute(context.Background(), map[string]any{"command": command})
	}
	if result := run("printf fallback"); result.IsError || !strings.Contains(result.Output, "fallback") {
		t.Fatal(result)
	}
	if err := os.WriteFile(filepath.Join(dir, "bash"), []byte("#!/bin/sh\necho bash\nexit 9\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if result := run("printf duplicate > rerun"); !result.IsError || !strings.Contains(result.Output, "bash") {
		t.Fatal(result)
	}
	if _, err := os.Stat(filepath.Join(dir, "rerun")); !os.IsNotExist(err) {
		t.Fatal("retried failed command")
	}
}

func TestBashDescriptionField(t *testing.T) {
	tool := BashTool{WorkDir: t.TempDir()}
	result := tool.Execute(context.Background(), map[string]any{"command": "printf greeting", "description": "Print a greeting"})
	if result.IsError || !strings.Contains(result.Output, "greeting") {
		t.Fatal(result)
	}
}
