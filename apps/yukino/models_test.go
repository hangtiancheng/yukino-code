package yukino_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

func openModelSession(t *testing.T, options yukino.AgentSessionOptions) *yukino.AgentSession {
	t.Helper()
	s, err := yukino.NewAgentSession(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Dispose(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func modelLeaf(t *testing.T, s *yukino.AgentSession) string {
	t.Helper()
	leaf, err := session.ActiveLeaf(session.SessionFilePath(s.Cwd(), s.SessionID()))
	if err != nil || leaf == "" {
		t.Fatal(leaf, err)
	}
	return leaf
}

func checkModel(t *testing.T, s *yukino.AgentSession, model, level string) {
	t.Helper()
	info, err := callHandler(t, s, "get_model", nil)
	if err != nil || info.(map[string]any)["model"] != model {
		t.Fatal(info, err)
	}
	thinking, err := callHandler(t, s, "get_thinking", nil)
	if err != nil || thinking != level {
		t.Fatal(thinking, err)
	}
}

func navigateModel(t *testing.T, s *yukino.AgentSession, leaf string) error {
	t.Helper()
	_, err := callHandler(t, s, "navigate", map[string]any{"entryId": leaf})
	return err
}

type protocolClient struct {
	runtimeClient
	protocol string
	onCheck  func()
}

func (c *protocolClient) Protocol() string {
	if c.onCheck != nil {
		c.onCheck()
	}
	return c.protocol
}

func TestBorrowedModelBindings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a, b := &protocolClient{protocol: "anthropic"}, &protocolClient{protocol: "anthropic"}
	p := config.ProviderConfig{Name: "first", Protocol: "anthropic", Model: "A"}
	s := openModelSession(t, yukino.AgentSessionOptions{Cwd: t.TempDir(), Provider: &p, Client: a})
	first := modelLeaf(t, s)
	p.Name = "second"
	p.Model = "B"
	p.Thinking = "low"
	if err := s.SetModel(p, b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "B input"}); err != nil {
		t.Fatal(err)
	}
	second := modelLeaf(t, s)
	if err := navigateModel(t, s, first); err != nil {
		t.Fatal(err)
	}
	checkModel(t, s, "A", "high")
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "A again"}); err != nil {
		t.Fatal(err)
	}
	if err := navigateModel(t, s, second); err != nil {
		t.Fatal(err)
	}
	checkModel(t, s, "B", "low")
	if a.calls != 1 || b.calls != 1 {
		t.Fatal(a.calls, b.calls)
	}
	p.Protocol = "openai"
	if err := s.SetModel(p, b); err == nil || !strings.Contains(err.Error(), "protocol") {
		t.Fatal(err)
	}
	p.Protocol = "anthropic"
	if err := s.SetModel(p.WithModel("unbound"), nil); err == nil || !strings.Contains(err.Error(), "replacement") {
		t.Fatal(err)
	}
	if modelLeaf(t, s) != second {
		t.Fatal("rejected changes moved the leaf")
	}
	if err := s.SetModel(p, nil); err != nil {
		t.Fatal(err)
	}
	if modelLeaf(t, s) != second {
		t.Fatal("duplicate capture")
	}
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "B again"}); err != nil || b.calls != 2 {
		t.Fatal(err, b.calls)
	}
}

func TestBorrowedModelBindingEviction(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	first := &runtimeClient{}
	p := config.ProviderConfig{Name: "test", Protocol: "anthropic", Model: "0"}
	s := openModelSession(t, yukino.AgentSessionOptions{Cwd: t.TempDir(), Provider: &p, Client: first, Tools: map[string]bool{}})
	old := modelLeaf(t, s)
	for i := 1; i <= 16; i++ {
		if err := s.SetModel(p.WithModel(strconv.Itoa(i)), &runtimeClient{}); err != nil {
			t.Fatal(err)
		}
	}
	current := modelLeaf(t, s)
	if err := navigateModel(t, s, old); err == nil || !strings.Contains(err.Error(), "replacement") {
		t.Fatal(err)
	}
	if modelLeaf(t, s) != current || first.calls != 0 {
		t.Fatal("evicted client reused or navigation committed")
	}
	checkModel(t, s, "16", "high")
}

