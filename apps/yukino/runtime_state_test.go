package yukino_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

type runtimeClient struct {
	calls int
	level string
}

func (c *runtimeClient) SetSystemPrompt(string)               {}
func (c *runtimeClient) SetThinkingLevel(level string) string { c.level = level; return level }
func (c *runtimeClient) GetThinkingLevel() string             { return c.level }
func (c *runtimeClient) GetSupportedThinkingLevels() []string { return config.ThinkingLevels }
func (c *runtimeClient) Stream(ctx context.Context, conv *conversation.Manager, schemas []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	c.calls++
	return fakeClient{}.Stream(ctx, conv, schemas)
}

func TestRuntimeStateNavigation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	p := config.ProviderConfig{Name: "local", Model: "A", Thinking: "low", Protocol: "anthropic", APIKey: "SECRET", BaseURL: "https://example.invalid/v1/"}
	client := &runtimeClient{level: "low"}
	opts := yukino.AgentSessionOptions{Cwd: cwd, Config: &config.AppConfig{Providers: []config.ProviderConfig{p}}, Provider: &p, Client: client}
	s, err := yukino.NewAgentSession(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Dispose()
	call := func(name string, args map[string]any) any {
		t.Helper()
		v, err := callHandler(t, s, name, args)
		if err != nil {
			t.Fatal(name, err)
		}
		return v
	}
	prompt := func(text string) string {
		t.Helper()
		call("prompt", map[string]any{"text": text})
		entries, err := session.LoadSessionEntries(cwd, s.SessionID())
		if err != nil {
			t.Fatal(err)
		}
		return entries[len(entries)-2].EntryID
	}
	a := prompt("hello")
	prompt("repeat")
	second := &runtimeClient{}
	if err := s.SetModel(p.WithModel("B"), second); err != nil {
		t.Fatal(err)
	}
	call("set_thinking", map[string]any{"level": "high"})
	b := prompt("second")
	messages, err := session.LoadSession(cwd, s.SessionID())
	if err != nil {
		t.Fatal(err)
	}
	var states []session.RuntimeState
	for _, msg := range messages {
		if msg.State != nil {
			states = append(states, *msg.State)
		}
	}
	raw, _ := json.Marshal(states)
	if len(states) != 3 || states[1].Provider.Model != "B" || states[1].Thinking != "low" || states[2].Thinking != "high" || len(states[0].Tools) == 0 || strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "example.invalid") {
		t.Fatalf("unexpected captures %d", len(states))
	}
	id := s.SessionID()
	call("navigate", map[string]any{"entryId": a})
	checkModel(t, s, "A", "low")
	call("navigate", map[string]any{"entryId": b})
	checkModel(t, s, "B", "high")
	call("navigate", map[string]any{"entryId": a})
	checkModel(t, s, "A", "low")
	if client.calls != 2 || second.calls != 1 {
		t.Fatal(client.calls, second.calls)
	}
	data := call("export_session", map[string]any{"scope": "tree", "format": "jsonl", "redact": false}).(string)
	call("new_session", nil)
	call("set_model", map[string]any{"model": "C"})
	checkModel(t, s, "C", "low")
	call("switch_session", map[string]any{"sessionId": id})
	checkModel(t, s, "A", "low")
	call("new_session", nil)
	call("set_model", map[string]any{"model": "C"})
	call("import_session", map[string]any{"data": data})
	checkModel(t, s, "A", "low")
	call("clone", nil)
	checkModel(t, s, "A", "low")
	call("switch_session", map[string]any{"sessionId": id})
	call("fork", map[string]any{"entryId": b})
	checkModel(t, s, "B", "high")
	opts.SessionID = id
	opts.Client = nil
	opts.Provider = nil
	resumed, err := yukino.NewAgentSession(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Dispose()
	if model, err := callHandler(t, resumed, "get_model", nil); err != nil || model.(map[string]any)["model"] != "A" {
		t.Fatal(model, err)
	}
	for _, mutation := range []string{"endpoint", "protocol"} {
		different := p
		if mutation == "endpoint" {
			different.BaseURL = "https://changed.invalid"
		} else {
			different.Protocol = "openai"
		}
		opts.Config = &config.AppConfig{Providers: []config.ProviderConfig{different}}
		if opened, err := yukino.NewAgentSession(opts); err == nil {
			opened.Dispose()
			t.Fatal("accepted changed", mutation)
		}
	}
}

func TestRuntimeStateExplicitOverrides(t *testing.T) {
	for _, field := range []string{"provider", "model", "thinking", "client"} {
		t.Run(field, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			p := config.ProviderConfig{Name: "local", Model: "A", Thinking: "max", Protocol: "anthropic", APIKey: "local-test", BaseURL: "https://EXAMPLE.invalid:443/v1/"}
			cwd := t.TempDir()
			original := openModelSession(t, yukino.AgentSessionOptions{Cwd: cwd, Provider: &p, Client: &runtimeClient{}})
			leaf := modelLeaf(t, original)
			if err := original.Dispose(); err != nil {
				t.Fatal(err)
			}
			current := p.WithModel("B")
			current.BaseURL = "https://example.invalid/v1"
			current.APIKey = "fresh"
			opts := yukino.AgentSessionOptions{Cwd: cwd, SessionID: original.SessionID(), Config: &config.AppConfig{Providers: []config.ProviderConfig{current}}}
			model, level := "B", "high"
			switch field {
			case "provider":
				opts.Provider = new(current.WithModel("C"))
				model = "C"
			case "model":
				opts.Model = "C"
				model = "C"
			case "thinking":
				opts.Thinking = "low"
				level = "low"
			case "client":
				opts.Client = &runtimeClient{}
			}
			s := openModelSession(t, opts)
			checkModel(t, s, model, level)
			if err := navigateModel(t, s, leaf); err != nil {
				t.Fatal(err)
			}
			checkModel(t, s, "A", "max")
		})
	}
}

