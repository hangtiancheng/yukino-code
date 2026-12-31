package yukino_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

func TestRPCCommandParity(t *testing.T) {
	s := newTestSession(t)
	defer s.Dispose()
	for _, name := range rpc.Commands {
		if name != "get_commands" && name != "interaction_response" && s.Handlers()[name] == nil {
			t.Errorf("missing SDK handler for %s", name)
		}
	}
}
func TestSessionRuntimeControls(t *testing.T) {
	s := newTestSession(t)
	defer s.Dispose()
	call := func(name string, args map[string]any) any {
		t.Helper()
		value, err := callHandler(t, s, name, args)
		if err != nil {
			t.Fatal(name, err)
		}
		return value
	}
	call("set_settings", map[string]any{"values": map[string]any{"auto_retry": false, "code_mode": map[string]any{"mode": "only"}, "display": map[string]any{"editor_padding": 0}}, "persist": true})
	call("set_queue_mode", map[string]any{"kind": "follow_up", "mode": "all"})
	call("set_auto_compaction", map[string]any{"enabled": false})
	call("set_auto_retry", map[string]any{"enabled": true})
	prefs := call("get_settings", nil).(map[string]any)["values"].(config.RuntimePreferences)
	if !prefs.AutoRetry || prefs.AutoCompaction || prefs.Display.EditorPadding != 0 || prefs.CodeMode.Mode != "only" || prefs.FollowUpMode != "all" {
		t.Fatal(prefs)
	}
	if disk := config.LoadPreferences(); disk.AutoRetry || !disk.AutoCompaction || disk.FollowUpMode == "all" {
		t.Fatalf("unexpected persisted overrides: %+v", disk)
	}
	if call("get_queue_modes", nil).(map[string]any)["followUp"] != "all" {
		t.Fatal("queue mode")
	}
	for _, name := range []string{"get_available_models", "cycle_model", "cycle_thinking", "get_queue", "get_code_mode", "clear_queue", "stop_code_mode", "get_warming_state", "stop_warming", "resume_warming", "reload"} {
		call(name, nil)
	}
	if call("abort_retry", nil).(map[string]bool)["aborted"] || call("get_retry_state", nil) != nil {
		t.Fatal("idle retry")
	}
	if _, err := callHandler(t, s, "set_model", map[string]any{"provider": "missing", "model": "x"}); err == nil {
		t.Fatal("unknown provider")
	}
	if _, err := callHandler(t, s, "set_settings", map[string]any{"values": map[string]any{"code_mode": map[string]any{"inline_budget": -1}}}); err == nil {
		t.Fatal("invalid patch")
	}
}
func TestSessionQueueAndAttachments(t *testing.T) {
	s := newTestSession(t)
	defer s.Dispose()
	var once sync.Once
	unsubscribe := s.Subscribe(func(event any) {
		if event.(map[string]any)["type"] != "run_started" {
			return
		}
		once.Do(func() {
			source := map[string]any{"type": "base64", "media_type": "image/png", "data": "aW1hZ2U="}
			for _, name := range []string{"follow_up", "steer"} {
				_, err := callHandler(t, s, name, map[string]any{"text": "", "attachments": []any{map[string]any{"type": "image", "source": source}}})
				if err != nil {
					t.Fatal(err)
				}
			}
			source["data"] = "changed"
			entries, err := callHandler(t, s, "get_queue", nil)
			if err != nil {
				t.Fatal(err)
			}
			data, _ := json.Marshal(entries)
			if !strings.Contains(string(data), "followUp") || !strings.Contains(string(data), "steer") || strings.Contains(string(data), "changed") {
				t.Fatalf("queue %s", data)
			}
		})
	})
	defer unsubscribe()
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "first"}); err != nil {
		t.Fatal(err)
	}
	messages, err := session.LoadSession(s.Cwd(), s.SessionID())
	if err != nil || len(messages) != 0 {
		t.Fatalf("nonpersistent prompt saved messages %v %v", messages, err)
	}
	entries, _ := callHandler(t, s, "get_queue", nil)
	if len(entries.([]map[string]any)) != 0 {
		t.Fatalf("not drained: %#v", entries)
	}
}
func TestSessionRPCNavigation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	s, err := yukino.NewAgentSession(yukino.AgentSessionOptions{Cwd: t.TempDir(), Config: &config.AppConfig{}, Provider: &config.ProviderConfig{Name: "fake", Protocol: "anthropic", Model: "m"}, Client: fakeClient{}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Dispose()
	call := func(name string, args map[string]any) any {
		t.Helper()
		value, err := callHandler(t, s, name, args)
		if err != nil {
			t.Fatal(name, err)
		}
		return value
	}
	call("prompt", map[string]any{"text": "hello"})
	id := s.SessionID()
	entries := call("get_entries", nil).([]map[string]any)
	if len(entries) != 3 {
		t.Fatal(entries)
	}
	first := entries[1]["entryId"]
	call("set_metadata", map[string]any{"tags": []any{"go", "ts"}})
	call("label", map[string]any{"entryId": first, "label": "start"})
	tree, _ := json.Marshal(call("get_tree", nil))
	if !strings.Contains(string(tree), `"label":"start"`) {
		t.Fatal(string(tree))
	}
	data := call("export_session", map[string]any{"scope": "tree", "format": "jsonl", "redact": false}).(string)
	if !strings.Contains(data, "hello") {
		t.Fatal(data)
	}
	call("clone", nil)
	if s.SessionID() == id {
		t.Fatal("clone not activated")
	}
	call("switch_session", map[string]any{"sessionId": id})
	call("fork", map[string]any{"entryId": first})
	if s.SessionID() == id {
		t.Fatal("fork not activated")
	}
	call("resume_session", map[string]any{"sessionId": id})
	nav := call("navigate", map[string]any{"entryId": first}).(map[string]string)
	if nav["input"] != "hello" {
		t.Fatal(nav)
	}
	call("import_session", map[string]any{"data": data})
	if s.SessionID() == id {
		t.Fatal("import not activated")
	}
}
func TestConcurrentStateAndRotation(t *testing.T) {
	s := newTestSession(t)
	defer s.Dispose()
	var wg sync.WaitGroup
	for _, name := range []string{"get_state", "get_model", "get_settings", "new_session", "cycle_thinking"} {
		wg.Go(func() {
			for range 20 {
				_, _ = s.Handlers()[name](nil)
			}
		})
	}
	wg.Wait()
}

func TestSessionMCPRegistration(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	s, err := yukino.NewAgentSession(yukino.AgentSessionOptions{Cwd: t.TempDir(), Config: &config.AppConfig{}, Provider: &config.ProviderConfig{Name: "fake", Protocol: "anthropic", Model: "m"}, Client: fakeClient{}, PermissionMode: "bypassPermissions"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Dispose()
	add := map[string]any{"config": map[string]any{"name": "local", "command": "never-spawn", "enabled": false}}
	for _, step := range []struct {
		name string
		args map[string]any
		fail bool
	}{
		{"mcp_register", add, false},
		{"mcp_register", add, true},
		{"mcp_exposure", map[string]any{"server": "local", "exposure": "hidden"}, false},
		{"mcp_resources", map[string]any{"server": "local"}, true},
		{"mcp_unregister", map[string]any{"server": "local"}, false},
		{"mcp_unregister", map[string]any{"server": "local"}, true},
	} {
		if _, err := callHandler(t, s, step.name, step.args); (err != nil) != step.fail {
			t.Fatalf("%s: %v", step.name, err)
		}
	}
}

func TestSessionAbortAndQueueLimits(t *testing.T) {
	s := newTestSession(t)
	defer s.Dispose()
	unsub := s.Subscribe(func(event any) {
		if event.(map[string]any)["type"] != "run_started" {
			return
		}
		for i := range 128 {
			_, err := callHandler(t, s, "follow_up", map[string]any{"text": "queued"})
			if (err != nil) != (i == 127) {
				t.Fatalf("entry %d: %v", i, err)
			}
		}
		if _, err := callHandler(t, s, "abort", map[string]any{"scope": "session"}); err != nil {
			t.Fatal(err)
		}
	})
	defer unsub()
	result, err := callHandler(t, s, "prompt", map[string]any{"text": "start"})
	if err != nil || result.(*yukino.PromptResult).Status != "aborted" || result.(*yukino.PromptResult).StopReason != "interrupted" {
		t.Fatal(result, err)
	}
	if queued, err := callHandler(t, s, "get_queue", nil); err != nil || len(queued.([]map[string]any)) > 0 {
		t.Fatal(queued, err)
	}
	s.BeginShutdown()
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "late"}); err == nil {
		t.Fatal("started after shutdown")
	}
}

func TestPromptWireFormat(t *testing.T) {
	s := newTestSession(t)
	defer s.Dispose()
	if _, err := callHandler(t, s, "prompt", map[string]any{"text": "", "attachments": []any{map[string]any{"type": "tool_reference", "tool_name": "Bash"}}}); err == nil {
		t.Fatal("accepted tool reference")
	}
	result, err := callHandler(t, s, "prompt", map[string]any{"text": "start", "attachments": []any{map[string]any{"type": "text", "text": "attachment"}}})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"role":"user"`, `"content":[`, `"role":"assistant"`, `"content":"done"`, `"stopReason":"end_turn"`, `"cacheReadInputTokens":0`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing %s in %s", want, data)
		}
	}
}

func TestProjectSettingsTrustAndProvenance(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	dir := filepath.Join(cwd, ".yukino")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("display:\n  show_thinking: false\nauto_retry: false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, trusted := range []bool{false, true} {
		opts := yukino.AgentSessionOptions{Cwd: cwd, Config: &config.AppConfig{}, Provider: &config.ProviderConfig{Name: "fake", Protocol: "anthropic", Model: "m"}, Client: fakeClient{}, TrustProject: trusted}
		s, err := yukino.NewAgentSession(opts)
		if err != nil {
			t.Fatal(err)
		}
		state, err := callHandler(t, s, "get_settings", nil)
		if err != nil {
			t.Fatal(err)
		}
		prefs := state.(map[string]any)["values"].(config.RuntimePreferences)
		sources, _ := json.Marshal(state.(map[string]any)["sources"])
		if prefs.Display.ShowThinking == trusted || prefs.AutoRetry == trusted || strings.Contains(string(sources), `"scope":"project"`) != trusted {
			t.Fatal(trusted, prefs, string(sources))
		}
		if err := s.Dispose(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPersistSettingsUsesInvocationConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := filepath.Join(t.TempDir(), "custom.yaml")
	if err := os.WriteFile(path, []byte("display:\n  editor_padding: 3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	opts := yukino.AgentSessionOptions{Cwd: t.TempDir(), ConfigPath: path, Provider: &config.ProviderConfig{Name: "test", Protocol: "anthropic", Model: "m"}, Client: fakeClient{}}
	s, err := yukino.NewAgentSession(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Dispose()
	if _, err := callHandler(t, s, "set_settings", map[string]any{"persist": true, "values": map[string]any{"display": map[string]any{"show_thinking": false}}}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfig(path, config.LoadOptions{AllowEmptyProviders: true})
	if err != nil || cfg.Display.EditorPadding != 3 || cfg.Display.ShowThinking || !config.LoadPreferences().Display.ShowThinking {
		t.Fatal(cfg, err)
	}
}

func TestReloadPreferencesAndTrust(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cwd := t.TempDir()
	dir := filepath.Join(cwd, ".yukino")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "test.yaml")
	write := func(file, body string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, "auto_retry: true\n")
	projectPath := filepath.Join(dir, "config.yaml")
	write(projectPath, "auto_compaction: false\n")
	s, err := yukino.NewAgentSession(yukino.AgentSessionOptions{Cwd: cwd, ConfigPath: path, Provider: &config.ProviderConfig{Name: "test", Protocol: "anthropic", Model: "m"}, Client: fakeClient{}, TrustProject: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Dispose()
	call := func(name string, args map[string]any) any {
		t.Helper()
		result, err := callHandler(t, s, name, args)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	for _, values := range []map[string]any{{"display": map[string]any{"editor_padding": 0}}, {"display": map[string]any{"output_padding": 3}}} {
		call("set_settings", map[string]any{"values": values})
	}
	check := func(compact bool) {
		t.Helper()
		state := call("get_settings", nil).(map[string]any)
		p := state["values"].(config.RuntimePreferences)
		sources, _ := json.Marshal(state["sources"])
		if p.AutoRetry || p.AutoCompaction != compact || p.Display.EditorPadding != 0 || p.Display.OutputPadding != 3 || p.Display.ShowThinking || !strings.Contains(string(sources), `"scope":"override"`) {
			t.Fatal(p, string(sources))
		}
	}
	write(path, "auto_retry: false\ndisplay:\n  show_thinking: false\n")
	call("reload", nil)
	check(false)
	write(path, "invalid: [\n")
	if _, err := callHandler(t, s, "reload", nil); err == nil {
		t.Fatal("accepted malformed config")
	}
	check(false)
	write(path, "auto_retry: false\ndisplay:\n  show_thinking: false\n")
	if err := os.Mkdir(filepath.Join(dir, "workflows"), 0700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(dir, "workflows", "changed.js"), "// changed")
	call("reload", nil)
	check(true)
}

func TestSessionWorkingDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	t.Chdir(dir)
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, cwd := range []string{"", ".", file, filepath.Join(dir, "missing")} {
		s, err := yukino.NewAgentSession(yukino.AgentSessionOptions{Cwd: cwd, Client: fakeClient{}})
		if cwd == file || cwd == filepath.Join(dir, "missing") {
			if err == nil {
				s.Dispose()
				t.Fatalf("accepted invalid cwd %q", cwd)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if s.Cwd() != canonical {
			t.Fatal(s.Cwd(), canonical)
		}
		if err := s.Dispose(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionQueueByteBudget(t *testing.T) {
	s := newTestSession(t)
	defer s.Dispose()
	checked := false
	unsubscribe := s.Subscribe(func(event any) {
		if event.(map[string]any)["type"] != "run_started" {
			return
		}
		args := map[string]any{"text": strings.Repeat("🌏", 1<<20)}
		for _, kind := range []string{"follow_up", "steer"} {
			if _, err := callHandler(t, s, kind, args); err != nil {
				t.Fatal(err)
			}
			if _, err := callHandler(t, s, kind, args); err == nil {
				t.Fatal("accepted more than 8 MiB of queued UTF-8 input")
			}
			if _, err := callHandler(t, s, "clear_queue", nil); err != nil {
				t.Fatal(err)
			}
		}
		checked = true
	})
	defer unsubscribe()
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "first"}); err != nil || !checked {
		t.Fatal(err)
	}
}

func TestSessionObserverIsolation(t *testing.T) {
	s := newTestSession(t)
	defer s.Dispose()
	var runID string
	var called, settled bool
	var stop func()
	stop = s.Subscribe(func(raw any) {
		event := raw.(map[string]any)
		if event["type"] == "run_started" {
			event["source"] = "edited"
			event["payload"].(map[string]any)["input"].(map[string]any)["text"] = "edited"
			called = true
		}
		if event["type"] == "run_settled" {
			stop()
			stop()
			messages := event["payload"].(map[string]any)["messages"].([]conversation.Message)
			messages[0].Content = "changed by observer"
			messages[0].UserInput.ID = "changed by observer"
		}
		panic("observer failure")
	})
	defer s.Subscribe(func(raw any) {
		event := raw.(map[string]any)
		payload := event["payload"].(map[string]any)
		if event["type"] == "run_started" {
			runID, _ = event["runId"].(string)
			if !called || runID == "" || event["source"] != "session" || payload["input"].(map[string]any)["text"] != "first" {
				t.Fatal(event)
			}
		}
		if event["type"] == "run_settled" {
			if event["runId"] != runID || payload["runId"] != runID || event["source"] != "session" {
				t.Fatal(event)
			}
			messages := payload["messages"].([]conversation.Message)
			if messages[0].Content != "first" || messages[0].UserInput.ID == "changed by observer" {
				t.Fatal(messages)
			}
			settled = true
		}
	})()
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "first"}); err != nil || !settled {
		t.Fatal(err)
	}
	get := func() []conversation.Message {
		v, err := callHandler(t, s, "get_messages", nil)
		if err != nil {
			t.Fatal(err)
		}
		return v.([]conversation.Message)
	}
	get()[0].UserInput.ID = "edited"
	if msg := get()[0]; msg.Content != "first" || msg.UserInput.ID == "edited" || msg.UserInput.ID == "changed by observer" {
		t.Fatal(msg)
	}
}

func TestSessionMalformedProjectMCP(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, ".mcp.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := yukino.NewAgentSession(yukino.AgentSessionOptions{Cwd: cwd, Config: &config.AppConfig{}, Provider: &config.ProviderConfig{Name: "fake", Protocol: "anthropic", Model: "m"}, Client: fakeClient{}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Dispose()
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "startup check"}); err != nil {
		t.Fatal(err)
	}
}
