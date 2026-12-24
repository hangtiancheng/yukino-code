package commands

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func seedTransferSession(t *testing.T, cwd, id string) {
	t.Helper()
	input, err := history.RecordInput(history.InputOptions{Cwd: cwd, SessionID: &id, Source: "cli", Text: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.SaveUserMessage(cwd, id, input, session.Message{Role: "user", Content: "first"}); err != nil {
		t.Fatal(err)
	}
	if err := session.SaveMessage(cwd, id, session.Message{Role: "assistant", Content: "reply"}); err != nil {
		t.Fatal(err)
	}
}

func transferFiles(t *testing.T, cwd, id string) *SessionFiles {
	t.Helper()
	registry := tools.NewRegistry()
	registry.Register(&tools.ReadFileTool{})
	registry.Register(&tools.WriteFileTool{})
	a := agent.New(nil, registry, "anthropic")
	a.WorkDir = cwd
	a.SetSessionID(id)
	a.Checker = permissions.NewChecker(nil, nil, permissions.ModeDefault)
	a.Checker.Policy = func(tools.Tool, map[string]any) permissions.Decision {
		return permissions.Decision{Effect: permissions.Allow}
	}
	return &SessionFiles{Context: t.Context(), Agent: a}
}

func transferRunner(t *testing.T, cwd, id string) func(string, string) string {
	t.Helper()
	registry := CreateDefaultRegistry()
	files := transferFiles(t, cwd, id)
	return func(name, args string) string {
		t.Helper()
		cmd := registry.Find(name)
		if cmd == nil {
			t.Fatalf("command %q not registered", name)
		}
		return cmd.Handler(&Context{Cwd: cwd, SessionID: id, Args: args, SessionFiles: files})
	}
}

func TestExportCommandJsonlAndHTML(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := session.NewID()
	seedTransferSession(t, cwd, id)
	run := transferRunner(t, cwd, id)
	outDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	jsonlPath := filepath.Join(outDir, "session.jsonl")
	if got := run("export", jsonlPath); !strings.Contains(got, "Saved export") {
		t.Fatalf("export jsonl = %q", got)
	}
	if raw, err := os.ReadFile(jsonlPath); err != nil || len(raw) == 0 {
		t.Fatalf("jsonl export empty: %v", err)
	}
	htmlPath := filepath.Join(outDir, "session.html")
	if got := run("export", htmlPath+" --html"); !strings.Contains(got, "Saved export") {
		t.Fatalf("export html = %q", got)
	}
	raw, err2 := os.ReadFile(htmlPath)
	if err2 != nil {
		t.Fatal(err2)
	}
	if !strings.Contains(string(raw), "<html") || !strings.Contains(string(raw), "sha256-") {
		t.Fatal("html export missing document or CSP hash")
	}
	if got := run("export", ""); !strings.Contains(got, "Usage") {
		t.Fatalf("export without file = %q", got)
	}
	if got := run("export", filepath.Join(outDir, "x")+" --bogus"); !strings.Contains(got, "Usage") {
		t.Fatalf("export unknown flag = %q", got)
	}
}

func TestCloneAndForkCommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := session.NewID()
	seedTransferSession(t, cwd, id)
	run := transferRunner(t, cwd, id)
	cloned := run("clone", "")
	if !strings.Contains(cloned, "Cloned session") {
		t.Fatalf("clone = %q", cloned)
	}
	forked := run("fork", "")
	if !strings.Contains(forked, "Forked session") {
		t.Fatalf("fork = %q", forked)
	}
	if got := run("clone", "extra"); !strings.Contains(got, "Usage") {
		t.Fatalf("clone with args = %q", got)
	}
}

func TestNameSuggestCommand(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := session.NewID()
	seedTransferSession(t, cwd, id)
	run := transferRunner(t, cwd, id)
	suggestion := run("name", "suggest")
	if !strings.Contains(suggestion, "Suggested session name") && !strings.Contains(suggestion, "No local name suggestion") {
		t.Fatalf("name suggest = %q", suggestion)
	}
	if strings.Contains(suggestion, "Adopt with") {
		token := strings.TrimSpace(strings.SplitN(suggestion, "Adopt with /name adopt ", 2)[1])
		if got := run("name", "adopt "+token); !strings.Contains(got, "Session named") {
			t.Fatalf("name adopt = %q", got)
		}
	}
}

func TestMaintenancePreviewAndDiagnostics(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := session.NewID()
	seedTransferSession(t, cwd, id)
	run := transferRunner(t, cwd, id)
	preview := run("maintenance", "preview")
	if !strings.Contains(preview, "Plan:") && !strings.Contains(preview, "Session:") {
		t.Fatalf("maintenance preview = %q", preview)
	}
	if got := run("maintenance", "bogus"); !strings.Contains(got, "Usage") {
		t.Fatalf("maintenance bogus = %q", got)
	}
	diag := run("diagnostics", "")
	if diag == "" {
		t.Fatal("diagnostics empty")
	}
}

func TestSessionFilePermissionsAndConfirmation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id := session.NewID()
	seedTransferSession(t, cwd, id)
	files := transferFiles(t, cwd, id)
	registry := CreateDefaultRegistry()
	run := func(name, args string) string {
		return registry.Find(name).Handler(&Context{SessionID: id, Cwd: cwd, SessionFiles: files, Args: args})
	}
	path := filepath.Join(cwd, "session.jsonl")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := run("export", path); got != "Overwrite canceled" {
		t.Fatal(got)
	}
	if got := run("diagnostics", path); got != "Diagnostics save canceled." {
		t.Fatal(got)
	}
	if data, _ := os.ReadFile(path); string(data) != "keep" {
		t.Fatal("overwrote without confirmation")
	}
	files.Ask = func(_ context.Context, question string, labels []string, _ bool) (string, error) {
		if labels[0] == "save" && !strings.Contains(question, "No data is uploaded.") {
			t.Fatal(question)
		}
		return labels[0], nil
	}
	if got := run("export", path+" --all"); !strings.Contains(got, "Saved export") {
		t.Fatal(got)
	}
	if got := run("import", path); !strings.Contains(got, "Imported session") {
		t.Fatal(got)
	}
	if got := run("diagnostics", path); !strings.Contains(got, "Saved diagnostics") {
		t.Fatal(got)
	}
	files.Agent.Checker.Policy = func(tool tools.Tool, _ map[string]any) permissions.Decision {
		if tool.Name() == "ReadFile" {
			return permissions.Decision{Effect: permissions.Deny, Reason: "restricted"}
		}
		return permissions.Decision{Effect: permissions.Ask}
	}
	if got := run("import", path); got != "Permission denied: restricted" {
		t.Fatal(got)
	}
	if got := run("export", path); got != "Permission denied: restricted" {
		t.Fatal(got)
	}
	files.Permission = func(_ context.Context, r tools.PermissionRequest) int {
		if r.ToolName != "WriteFile" || r.Args["file_path"] != path+".new" {
			t.Fatal(r.ToolName)
		}
		files.Agent.Registry.Register(&tools.WriteFileTool{})
		return int(agent.PermAllow)
	}
	if got := run("export", path+".new"); got != "Tool authorization revoked" {
		t.Fatal(got)
	}
	if _, err := os.Stat(path + ".new"); !os.IsNotExist(err) {
		t.Fatal("file written after revocation")
	}
}
