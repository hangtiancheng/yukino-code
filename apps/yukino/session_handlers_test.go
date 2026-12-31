package yukino_test

import (
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

func callHandler(t *testing.T, s *yukino.AgentSession, command string, args map[string]any) (any, error) {
	t.Helper()
	handler := s.Handlers()[command]
	if handler == nil {
		t.Fatalf("handler %q not registered", command)
	}
	return handler(args)
}

func TestSessionModelAndThinkingHandlers(t *testing.T) {
	s := newTestSession(t)
	model, err := callHandler(t, s, "get_model", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	m := model.(map[string]any)
	if m["model"] != "m" || m["protocol"] != "anthropic" {
		t.Fatalf("get_model = %#v", m)
	}
	if _, err := callHandler(t, s, "set_model", map[string]any{"model": "next"}); err == nil || !strings.Contains(err.Error(), "replacement") {
		t.Fatal("unbound model accepted", err)
	}
	if err := s.SetModel(config.ProviderConfig{Name: "fake", Protocol: "anthropic", Model: "next", Thinking: "off"}, fakeClient{}); err != nil {
		t.Fatal(err)
	}
	model, _ = callHandler(t, s, "get_model", map[string]any{})
	if model.(map[string]any)["model"] != "next" {
		t.Fatalf("set_model did not apply: %#v", model)
	}
	if _, err := callHandler(t, s, "set_model", map[string]any{}); err == nil {
		t.Fatal("set_model without model should fail")
	}
	thinking, err := callHandler(t, s, "get_thinking", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if thinking != "off" {
		t.Fatalf("get_thinking = %#v", thinking)
	}
	if _, err := callHandler(t, s, "set_thinking", map[string]any{"level": "high"}); err != nil {
		t.Fatal(err)
	}
	if _, err := callHandler(t, s, "set_thinking", map[string]any{"level": "bogus"}); err == nil {
		t.Fatal("invalid thinking level accepted")
	}
}

func TestSessionStateAndIntrospectionHandlers(t *testing.T) {
	s := newTestSession(t)
	state, err := callHandler(t, s, "get_state", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	st := state.(map[string]any)
	if st["sessionId"] != s.SessionID() || st["busy"] != false || st["initialized"] != true {
		t.Fatalf("get_state = %#v", st)
	}
	msgs, err := callHandler(t, s, "get_messages", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if msgs == nil {
		t.Fatal("get_messages returned nil")
	}
	tasks, err := callHandler(t, s, "get_tasks", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tasks.(map[string]any)["list"]; !ok {
		t.Fatalf("get_tasks = %#v", tasks)
	}
	workflows, err := callHandler(t, s, "get_workflows", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := workflows.(map[string]any)["list"]; !ok {
		t.Fatalf("get_workflows = %#v", workflows)
	}
	mcpState, err := callHandler(t, s, "get_mcp", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := mcpState.(map[string]any)["servers"]; !ok {
		t.Fatalf("get_mcp = %#v", mcpState)
	}
}

func TestSessionTransitionHandlers(t *testing.T) {
	s := newTestSession(t)
	original := s.SessionID()
	var changed []string
	defer s.Subscribe(func(raw any) {
		event := raw.(map[string]any)
		if event["type"] == "task_changed" {
			id := s.SessionID()
			if event["source"] != "task" || event["sessionId"] != id {
				t.Fatal(event)
			}
			changed = append(changed, id)
		}
	})()
	result, err := callHandler(t, s, "new_session", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	newID := result.(map[string]any)["sessionId"].(string)
	if len(changed) != 1 || changed[0] != newID {
		t.Fatal(changed)
	}
	if newID == original || s.SessionID() != newID {
		t.Fatalf("new_session did not rotate: %q -> %q", original, s.SessionID())
	}
	if _, err := callHandler(t, s, "name_session", map[string]any{"name": "x"}); err == nil {
		t.Fatal("name_session on non-persistent session should fail")
	}
	if _, err := callHandler(t, s, "resume_session", map[string]any{}); err == nil {
		t.Fatal("resume_session without sessionId should fail")
	}
	if _, err := callHandler(t, s, "stop_workflow", map[string]any{"runId": "x"}); err == nil {
		t.Fatal("stop_workflow without service should fail")
	}
}

func TestSessionSteerWithoutRun(t *testing.T) {
	s := newTestSession(t)
	if _, err := callHandler(t, s, "steer", map[string]any{"text": "x"}); err == nil {
		t.Fatal("steer without active run should fail")
	}
	if _, err := callHandler(t, s, "follow_up", map[string]any{"text": "x"}); err == nil {
		t.Fatal("follow_up without active run should fail")
	}
}

func TestSessionPreferencesDefaults(t *testing.T) {
	p := config.DefaultRuntimePreferences()
	if p.SteeringMode != "all" || p.FollowUpMode != "one-at-a-time" {
		t.Fatalf("preferences defaults = %#v", p)
	}
	if !strings.Contains(p.Theme, "auto") {
		t.Fatalf("theme = %q", p.Theme)
	}
}
