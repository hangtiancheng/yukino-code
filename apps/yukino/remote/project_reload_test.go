package remote

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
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
	write("config.yaml", "auto_retry: false\nenable_coordinator_mode: true\n")
	cfg := &config.AppConfig{RuntimePreferences: config.DefaultRuntimePreferences()}
	s.SetProjectTrust(cfg, dir, "", bootstrap.ProjectTrustOptions{Trust: project.TrustOnce})
	s.resolveProjectTrust(t.Context())
	if !s.enableCoordinatorMode {
		t.Fatal("project coordinator mode missing at initialization")
	}
	s.teamMgr = teams.NewTeamManager(dir)
	s.teamMgr.SetCoordinatorMode(s.enableCoordinatorMode)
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
	if s.teamMgr.CoordinatorEnabled() {
		t.Fatal("removed coordinator setting survived reload")
	}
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
	if msg.Type != "ask_user" || msg.Data.Purpose != "project_trust" || len(msg.Data.Questions) != 1 {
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

func TestRemoteStartupTrust(t *testing.T) {
	for _, scenario := range []string{"reconnect", "shutdown"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Chdir(t.TempDir())
			defer storage.CloseDatabase()
			if err := os.Mkdir(".yukino", 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(".yukino/config.yaml", []byte("auto_retry: false\n"), 0600); err != nil {
				t.Fatal(err)
			}
			cfg := &config.AppConfig{Providers: []config.ProviderConfig{{Name: "local", Protocol: "openai", BaseURL: "https://example.invalid", Model: "test", APIKey: "test"}}, EnableMemory: new(false)}
			s := NewServer(cfg.Providers, nil, nil, "127.0.0.1:0", false, 0, nil, false)
			s.SetProjectTrust(cfg, mustGetwd(), "", bootstrap.ProjectTrustOptions{})
			done := make(chan error, 1)
			go func() { done <- s.Run() }()
			defer s.Stop()
			var addr string
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
				s.runMu.Lock()
				if s.httpServer != nil {
					addr = s.httpServer.Addr
				}
				s.runMu.Unlock()
				if addr != "" {
					break
				}
				time.Sleep(time.Millisecond)
			}
			if addr == "" {
				t.Fatal("Remote must start listening before it asks for trust")
			}
			connect := func() (*websocket.Conn, askUserPayload) {
				t.Helper()
				conn, _, err := websocket.DefaultDialer.Dial("ws://"+addr+"/ws?token="+s.accessToken, nil)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { conn.Close() })
				if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
					t.Fatal(err)
				}
				var ask askUserPayload
				for {
					var msg struct {
						Type string          `json:"type"`
						Data json.RawMessage `json:"data"`
					}
					if err := conn.ReadJSON(&msg); err != nil {
						t.Fatal(err)
					}
					if msg.Type == "ask_user" {
						if err := json.Unmarshal(msg.Data, &ask); err != nil {
							t.Fatal(err)
						}
						break
					}
				}
				if ask.Purpose != "project_trust" || len(ask.Questions) != 1 {
					t.Fatal(ask)
				}
				return conn, ask
			}
			conn, ask := connect()
			if scenario == "reconnect" {
				conn.Close()
				again, replay := connect()
				if replay.ID != ask.ID {
					t.Fatal("expected the pending trust request on reconnect")
				}
				if err := again.WriteJSON(wsMessage{Type: "ask_user_response", Data: map[string]any{"id": ask.ID, "answers": map[string]string{ask.Questions[0].Text: "once"}}}); err != nil {
					t.Fatal(err)
				}
				readType(t, again, "connected")
				if !s.projectTrusted.Load() {
					t.Fatal("trust was not applied")
				}
			}
			go s.Stop()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("shutdown blocked by workspace trust")
			}
		})
	}
}
