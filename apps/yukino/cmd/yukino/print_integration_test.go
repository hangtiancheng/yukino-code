package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
)

func TestPrintPersistenceAndResume(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	requests := make(chan []map[string]any, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any
			Tools    []any
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Tools) != 0 {
			t.Errorf("invalid request: %v, tools: %v", err, body.Tools)
		}
		requests <- body.Messages
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"chunk_1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"response"},"finish_reason":null}]}

data: {"id":"chunk_2","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: [DONE]

`)
	}))
	defer server.Close()
	cfg := &config.AppConfig{PermissionMode: "default", Providers: []config.ProviderConfig{{Name: "local", APIKey: "test", Model: "test", Protocol: "openai-compat", BaseURL: server.URL}}}
	run := func(prompt, id string, noPersist bool) {
		t.Helper()
		var code int
		var err error
		output := captureStdout(t, func() {
			var allow map[string]bool
			if id == "" {
				allow = map[string]bool{}
			}
			code, err = runPrint(cliMode{Kind: "print", Cwd: cwd, Prompt: prompt, SessionID: id, Print: printOptions{Tools: allow, NoPersist: noPersist}}, cfg, nil)
		})
		if err != nil || code != 0 || !strings.Contains(output, "response") {
			t.Fatalf("print failed %d: %v %q", code, err, output)
		}
	}
	run("temporary", "", true)
	if _, err := os.Stat(storage.YukinoPath(storage.DatabaseName)); !os.IsNotExist(err) {
		t.Fatalf("unexpected persisted state: %v", err)
	}
	seed := teams.NewTeamManager(cwd)
	if _, err := seed.CreateTeam("persisted", "", ""); err != nil {
		t.Fatal(err)
	}
	seed.CloseAll()
	cfg.EnableCoordinatorMode = true
	run("first", "", false)
	sessions := session.ListSessions(cwd)
	if len(sessions) != 1 || sessions[0].MessageCount != 2 {
		t.Fatal(sessions)
	}
	t.Chdir(t.TempDir())
	other := cliMode{Kind: "print", Continue: true}
	if err := other.prepareDirectory(); err == nil || !strings.Contains(err.Error(), "--cwd") {
		t.Fatalf("unexpected cross-directory continuation: %v", err)
	}
	mode := cliMode{Kind: "print", Continue: true, Cwd: cwd}
	if err := mode.prepareDirectory(); err != nil || mode.SessionID != sessions[0].ID {
		t.Fatalf("continue from another directory: %q %v", mode.SessionID, err)
	}
	run("second", mode.SessionID, false)
	<-requests
	first, err := json.Marshal(<-requests)
	if err != nil || strings.Contains(string(first), "# Coordinator mode") {
		t.Fatalf("unexpected coordinator reminder without project trust: %s %v", first, err)
	}
	messages := <-requests
	if n := len(messages); n < 3 || messages[n-2]["content"] != "response" {
		t.Fatal(messages)
	}
	saved, err := session.LoadSession(cwd, sessions[0].ID)
	if err != nil || len(saved) != 5 || saved[1].State == nil || len(saved[1].State.Tools) != 0 || saved[3].Content != "second" {
		t.Fatal(saved, err)
	}
}

func TestPrintStopsOnApproval(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"chunk_1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call1","type":"function","function":{"name":"WriteFile","arguments":"{\"file_path\":\"denied.txt\",\"content\":\"test\"}"}}]},"finish_reason":null}]}

data: {"id":"chunk_2","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}

data: [DONE]

`)
	}))
	defer server.Close()
	cfg := &config.AppConfig{PermissionMode: "default", Providers: []config.ProviderConfig{{Name: "local", APIKey: "test", Model: "test", Protocol: "openai-compat", BaseURL: server.URL}}}
	var code int
	var err error
	output := captureStdout(t, func() {
		code, err = runPrint(cliMode{Kind: "print", Cwd: cwd, Prompt: "write", OutputFormat: "stream-json", Print: printOptions{Tools: map[string]bool{"WriteFile": true}}}, cfg, nil)
	})
	if code != 1 || !strings.Contains(output, `"approval_required":true`) {
		t.Fatalf("print returned %d: %v %s", code, err, output)
	}
	if _, err := os.Stat(filepath.Join(cwd, "denied.txt")); !os.IsNotExist(err) {
		t.Fatalf("write executed: %v", err)
	}
}
