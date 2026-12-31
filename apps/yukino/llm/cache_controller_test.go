package llm

import (
	"context"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

type controllerGuards struct {
	goal     string
	branchOK bool
	schemas  []map[string]any
}

func newTestController(mode string, guards *controllerGuards) (*RuntimeCacheController, *fakeClient, *conversation.Manager) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	client := &fakeClient{warming: true, thinking: "high"}
	execution := ExecutionContext{SessionID: "s1", RunID: "run-1", AgentID: "main", Purpose: PurposeMain, Scope: ExecutionScope{SessionID: "s1"}}
	controller := NewRuntimeCacheController(RuntimeCacheControllerOptions{
		Provider: warmingTestProvider(mode), Client: client, Conversation: conv, Context: execution,
		SystemPrompt: "sys", Cwd: "p",
		Schemas:    func() []map[string]any { return guards.schemas },
		GoalStatus: func() string { return guards.goal },
		Branch:     func(string) bool { return guards.branchOK },
	})
	controller.BeginRun(execution, conv)
	return controller, client, conv
}

func completeControllerRequest(t *testing.T, controller *RuntimeCacheController, client *fakeClient, conv *conversation.Manager) {
	t.Helper()
	client.mu.Lock()
	client.responses = append(client.responses, fakeResponse{events: []StreamEvent{
		StreamEnd{StopReason: "end_turn", Usage: UsageInfo{InputTokens: 100, OutputTokens: 20, CacheReadTokens: 30, CacheCreationTokens: 40}},
	}})
	client.mu.Unlock()
	ctx := WithCacheScope(WithExecutionContext(context.Background(), ExecutionContext{
		SessionID: "s1", RunID: "run-1", AgentID: "main", Purpose: PurposeMain, Scope: ExecutionScope{SessionID: "s1"},
	}), "p", "b")
	events, errs := controller.Client.Stream(ctx, conv, []map[string]any{{"name": "Bash"}})
	drainStream(events, errs)
}

func TestControllerGuard(t *testing.T) {
	guards := &controllerGuards{branchOK: true, schemas: []map[string]any{{"name": "Bash"}}}
	controller, client, conv := newTestController("streaming", guards)
	completeControllerRequest(t, controller, client, conv)
	if reason := controller.guard(); reason != "" {
		t.Fatalf("expected clean guard, got %q", reason)
	}
	guards.goal = "paused"
	if reason := controller.guard(); reason != "paused" {
		t.Fatalf("expected paused, got %q", reason)
	}
	guards.goal = ""
	guards.branchOK = false
	if reason := controller.guard(); reason != "branch_change" {
		t.Fatalf("expected branch_change, got %q", reason)
	}
	guards.branchOK = true
	guards.schemas = []map[string]any{{"name": "Other"}}
	if reason := controller.guard(); reason != "schema_change" {
		t.Fatalf("expected schema_change, got %q", reason)
	}
	guards.schemas = []map[string]any{{"name": "Bash"}}
	client.SetThinkingLevel("off")
	if reason := controller.guard(); reason != "thinking_change" {
		t.Fatalf("expected thinking_change, got %q", reason)
	}
	client.SetThinkingLevel("high")
	controller.Requests.Clear()
	if reason := controller.guard(); reason != "no_main_request" {
		t.Fatalf("expected no_main_request, got %q", reason)
	}
	controller.Dispose()
	if reason := controller.guard(); reason != "disposed" {
		t.Fatalf("expected disposed, got %q", reason)
	}
}

func TestControllerEndRunSchedulesIdle(t *testing.T) {
	guards := &controllerGuards{branchOK: true, schemas: []map[string]any{{"name": "Bash"}}}
	controller, client, conv := newTestController("idle", guards)
	completeControllerRequest(t, controller, client, conv)
	controller.EndRun(true)
	if status := controller.Warming.GetStatus(); status.State != "scheduled" {
		t.Fatalf("expected idle warming scheduled, got %+v", status)
	}
}

