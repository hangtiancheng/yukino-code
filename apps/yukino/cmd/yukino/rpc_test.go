package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func TestRPCResume(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	t.Chdir(t.TempDir())
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("providers:\n  - name: local\n    model: test\n    api_key: test\n    protocol: openai-compat\n    base_url: http://127.0.0.1:1/v1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	id := session.NewID()
	if err := session.SaveMessage(cwd, id, session.Message{Role: "user", Content: "first", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--session", id}, {"--resume", id}, {"--continue"}} {
		t.Run(args[0], func(t *testing.T) {
			mode, err := parseCliArgs(append([]string{"--rpc", "--config", cfgPath, "--permission-mode", "plan", "--no-project-resources"}, args...))
			if err != nil {
				t.Fatal(err)
			}
			if err := mode.prepareDirectory(); err != nil {
				t.Fatal(err)
			}
			cfg, hooks, err := loadRuntimeConfig(&mode, nil)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.PermissionMode != "plan" {
				t.Fatal(cfg.PermissionMode)
			}
			input, err := os.Open(os.DevNull)
			if err != nil {
				t.Fatal(err)
			}
			old := os.Stdin
			os.Stdin = input
			defer func() { os.Stdin = old; input.Close() }()
			var code int
			out := captureStdout(t, func() { code = runRpcMode(mode, cfg, hooks) })
			if code != 0 {
				t.Fatalf("rpc exit %d: %q", code, out)
			}
			init := decodeLine(t, out)
			event, ok := init["event"].(map[string]any)
			if !ok || init["type"] != "event" || init["sessionId"] != id || event["type"] != "initialized" || event["sessionId"] != id {
				t.Fatal(init)
			}
		})
	}
}
