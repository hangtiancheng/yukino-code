package subagent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type scriptedChild struct {
	turns   [][]llm.StreamEvent
	failure error
}

func (*scriptedChild) SetSystemPrompt(string) {}
func (c *scriptedChild) Stream(_ context.Context, _ *conversation.Manager, _ []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	turn := c.turns[0]
	c.turns = c.turns[1:]
	events := make(chan llm.StreamEvent, len(turn))
	for _, ev := range turn {
		events <- ev
	}
	close(events)
	failures := make(chan error, 1)
	if c.failure != nil {
		failures <- c.failure
	}
	close(failures)
	return events, failures
}

func childHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Cleanup(func() { _ = storage.CloseDatabase() })
	return t.TempDir()
}

func TestSpawnProgressTranscriptAndReuse(t *testing.T) {
	cwd := childHome(t)
	client := &scriptedChild{turns: [][]llm.StreamEvent{
		{llm.ToolCallComplete{ToolID: "call", ToolName: "Missing", Arguments: map[string]any{}}, llm.StreamEnd{StopReason: "tool_use"}},
		{llm.TextDelta{Text: "first"}, llm.StreamEnd{StopReason: "end_turn", Usage: llm.UsageInfo{InputTokens: 31, OutputTokens: 4}}},
		{llm.TextDelta{Text: "second"}, llm.StreamEnd{StopReason: "end_turn"}},
	}}
	registry := tools.NewRegistry()
	initial := conversation.NewManager()
	initial.AddUserMessage("inherited")
	opts := SubagentRunOptions{Conversation: conversation.NewManager(), ContextSnapshot: initial, SessionID: "child-reuse", BackgroundTasks: new(false)}
	var events []string
	var progress []string
	for _, want := range []string{"first", "second"} {
		got, err := SpawnSubagent(t.Context(), &AgentDefinition{AgentType: "test"}, want+" prompt", client, registry, &config.ProviderConfig{Protocol: "anthropic"}, cwd,
			func(_ int, tool string) { progress = append(progress, tool) }, func(ev SubagentProgressEvent) { events = append(events, ev.Type) }, "", nil, opts)
		if err != nil || got != want {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	for _, kind := range []string{"tool_use", "tool_result", "turn_complete", "usage"} {
		if !slices.Contains(events, kind) {
			t.Fatal(events)
		}
	}
	if !slices.Contains(progress, "Missing") {
		t.Fatal(progress)
	}
	path, err := storage.SessionPath(opts.SessionID, TranscriptFilename)
	if err != nil {
		t.Fatal(err)
	}
	records, err := session.LoadTranscript(path)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, record := range records {
		counts[record.Content]++
	}
	for _, text := range []string{"inherited", "first prompt", "second prompt", "first", "second"} {
		if counts[text] != 1 {
			t.Fatalf("transcript: %v", counts)
		}
	}
}

func TestSpawnFailureAndNoPersist(t *testing.T) {
	cwd := childHome(t)
	for _, ephemeral := range []bool{true, false} {
		client := &scriptedChild{turns: [][]llm.StreamEvent{{llm.TextDelta{Text: "partial"}}}, failure: errors.New("broken model")}
		opts := SubagentRunOptions{SessionID: "child-error", NoPersist: ephemeral}
		_, err := SpawnSubagent(t.Context(), &AgentDefinition{AgentType: "test"}, "prompt", client, tools.NewRegistry(), nil, cwd, nil, nil, "", nil, opts)
		if err == nil || strings.Count(err.Error(), "broken model") != 1 || !strings.Contains(err.Error(), "Partial output:\npartial") || strings.Contains(err.Error(), "Transcript session ID: child-error") == ephemeral {
			t.Fatalf("ephemeral=%t: %v", ephemeral, err)
		}
		path, _ := storage.SessionPath(opts.SessionID, TranscriptFilename)
		records, loadErr := session.LoadTranscript(path)
		if ephemeral {
			if len(records) != 0 {
				t.Fatal("in-memory transcript leaked")
			}
		} else if loadErr != nil || len(records) == 0 || records[len(records)-1].Type != SubagentErrorRecordType {
			t.Fatal(loadErr, records)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := SpawnSubagent(ctx, nil, "", nil, nil, nil, cwd, nil, nil, "", nil, SubagentRunOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestAgentToolSharesForegroundAndBackgroundExecution(t *testing.T) {
	cwd := childHome(t)
	for _, background := range []bool{false, true} {
		client := &scriptedChild{turns: [][]llm.StreamEvent{{llm.TextDelta{Text: "completed task"}, llm.StreamEnd{StopReason: "end_turn"}}}}
		var statuses []string
		manager := NewTaskManager()
		tool := &AgentTool{Client: client, Provider: &config.ProviderConfig{Protocol: "anthropic"}, Registry: tools.NewRegistry(), TaskMgr: manager, NoPersist: true, Conversation: conversation.NewManager(), OnProgress: func(ev SubAgentProgress) {
			if ev.Status != "" {
				statuses = append(statuses, ev.Status)
			}
		}}
		ctx := tools.WithExecutionContext(t.Context(), tools.ExecutionContext{WorkDir: cwd, ToolCallID: "caller"})
		result := tool.Execute(ctx, map[string]any{"kind": "subagent", "prompt": "do it", "description": "task", "run_in_background": background})
		if result.IsError {
			t.Fatal(result)
		}
		if background {
			if err := manager.WaitAll(ctx, nil); err != nil {
				t.Fatal(err)
			}
			notifications, err := manager.DrainNotifications()
			if err != nil || len(notifications) != 1 || notifications[0].TranscriptID != "" || notifications[0].Output != "completed task" {
				t.Fatal(err, notifications)
			}
		} else if result.Output != "completed task" {
			t.Fatal(result)
		}
		if !slices.Equal(statuses, []string{"running", "completed"}) {
			t.Fatal(statuses)
		}
	}
}

func TestTeammateForwardsPermissionDecision(t *testing.T) {
	cwd := childHome(t)
	client := &scriptedChild{turns: [][]llm.StreamEvent{
		{llm.ToolCallComplete{ToolID: "write", ToolName: "WriteFile", Arguments: map[string]any{"file_path": "a.txt", "content": "x"}}, llm.StreamEnd{StopReason: "tool_use"}},
		{llm.TextDelta{Text: "done"}, llm.StreamEnd{StopReason: "end_turn"}},
	}}
	registry := tools.NewRegistry()
	registry.Register(&tools.WriteFileTool{})
	checker := permissions.NewChecker(permissions.NewPathSandbox(cwd, true), permissions.NewRuleEngine(cwd), permissions.ModeDefault)
	checker.Teammate = true
	var got tools.PermissionRequest
	ctx := tools.WithExecutionContext(t.Context(), tools.ExecutionContext{RequestPermission: func(_ context.Context, request tools.PermissionRequest) int {
		got = request
		return int(agent.PermDeny)
	}})
	opts := SubagentRunOptions{AgentName: "worker", Conversation: conversation.NewManager(), NoPersist: true}
	_, err := SpawnSubagent(ctx, &AgentDefinition{AgentType: "test"}, "write", client, registry, &config.ProviderConfig{Protocol: "anthropic"}, cwd, nil, nil, "", checker, opts)
	if err != nil || !got.Background || got.AgentName != "worker" || got.ToolCallID != "write" || got.Reason == "" || len(got.RememberPatterns) == 0 {
		t.Fatal(got, err)
	}
}
