package agent

import (
	"context"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type writeMockTool struct {
	executions int
	request    tools.PermissionHandler
}

func (t *writeMockTool) Name() string                 { return "WriteFile" }
func (t *writeMockTool) Description() string          { return "mock write" }
func (t *writeMockTool) Category() tools.ToolCategory { return tools.CategoryWrite }
func (t *writeMockTool) Schema() map[string]any {
	return map[string]any{
		"name": "WriteFile", "description": "mock",
		"input_schema": map[string]any{"type": "object", "properties": map[string]any{}},
	}
}
func (t *writeMockTool) Execute(ctx context.Context, args map[string]any) tools.ToolResult {
	t.executions++
	runtime, _ := tools.RuntimeContext(ctx)
	t.request = runtime.RequestPermission
	return tools.ToolResult{Output: "written"}
}

func newAskAgent(t *testing.T, client llm.Client, tool *writeMockTool) (*Agent, string) {
	t.Helper()
	dir := t.TempDir()
	reg := tools.NewRegistry()
	reg.Register(tool)
	ag := New(client, reg, "anthropic")
	ag.Checker = permissions.NewChecker(permissions.NewPathSandbox(dir, true), permissions.NewRuleEngine(dir), permissions.ModeDefault)
	return ag, filepath.Join(dir, "a.txt")
}

func TestBashPermissionIncludesPrefix(t *testing.T) {
	client := &mockClient{}
	ag, _ := newAskAgent(t, client, &writeMockTool{})
	ag.Registry.Register(&tools.BashTool{ShellCommandPrefix: "export TEST_PREFIX=ok"})
	client.responses = [][]llm.StreamEvent{
		{llm.ToolCallStart{ToolName: "Bash", ToolID: "b1"}, llm.ToolCallComplete{ToolName: "Bash", ToolID: "b1", Arguments: map[string]any{"command": "pwd"}}, llm.StreamEnd{StopReason: "tool_use"}},
		{llm.StreamEnd{StopReason: "end_turn"}},
	}
	conv := conversation.NewManager()
	conv.AddUserMessage("run pwd")
	var command any
	for ev := range ag.Run(t.Context(), conv) {
		if e, ok := ev.(PermissionRequestEvent); ok {
			command = e.Args["command"]
			e.ResponseCh <- PermissionReply{Response: PermDeny}
		}
	}
	if command != "export TEST_PREFIX=ok\npwd" {
		t.Fatalf("requested permission for %q", command)
	}
}

func writeCallResponses(path string, rounds int) [][]llm.StreamEvent {
	responses := make([][]llm.StreamEvent, 0, rounds+1)
	for i := 0; i < rounds; i++ {
		responses = append(responses, []llm.StreamEvent{
			llm.ToolCallStart{ToolName: "WriteFile", ToolID: "w" + string(rune('1'+i))},
			llm.ToolCallComplete{ToolID: "w" + string(rune('1'+i)), ToolName: "WriteFile", Arguments: map[string]any{"file_path": path, "content": "x"}},
			llm.StreamEnd{StopReason: "tool_use"},
		})
	}
	return append(responses, []llm.StreamEvent{
		llm.TextDelta{Text: "ok"},
		llm.StreamEnd{StopReason: "end_turn"},
	})
}

// TestPermissionDenyKeepsPlainRejection pins the reference deny path: the
// tool does not run and the paired tool_result is the plain rejection.
func TestPermissionDenyKeepsPlainRejection(t *testing.T) {
	tool := &writeMockTool{}
	client := &mockClient{}
	ag, path := newAskAgent(t, client, tool)
	client.responses = writeCallResponses(path, 1)

	conv := conversation.NewManager()
	conv.AddUserMessage("write it")
	asked := false
	var results []ToolResultEvent
	for ev := range ag.Run(context.Background(), conv) {
		switch e := ev.(type) {
		case PermissionRequestEvent:
			asked = true
			e.ResponseCh <- PermissionReply{Response: PermDeny}
		case ToolResultEvent:
			results = append(results, e)
		}
	}
	if !asked {
		t.Fatal("expected a permission request for a write tool in default mode")
	}
	if tool.executions != 0 {
		t.Error("tool must not run after the user denies it")
	}
	if len(results) != 1 || !results[0].IsError || results[0].Output != conversation.RejectedToolResult {
		t.Fatalf("results = %+v", results)
	}
}

// TestPermissionAbortWhileWaitingRejects pins requestToolPermission's race:
// an abort while the request is pending resolves as "deny" (plain rejection),
// the tool does not run, and the loop still completes as interrupted.
func TestPermissionAbortWhileWaitingRejects(t *testing.T) {
	tool := &writeMockTool{}
	client := &mockClient{}
	ag, path := newAskAgent(t, client, tool)
	client.responses = writeCallResponses(path, 1)

	conv := conversation.NewManager()
	conv.AddUserMessage("write it")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var results []ToolResultEvent
	var complete LoopComplete
	sawComplete := false
	for ev := range ag.Run(ctx, conv) {
		switch e := ev.(type) {
		case PermissionRequestEvent:
			cancel()
		case ToolResultEvent:
			results = append(results, e)
		case LoopComplete:
			complete = e
			sawComplete = true
		}
	}
	if tool.executions != 0 {
		t.Error("tool must not run after the request is aborted")
	}
	if len(results) != 1 || !results[0].IsError || results[0].Output != conversation.RejectedToolResult {
		t.Fatalf("results = %+v, want the plain rejection", results)
	}
	if !sawComplete || complete.StopReason != "interrupted" {
		t.Fatalf("complete = %+v (saw=%v), want interrupted", complete, sawComplete)
	}
}

// TestPermissionAllowAlwaysPersistsDisplayedScopes pins the reference
// allow-always path: the patterns captured before the wait are persisted, so
// an identical second call is auto-approved without another dialog.
func TestPermissionAllowAlwaysPersistsDisplayedScopes(t *testing.T) {
	tool := &writeMockTool{}
	client := &mockClient{}
	ag, path := newAskAgent(t, client, tool)
	client.responses = writeCallResponses(path, 2)

	conv := conversation.NewManager()
	conv.AddUserMessage("write it twice")
	asks := 0
	for ev := range ag.Run(context.Background(), conv) {
		if e, ok := ev.(PermissionRequestEvent); ok {
			asks++
			if len(e.Decision.RememberPatterns) == 0 {
				t.Fatal("request must carry the displayed remember patterns")
			}
			e.ResponseCh <- PermissionReply{Response: PermAllowAlways}
		}
	}
	if asks != 1 {
		t.Fatalf("asks = %d, want exactly 1 (the second call is remembered)", asks)
	}
	if tool.executions != 2 {
		t.Fatalf("executions = %d, want 2", tool.executions)
	}
}

func TestPendingAuthorizationRechecked(t *testing.T) {
	for _, change := range []string{"replace", "filter", "policy"} {
		t.Run(change, func(t *testing.T) {
			tool := &writeMockTool{}
			a, path := newAskAgent(t, &mockClient{}, tool)
			events := NewRunEvents(nil)
			done := make(chan struct{})
			go func() {
				defer close(done)
				select {
				case event := <-events.Ch:
					req := event.(PermissionRequestEvent)
					switch change {
					case "replace":
						a.Registry.Register(&writeMockTool{})
					case "filter":
						a.SetToolFilter(func(string) bool { return false })
					case "policy":
						a.Checker.SetMode(permissions.ModePlan)
					}
					req.ResponseCh <- PermissionReply{Response: PermAllow}
				case <-t.Context().Done():
				}
			}()
			prep, result := a.prepareToolCall(t.Context(), events, toolCallInfo{toolName: tool.Name(), toolID: "file", arguments: map[string]any{"file_path": path, "content": "hello"}})
			if prep != nil || result == nil || result.output != "Tool authorization changed while the call was pending. The tool was not executed." || tool.executions != 0 {
				t.Fatal(prep, result)
			}
			<-done
		})
	}
}

func TestCoordinatorFilterRecheckedBeforeExecution(t *testing.T) {
	reg := tools.NewRegistry()
	a := New(nil, reg, "anthropic")
	tool := &mockTool{name: "ReadFile"}
	reg.Register(tool)
	active := false
	a.SetToolFilter(func(name string) bool { return !active || name == "Agent" })
	tc := toolCallInfo{toolName: tool.name, toolID: "read", arguments: map[string]any{}}
	prep, result := a.prepareToolCall(t.Context(), nil, tc)
	if prep == nil || result != nil {
		t.Fatal(prep, result)
	}
	active = true
	if got := a.executePreparedCall(t.Context(), tc, prep, nil); !got.isError || got.output != "Tool is unavailable or its authorization changed before execution." {
		t.Fatal(got)
	}
}

func TestDeferredInvocationRecheckedBeforeExecution(t *testing.T) {
	reg := tools.NewRegistry()
	a := New(nil, reg, "anthropic")
	tool := &deferredMockTool{name: "mcp__server__read"}
	reg.Register(tool)
	reg.SetLoadingMode(tools.McpLoadingNative)
	tc := toolCallInfo{toolName: tool.name, toolID: "read", arguments: map[string]any{}}
	if prep, result := a.prepareToolCall(t.Context(), nil, tc); prep != nil || result == nil || result.output != "Tool is not callable through this entry point." {
		t.Fatal(prep, result)
	}
	reg.MarkDiscovered(tool.name)
	prep, result := a.prepareToolCall(t.Context(), nil, tc)
	if prep == nil || result != nil {
		t.Fatal(prep, result)
	}
	reg.SetLoadingMode(tools.McpLoadingDispatch)
	if got := a.executePreparedCall(t.Context(), tc, prep, nil); !got.isError || got.output != "Tool is unavailable or its authorization changed before execution." {
		t.Fatal(got)
	}
}

func TestBackgroundPermissionAfterRunChannelClosed(t *testing.T) {
	for _, withHost := range []bool{false, true} {
		client := &mockClient{}
		tool := &writeMockTool{}
		a, path := newAskAgent(t, client, tool)
		client.responses = writeCallResponses(path, 1)
		want := PermDeny
		if withHost {
			want = PermAllow
			a.OnPermissionRequest = func(ctx context.Context, event PermissionRequestEvent) PermissionReply {
				if event.ToolID != "bg" || event.Decision.Reason != "Outside workspace" || event.AgentName != "worker" {
					t.Errorf("unexpected host callback: %+v", event)
				}
				return PermissionReply{Response: PermAllow}
			}
		}
		conv := conversation.NewManager()
		conv.AddUserMessage("write")
		var used, asked bool
		for event := range a.Run(t.Context(), conv) {
			switch e := event.(type) {
			case ToolUseEvent:
				used = e.ToolID == "w1"
			case PermissionRequestEvent:
				asked = used && e.ToolID == "w1" && e.Decision.Reason != ""
				e.ResponseCh <- PermissionReply{Response: PermAllow}
			}
		}
		if !asked || tool.request == nil {
			t.Fatal("expected tool use followed by approval and execution")
		}
		request := tools.PermissionRequest{Background: true, AgentName: "worker", ToolName: tool.Name(), ToolCallID: "bg", Reason: "Outside workspace"}
		if got := tool.request(t.Context(), request); got != int(want) {
			t.Fatalf("background permission = %d, want %d", got, want)
		}
	}
}

func TestPermissionConcurrentRunClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		events := NewRunEvents(nil)
		// Fill the stream with pending requests and block one more sender.
		count := cap(events.Ch) + 1
		replies := make(chan int, count)
		for range count {
			go func() {
				replies <- events.RequestPermission(t.Context(), tools.PermissionRequest{Background: true})
			}()
		}
		synctest.Wait()
		if len(events.Ch) != cap(events.Ch) || len(replies) != 0 {
			t.Fatal("expected pending requests and a blocked sender")
		}
		events.Close()
		for range count {
			if got := <-replies; got != int(PermDeny) {
				t.Fatalf("permission = %d, want deny", got)
			}
		}
	})
}

func BenchmarkPermissionRequest(b *testing.B) {
	events := NewRunEvents(nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for event := range events.Ch {
			event.(PermissionRequestEvent).ResponseCh <- PermissionReply{Response: PermAllow}
		}
	}()
	for b.Loop() {
		events.RequestPermission(b.Context(), tools.PermissionRequest{ToolName: "WriteFile"})
	}
	events.Close()
	<-done
}
