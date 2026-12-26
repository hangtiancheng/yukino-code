package sdk_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
	"github.com/hangtiancheng/yukino-code/apps/yukino/sdk"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}
func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type fakeClient struct{}

func (fakeClient) SetSystemPrompt(string) {}
func (fakeClient) Stream(ctx context.Context, conv *conversation.Manager, schemas []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	events := make(chan llm.StreamEvent, 2)
	failures := make(chan error)
	events <- llm.TextDelta{Text: "done"}
	events <- llm.StreamEnd{StopReason: "end_turn"}
	close(events)
	close(failures)
	return events, failures
}

func newTestSession(t *testing.T) *sdk.Session {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	sess, err := sdk.NewSession(sdk.Options{
		Cwd:      t.TempDir(),
		Config:   &config.AppConfig{},
		Provider: &config.ProviderConfig{Name: "fake", Protocol: "anthropic", Model: "m"},
		Client:   fakeClient{},
		Persist:  false,
		Signal:   context.Background(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func TestRPCPromptEndToEnd(t *testing.T) {
	sess := newTestSession(t)
	out := &lockedBuffer{}
	server := rpc.NewServer(sess, out)
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- server.Run(pr) }()
	_, _ = pw.Write([]byte(`{"version":1,"type":"request","commandId":"g","command":"get_state"}` + "\n"))
	_, _ = pw.Write([]byte(`{"version":1,"type":"request","commandId":"p1","command":"prompt","args":{"text":"hi"}}` + "\n"))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s := out.String()
		if strings.Contains(s, `"commandId":"p1"`) && strings.Contains(s, "command_completed") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	_ = pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var gotState bool
	var completedText string
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		if m["type"] == "response" && m["commandId"] == "g" && m["success"] == true {
			gotState = true
		}
		if m["type"] == "event" && m["commandId"] == "p1" {
			ev := m["event"].(map[string]any)
			if ev["type"] == "command_completed" {
				completedText = ev["result"].(map[string]any)["text"].(string)
			}
		}
	}
	if !gotState {
		t.Fatal("get_state response missing")
	}
	if completedText != "done" {
		t.Fatalf("prompt completion text = %q, want done\noutput:\n%s", completedText, out.String())
	}
}

func TestRPCNavigationAndSteerWithoutRun(t *testing.T) {
	sess := newTestSession(t)
	var out bytes.Buffer
	server := rpc.NewServer(sess, &out)
	input := `{"version":1,"type":"request","commandId":"u","command":"navigate","args":{"entryId":null}}
{"version":1,"type":"request","commandId":"s","command":"steer","args":{"text":"x"}}
`
	if err := server.Run(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	var navigationFailed, steerFailed bool
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil || m["type"] != "response" {
			continue
		}
		if m["commandId"] == "u" && m["success"] == false && m["error"].(map[string]any)["code"] == "execution_failed" {
			navigationFailed = true
		}
		if m["commandId"] == "s" && m["success"] == false {
			steerFailed = true
		}
	}
	if !navigationFailed {
		t.Fatal("nonpersistent navigation should fail")
	}
	if !steerFailed {
		t.Fatal("steer without an active run should fail")
	}
}

type permissionClient struct {
	fakeClient
	requested bool
}

func (c *permissionClient) Stream(ctx context.Context, conv *conversation.Manager, schemas []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	if c.requested {
		return c.fakeClient.Stream(ctx, conv, schemas)
	}
	c.requested = true
	events := make(chan llm.StreamEvent, 2)
	events <- llm.ToolCallComplete{ToolName: "WriteFile", ToolID: "write", Arguments: map[string]any{"file_path": "a.txt", "content": "x"}}
	events <- llm.StreamEnd{StopReason: "tool_use"}
	close(events)
	failures := make(chan error)
	close(failures)
	return events, failures
}

func TestPermissionInteractionFollowsToolUse(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var order []string
	s := openModelSession(t, sdk.Options{
		Cwd: t.TempDir(), Provider: &config.ProviderConfig{Name: "fake", Protocol: "anthropic", Model: "m"},
		Client: &permissionClient{}, PermissionMode: "default",
		Interact: func(ctx context.Context, kind string, payload any, validate func(any) (any, error)) (any, error) {
			order = append(order, kind)
			return validate("deny")
		},
	})
	defer s.Subscribe(func(raw any) {
		switch kind := raw.(map[string]any)["type"].(string); kind {
		case "tool_use", "tool_result":
			order = append(order, kind)
		}
	})()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := s.Prompt(ctx, "write"); err != nil || strings.Join(order, ",") != "tool_use,permission,tool_result" {
		t.Fatal(order, err)
	}
}

type contextClient struct {
	fakeClient
	calls [][]conversation.Message
}

func (c *contextClient) Stream(ctx context.Context, conv *conversation.Manager, schemas []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	c.calls = append(c.calls, conv.GetMessages())
	return c.fakeClient.Stream(ctx, conv, schemas)
}

func TestSessionSnapshotsExcludeInjectedContext(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".yukino")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("fixture guidance"), 0600); err != nil {
		t.Fatal(err)
	}
	client := &contextClient{}
	s := openModelSession(t, sdk.Options{
		Cwd: t.TempDir(), Config: &config.AppConfig{}, NoProjectResources: true, Tools: map[string]bool{},
		Provider: &config.ProviderConfig{Name: "fake", Protocol: "anthropic", Model: "m"},
		Client:   client,
	})
	literal := conversation.WrapSystemReminder("literal user input")
	for i, question := range []string{literal, "two", "three"} {
		result, err := callHandler(t, s, "prompt", map[string]any{"text": question})
		if err != nil {
			t.Fatal(err)
		}
		request := client.calls[i]
		if len(request) < 2*i+2 || !strings.Contains(request[0].Content, "fixture guidance") || request[1].Content != literal {
			t.Fatal(request)
		}
		snapshot, err := callHandler(t, s, "get_messages", nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range []any{snapshot, result.(map[string]any)["messages"]} {
			messages := raw.([]conversation.Message)
			if len(messages) != len(request) || messages[0].Content != literal || messages[0].UserInput == nil || messages[len(messages)-1].Content != "done" {
				t.Fatal(messages)
			}
			inputs := 0
			for j, msg := range messages[:len(messages)-1] {
				if msg.Content != request[j+1].Content {
					t.Fatal("session history diverged from the model request", j)
				}
				if msg.UserInput != nil {
					inputs++
				}
			}
			if inputs != i+1 {
				t.Fatal(messages)
			}
		}
	}
}
