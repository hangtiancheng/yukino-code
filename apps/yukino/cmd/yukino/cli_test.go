package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func TestCLI(t *testing.T) {
	for _, tt := range []struct {
		args         []string
		kind, prompt string
	}{
		{nil, "ui", ""}, {[]string{"--resume"}, "ui", ""}, {[]string{"--resume=saved"}, "ui", ""},
		{[]string{"--remote"}, "remote", ""}, {[]string{"--a2a", "9000"}, "a2a", ""},
		{[]string{"--help"}, "help", ""}, {[]string{"-v"}, "version", ""}, {[]string{"update", "--tag=canary"}, "update", ""},
		{[]string{"-p", "hello", "--name", "session", "--no-project-resources"}, "print", "hello"}, {[]string{"--stdin"}, "print", ""}, {[]string{"-p", "-"}, "print", ""},
		{[]string{"中文", "task", "--output-format=stream-json"}, "print", "中文 task"},
		{[]string{"--", "--raw", "data"}, "print", "--raw data"}, {[]string{"--resume", "saved", "-p", "next"}, "print", "next"},
	} {
		m, err := parseCliArgs(tt.args)
		if err != nil || m.Kind != tt.kind || m.Prompt != tt.prompt {
			t.Errorf("%q: %+v %v", tt.args, m, err)
		}
	}
	for _, args := range [][]string{{""}, {"-p"}, {"--remote", "--a2a"}, {"--remote", "-p", "task"}, {"--resume", "-p", "hi"}, {"--resume="}, {"--stdin", "--continue", "--session", "saved"}, {"--output-format", "text"}, {"--bogus"}, {"-p", "hello", "--trust-project", "--no-project-resources"}, {"-p", "x", "y"}, {"--tools", "ReadFile,,Grep", "x"}, {"--tools", "Grep", "--no-tools", "x"}, {"--thinking", "bad", "x"}, {"--permission-mode", "all", "x"}, {"--no-persist", "--session", "saved", "x"}, {"--system-prompt", "a", "--system-prompt-file", "p", "x"}} {
		if m, err := parseCliArgs(args); err == nil {
			t.Errorf("%q unexpectedly accepted: %+v", args, m)
		}
	}
}
func TestYOLOInvocation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	path := filepath.Join(dir, "config.yaml")
	const contents = "providers: []\npermission_mode: plan\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{{[]string{"--yolo"}, "bypassPermissions"}, {nil, "plan"}} {
		m, err := parseCliArgs(append([]string{"--config", path, "--no-project-resources", "--cwd", dir}, tc.args...))
		if err != nil {
			t.Fatal(err)
		}
		cfg, _, err := loadRuntimeConfig(&m, nil)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.PermissionMode != tc.want {
			t.Fatalf("got %s, want %s", cfg.PermissionMode, tc.want)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != contents {
			t.Fatalf("config changed: %q %v", data, err)
		}
	}
	for _, args := range [][]string{{"--yolo=false"}, {"--permission-mode", "plan", "--yolo"}, {"--yolo", "--permission-mode=default"}} {
		if _, err := parseCliArgs(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestInvocation(t *testing.T) {
	t.Chdir(t.TempDir())
	path := "data.txt"
	if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := parseCliArgs([]string{"hello", "--stdin", "--tools", "Grep, ReadFile,Grep", "--exclude-tools", "Grep", "--attachment", path, "--system-prompt", "base", "--append-system-prompt-file", path})
	if err != nil {
		t.Fatal(err)
	}
	invocation, err := m.Print.invocation()
	if err != nil || invocation.Policy.Allows("Bash") || invocation.Policy.Allows("Grep") || !invocation.Policy.Allows("ReadFile") {
		t.Fatal(m)
	}
	msg, err := m.input(t.Context(), strings.NewReader("world"))
	if err != nil || msg.Content != "hello\nworld" || len(msg.ContentBlocks) != 1 || msg.ContentBlocks[0]["text"] != "<attachment path=\""+path+"\">\ndata\n</attachment>" {
		t.Fatal(msg, err)
	}
	if text, err := m.Print.systemPrompt("", ""); err != nil || text != "base\n\ndata" {
		t.Fatal(text, err)
	}
	for _, text := range []string{"\xff", "\x00", strings.Repeat("x", maxInvocationText+1)} {
		if _, err := readInvocationText(strings.NewReader(text), false); err == nil {
			t.Fatal("invalid text accepted")
		}
	}
}

func TestInvocationTextBoundaries(t *testing.T) {
	t.Chdir(t.TempDir())
	const script = `process.exit(42); require("node:fs").writeFileSync("secret", "x");`
	for i, content := range []string{script, "\x00\x01\x02", "\xff", strings.Repeat("x", maxInvocationText+1)} {
		if err := os.WriteFile("prompt.js", []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := invocationFile("prompt.js")
		if (i == 0 && (err != nil || got != script)) || (i != 0 && err == nil) {
			t.Fatal(i, err)
		}
	}
	if _, err := os.Stat("secret"); !os.IsNotExist(err) {
		t.Fatal("prompt file was executed")
	}
	const unicode = "雪之下的代码\x00测试"
	got, err := readInvocationText(iotest.OneByteReader(strings.NewReader(unicode)), true)
	if err != nil || got != unicode {
		t.Fatal(got, err)
	}
}

func TestInvocationRelativeConfigPersistsAfterDirectoryChange(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	t.Chdir(t.TempDir())
	project := t.TempDir()
	path := filepath.Join(project, "custom.yaml")
	if err := os.WriteFile(path, []byte("providers:\n  - name: local\n    protocol: openai\n    model: fixture\n    base_url: https://fixture.invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	mode, err := parseCliArgs([]string{"--cwd", project, "--config", "custom.yaml", "--no-persist", "-p", "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if err := mode.prepareDirectory(); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := loadRuntimeConfig(&mode, nil)
	if err != nil || len(cfg.Providers) != 1 || cfg.Providers[0].Name != "local" {
		t.Fatal(err)
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil || mode.Print.Config != canonical {
		t.Fatal(mode.Print.Config, err)
	}
	t.Chdir(home)
	if _, err := config.SavePreferences(mode.Print.Config, &config.PreferencesPatch{AutoRetry: new(false)}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "auto_retry: false") {
		t.Fatal(err, string(data))
	}
}

func TestInvocationModelOverrideKeepsOnlySelectedCredentials(t *testing.T) {
	selected := config.ProviderConfig{Name: "selected", Protocol: "openai", BaseURL: "https://local.invalid/v1", APIKey: "selected-key", Model: "old", ContextWindow: 500, Reasoning: new(false), Price: &config.ProviderPrice{}}
	other := selected
	other.Name, other.APIKey, other.Model = "other", "other-key", "new"
	opts := printOptions{Provider: selected.Name, Model: other.Model}
	p, err := opts.provider(&config.AppConfig{Providers: []config.ProviderConfig{selected, other}})
	if err != nil || p.APIKey != selected.APIKey || p.Model != other.Model || p.Name != selected.Name || p.ContextWindow == 500 || p.Price != nil || p.Reasoning != nil {
		t.Fatal(p, err)
	}
}

func TestSwitchProjectRechecksTrustAndRevision(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd, other := t.TempDir(), t.TempDir()
	t.Chdir(cwd)
	id := session.NewID()
	save := func() {
		t.Helper()
		if err := session.SaveMessage(other, id, session.Message{Role: "user", Content: "hello"}); err != nil {
			t.Fatal(err)
		}
	}
	prepare := func() *session.PreparedRestoration {
		t.Helper()
		p, choose, err := session.PrepareInteractiveResume(cwd, session.ResumeTargetPayload{Cwd: other, ID: id})
		if err != nil || choose || p.Copy {
			t.Fatal(err, p)
		}
		return p
	}
	save()
	p := prepare()
	save()
	mode := cliMode{Cwd: cwd, Kind: "ui", Print: printOptions{TrustProject: true, Provider: "old", Model: "old", Thinking: "high"}}
	if mode.switchProject(p) == nil || mode.Cwd != cwd {
		t.Fatal("stale restoration succeeded")
	}
	if err := mode.switchProject(prepare()); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// Restoration canonicalizes symlinked paths (macOS TMPDIR is /var -> /private/var).
	canonical, err := filepath.EvalSymlinks(other)
	if err != nil || wd != mode.Cwd || mode.Cwd != canonical || mode.Resume != id || mode.Print.TrustProject || mode.Print.explicitProvider() {
		t.Fatal(err, mode)
	}
}

func TestMemoryInvocationIsolatedFromPersistentSessions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	if err := storage.CloseDatabase(); err != nil {
		t.Fatal(err)
	}
	if err := storage.UseMemoryDatabase(); err != nil {
		t.Fatal(err)
	}
	id := session.NewID()
	if err := session.SaveMessage(cwd, id, session.Message{Role: "user", Content: "ephemeral"}); err != nil {
		t.Fatal(err)
	}
	if len(session.ListSessions(cwd)) != 1 {
		t.Fatal("session not available during invocation")
	}
	if err := storage.CloseDatabase(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(storage.YukinoPath(storage.DatabaseName)); !os.IsNotExist(err) {
		t.Fatal("persisted database", err)
	}
	if len(session.ListSessions(cwd)) != 0 {
		t.Fatal("session survived close")
	}
}