func TestRuntimeUnavailableTargetPreservesLeaf(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	p := config.ProviderConfig{Name: "local", Protocol: "anthropic", Model: "current", Thinking: "low", BaseURL: "https://example.invalid/v1"}
	s, err := yukino.NewAgentSession(yukino.AgentSessionOptions{Cwd: cwd, Provider: &p, Client: &runtimeClient{level: "low"}, Config: &config.AppConfig{Providers: []config.ProviderConfig{p}}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Dispose()
	id := s.SessionID()
	path := session.SessionFilePath(cwd, id)
	state := session.RuntimeState{Provider: session.ProviderTarget{Name: "local", Protocol: "anthropic", Model: "unavailable", EndpointFingerprint: strings.Repeat("a", 64)}, Thinking: "high", Tools: []session.ToolDeclaration{}, Discovered: []string{}}
	if err = session.SaveMessage(cwd, id, session.Message{Role: "system", Type: session.TypeRuntimeState, State: &state, Timestamp: session.Now()}); err != nil {
		t.Fatal(err)
	}
	target, err := session.ActiveLeaf(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Prompt(t.Context(), yukino.PromptInput{Text: "current"}); err != nil {
		t.Fatal(err)
	}
	previous, err := session.ActiveLeaf(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = callHandler(t, s, "navigate", map[string]any{"entryId": target}); err == nil {
		t.Fatal("unavailable provider accepted")
	}
	if got, err := session.ActiveLeaf(path); err != nil || got != previous {
		t.Fatal(got, err)
	}
	if info, err := callHandler(t, s, "get_model", nil); err != nil || info.(map[string]any)["model"] != "current" {
		t.Fatal(info, err)
	}
	if level, err := callHandler(t, s, "get_thinking", nil); err != nil || level != "low" {
		t.Fatal(level, err)
	}
}

func TestRuntimeStateWaitsForCompleteToolBatch(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd, id := t.TempDir(), session.NewID()
	write := func(message session.Message) {
		t.Helper()
		if err := session.SaveMessage(cwd, id, message); err != nil {
			t.Fatal(err)
		}
	}
	write(session.Message{Role: "assistant", ToolUses: []session.ToolUseRecord{{ToolUseID: "one", ToolName: "ReadFile"}, {ToolUseID: "two", ToolName: "ReadFile"}}})
	write(session.Message{Role: "user", ToolResults: []session.ToolResultRecord{{ToolUseID: "two", Content: "ok"}}})
	opts := yukino.AgentSessionOptions{Cwd: cwd, SessionID: id, Client: &runtimeClient{}}
	s := openModelSession(t, opts)
	if _, err := callHandler(t, s, "set_thinking", map[string]any{"level": "low"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Dispose(); err != nil {
		t.Fatal(err)
	}
	write(session.Message{Role: "user", ToolResults: []session.ToolResultRecord{{ToolUseID: "one", Content: "ok"}}})
	openModelSession(t, opts)
	entries, err := session.LoadSessionEntries(cwd, id)
	if err != nil || len(entries) != 4 || entries[3].Message.State == nil {
		t.Fatal("expected one capture after both results", len(entries), err)
	}
}

type skillSchemaClient struct {
	fakeClient
	visible bool
}

func (c *skillSchemaClient) Stream(ctx context.Context, conv *conversation.Manager, schemas []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	c.visible = false
	for _, schema := range schemas {
		if schema["name"] == "LoadSkill" {
			c.visible = true
		}
	}
	return c.fakeClient.Stream(ctx, conv, schemas)
}

func TestRestoredSkillsRespectSavedToolsAfterReload(t *testing.T) {
	for _, allowed := range []bool{true, false} {
		t.Run(map[bool]string{true: "allowed", false: "excluded"}[allowed], func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			client := &skillSchemaClient{}
			opts := yukino.AgentSessionOptions{Cwd: t.TempDir(), Provider: &config.ProviderConfig{Name: "local", Model: "A", Protocol: "anthropic"}, Client: client}
			if !allowed {
				opts.ExcludeTools = map[string]bool{"LoadSkill": true}
			}
			original := openModelSession(t, opts)
			opts.SessionID = original.SessionID()
			if err := original.Dispose(); err != nil {
				t.Fatal(err)
			}
			opts.ExcludeTools = nil
			resumed := openModelSession(t, opts)
			for _, step := range []string{"resume", "reload"} {
				if step == "reload" {
					if _, err := callHandler(t, resumed, "reload", nil); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := callHandler(t, resumed, "prompt", map[string]any{"text": "hello"}); err != nil {
					t.Fatal(err)
				}
				if client.visible != allowed {
					t.Fatalf("%s: LoadSkill visible=%t", step, client.visible)
				}
			}
		})
	}
}
