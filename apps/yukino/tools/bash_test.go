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

func TestBashShellSettings(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nexport CUSTOM_SHELL=custom\nexec /bin/sh \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "test shell"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	tool := BashTool{WorkDir: dir, ShellPath: "./test shell", ShellCommandPrefix: "printf x >> count\nexport VALUE=ready"}
	args := map[string]any{"command": `printf "$CUSTOM_SHELL-$VALUE"`}
	if tool.IsConcurrencySafe(args) {
		t.Fatal("mutating prefix cannot run concurrently")
	}
	result := tool.Execute(t.Context(), args)
	if result.IsError || !strings.Contains(result.Output, "custom-ready") {
		t.Fatal(result)
	}
	if count, err := os.ReadFile(filepath.Join(dir, "count")); err != nil || string(count) != "x" {
		t.Fatalf("prefix ran incorrectly: %q %v", count, err)
	}
}

func TestBashDescriptionField(t *testing.T) {
	tool := BashTool{WorkDir: t.TempDir()}
	result := tool.Execute(context.Background(), map[string]any{"command": "printf greeting", "description": "Print a greeting"})
	if result.IsError || !strings.Contains(result.Output, "greeting") {
		t.Fatal(result)
	}
}
