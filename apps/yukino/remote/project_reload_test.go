package remote

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func TestRemoteProjectTrustReload(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	defer storage.CloseDatabase()
	dir := mustGetwd()
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(dir, ".yukino", name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("prompts/explain.md", "Explain current code")
	write("config.yaml", "auto_retry: false\n")
	cfg := &config.AppConfig{RuntimePreferences: config.DefaultRuntimePreferences()}
	s.SetProjectTrust(cfg, dir, "", bootstrap.ProjectTrustOptions{Trust: project.TrustOnce})
	s.resolveProjectTrust(t.Context())
	if err := s.refreshProjectCommands(); err != nil {
		t.Fatal(err)
	}
	if !s.projectTrusted.Load() || !s.cmdRegistry.Has("explain") || s.ag.Preferences().AutoRetry {
		t.Fatal("project config and prompt not applied")
	}
	for _, raw := range []string{`{"display":{"editor_padding":2}}`, `{"display":{"expanded_tools":true}}`} {
		_, _, err := commands.PreferenceCommand("settings", raw, s.preferences, nil, &s.preferenceOverrides)
		if err != nil {
			t.Fatal(err)
		}
	}
	write("config.yaml", "auto_retry: true\n")
	s.resolveProjectTrust(t.Context())
	if !s.projectTrusted.Load() || !s.ag.Preferences().AutoRetry {
		t.Fatal("preference changes should preserve trust")
	}
	write("workflows/task.js", "export default async function task() {}")
	server, client := dialPair(t, s)
	defer server.Close()
	done := make(chan struct{})
	go func() { defer close(done); s.resolveProjectTrust(t.Context()) }()
	var msg struct {
		Type string         `json:"type"`
		Data askUserPayload `json:"data"`
	}
	if err := client.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := client.ReadJSON(&msg); err != nil {
		t.Fatal(err)
	}
	if msg.Type != "ask_user" || len(msg.Data.Questions) != 1 {
		t.Fatal(msg)
	}
	question := msg.Data.Questions[0]
	if !strings.Contains(question.Text, "config: 1") || len(question.Options) != 3 || question.Options[1].Description != "Trust these resources until they change" {
		t.Fatal(question)
	}
	s.handleAskUserResponse(askUserResponseData{ID: msg.Data.ID, Answers: map[string]string{question.Text: "deny"}})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("trust question did not settle")
	}
	if err := s.refreshProjectCommands(); err != nil {
		t.Fatal(err)
	}
	defer s.resolvedProject.Project.Dispose()
	prefs := s.ag.Preferences()
	if s.projectTrusted.Load() || s.cmdRegistry.Has("explain") || !prefs.Display.ExpandedTools || prefs.Display.EditorPadding != 2 {
		t.Fatal(prefs)
	}
}