func TestRestoreModelFailurePreservesLeaf(t *testing.T) {
	for _, reason := range []string{"protocol", "cancel", "revision"} {
		t.Run(reason, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			a, b := &protocolClient{protocol: "anthropic"}, &runtimeClient{}
			p := config.ProviderConfig{Name: "source", Protocol: "anthropic", Model: "A"}
			s := openModelSession(t, yukino.AgentSessionOptions{Cwd: t.TempDir(), Client: a, Provider: &p})
			target := modelLeaf(t, s)
			p.Model, p.Thinking = "B", "low"
			if err := s.SetModel(p, b); err != nil {
				t.Fatal(err)
			}
			leaf := modelLeaf(t, s)
			sid := s.SessionID()
			switch reason {
			case "protocol":
				a.protocol = "openai"
			case "cancel":
				a.onCheck = func() { _ = s.Abort() }
			case "revision":
				a.onCheck = func() {
					if err := session.UpdateMetadata(s.Cwd(), sid, session.MetadataUpdate{Name: new("concurrent")}); err != nil {
						t.Fatal(err)
					}
				}
			}
			err := navigateModel(t, s, target)
			if err == nil || modelLeaf(t, s) != leaf {
				t.Fatal("failed restore moved session", err)
			}
			if reason == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if reason == "revision" {
				var conflict *session.ConflictError
				meta, readErr := session.ReadMetadata(s.Cwd(), sid)
				if !errors.As(err, &conflict) || readErr != nil || meta.Name != "concurrent" {
					t.Fatal(err, readErr, meta)
				}
			}
			checkModel(t, s, "B", "low")
			if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "still usable"}); err != nil || b.calls != 1 || a.calls != 0 {
				t.Fatal(err, b.calls, a.calls)
			}
		})
	}
}

func TestRestoreConfiguredCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Model != "A" || r.Header.Get("Authorization") != "Bearer fresh" {
			t.Error("stale credentials or model", err, request.Model)
		}
		if len(request.Messages) == 0 || request.Messages[0].Role != "system" || !strings.Contains(request.Messages[0].Content, "Model: A\n") {
			t.Error("missing model-specific system prompt")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"id\":\"one\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "config.yaml")
	write := func(endpoint, key string) {
		t.Helper()
		cfg := fmt.Sprintf("providers:\n  - name: local\n    protocol: openai-compat\n    model: A\n    base_url: %s\n    api_key: %s\n", endpoint, key)
		if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(server.URL+"/v1/", "original")
	s := openModelSession(t, yukino.AgentSessionOptions{Cwd: t.TempDir(), ConfigPath: path})
	leaf := modelLeaf(t, s)
	other := config.ProviderConfig{Name: "other", Protocol: "anthropic", Model: "B"}
	if err := s.SetModel(other, &runtimeClient{}); err != nil {
		t.Fatal(err)
	}
	now := modelLeaf(t, s)
	write(server.URL+"/different", "rotated")
	if err := navigateModel(t, s, leaf); err == nil || modelLeaf(t, s) != now {
		t.Fatal("stale endpoint accepted", err)
	}
	write(server.URL+"/v1", "fresh")
	if err := navigateModel(t, s, leaf); err != nil {
		t.Fatal(err)
	}
	if reply, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "hello"}); err != nil || reply.Text != "ok" {
		t.Fatal(reply, err)
	}
}

func TestCustomClientWithoutConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	client := &protocolClient{protocol: "openai"}
	s := openModelSession(t, yukino.AgentSessionOptions{Cwd: t.TempDir(), Client: client})
	info, err := callHandler(t, s, "get_model", nil)
	if err != nil || info.(map[string]any)["protocol"] != "openai" || info.(map[string]any)["model"] != "custom" {
		t.Fatal(info, err)
	}
	if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "input"}); err != nil || client.calls != 1 {
		t.Fatal(err)
	}
	if _, err := os.Stat(config.GlobalConfigPath()); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