func TestControllerEndRunUnsuccessful(t *testing.T) {
	guards := &controllerGuards{branchOK: true, schemas: []map[string]any{{"name": "Bash"}}}
	controller, client, conv := newTestController("idle", guards)
	completeControllerRequest(t, controller, client, conv)
	controller.EndRun(false)
	if controller.Requests.GetLatest() != nil {
		t.Fatal("unsuccessful run must clear the latest request")
	}
	if status := controller.Warming.GetStatus(); status.SkipReason != "run_not_successful" {
		t.Fatalf("expected run_not_successful, got %+v", status)
	}
}

func TestControllerHandleAgentEvent(t *testing.T) {
	guards := &controllerGuards{branchOK: true, schemas: []map[string]any{{"name": "Bash"}}}
	controller, _, _ := newTestController("idle", guards)
	cases := []struct {
		eventType  string
		stopReason string
		reason     string
	}{
		{"compact", "", "compaction"},
		{"error", "", "request_failed"},
		{"loop_complete", "interrupted", "interrupted"},
		{"loop_complete", "budget_limited", "budget_limited"},
	}
	for _, tc := range cases {
		controller.HandleAgentEvent(tc.eventType, tc.stopReason)
		if status := controller.Warming.GetStatus(); status.SkipReason != tc.reason {
			t.Fatalf("%s/%s: expected %s, got %+v", tc.eventType, tc.stopReason, tc.reason, status)
		}
	}
}

func TestControllerStatusSanitizesReasons(t *testing.T) {
	guards := &controllerGuards{branchOK: true, schemas: []map[string]any{{"name": "Bash"}}}
	controller, client, conv := newTestController("idle", guards)
	controller.SetGuard(func() string { return "internal_secret" })
	completeControllerRequest(t, controller, client, conv)
	controller.EndRun(true)
	status := controller.GetStatus()
	if status.Warming.SkipReason != "guard_blocked" {
		t.Fatalf("expected sanitized guard_blocked, got %+v", status)
	}
	if status.Policy.Mode != "short" || status.WarmingMode != "idle" {
		t.Fatalf("bad cache status: %+v", status)
	}
}

func TestControllerRuntimeStatusAndFormat(t *testing.T) {
	guards := &controllerGuards{branchOK: true, schemas: []map[string]any{{"name": "Bash"}}}
	controller, client, conv := newTestController("idle", guards)
	completeControllerRequest(t, controller, client, conv)
	status := controller.GetRuntimeStatus()
	if status.SessionID != "s1" || status.Request == nil {
		t.Fatalf("bad runtime status: %+v", status)
	}
	if status.Request.InputTotalTokens == nil || *status.Request.InputTotalTokens != 170 {
		t.Fatalf("inputTotalTokens = %v, want 170", status.Request.InputTotalTokens)
	}
	if status.Request.CachePrefixTokens == nil || *status.Request.CachePrefixTokens != 70 {
		t.Fatalf("cachePrefixTokens = %v, want 70", status.Request.CachePrefixTokens)
	}
	if status.Request.ContextTokens == nil || *status.Request.ContextTokens != 190 {
		t.Fatalf("contextTokens = %v, want 190", status.Request.ContextTokens)
	}
	text := FormatRuntimeStatus(status)
	for _, want := range []string{"170 in / 20 out · complete", "Cache prefix: 70 tokens", "Cache: short · TTL 300s", "Warming: idle /"} {
		if !strings.Contains(text, want) {
			t.Fatalf("format missing %q:\n%s", want, text)
		}
	}
}

func TestControlRuntimeWarming(t *testing.T) {
	guards := &controllerGuards{branchOK: true, schemas: []map[string]any{{"name": "Bash"}}}
	controller, _, _ := newTestController("idle", guards)
	line, err := ControlRuntimeWarming(controller, "stop")
	if err != nil || !strings.Contains(line, "paused") {
		t.Fatalf("stop: %q %v", line, err)
	}
	line, err = ControlRuntimeWarming(controller, "resume")
	if err != nil || !strings.Contains(line, "idle") {
		t.Fatalf("resume: %q %v", line, err)
	}
	if _, err := ControlRuntimeWarming(controller, "bogus"); err == nil {
		t.Fatal("expected usage error")
	}
}
