package consumer_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/a2a"
	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/compact"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/file_history"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/frontmatter"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/goal"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/images"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/memory"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/memory_background"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/memory_consolidation"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/memory_extractor"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/plan_file"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/project"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/prompt"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/recover"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/remote"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/sandbox"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/telemetry"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/tool_result"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/update"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/user_bash"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/utils"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/vscode"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/workflow"
	_ "github.com/hangtiancheng/yukino-code/apps/yukino/worktree"
)

type provider struct {
	turn  int
	names []string
}

func (*provider) SetSystemPrompt(string) {}
func (p *provider) Stream(ctx context.Context, conv *conversation.Manager, schemas []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	events := make(chan llm.StreamEvent, 3)
	failures := make(chan error)
	if p.turn == 0 {
		for _, schema := range schemas {
			p.names = append(p.names, schema["name"].(string))
		}
		events <- llm.ToolCallComplete{ToolID: "call-1", ToolName: "Echo", Arguments: map[string]any{}}
		events <- llm.StreamEnd{StopReason: "tool_use"}
	} else {
		events <- llm.TextDelta{Text: "done"}
		events <- llm.StreamEnd{StopReason: "end_turn"}
	}
	p.turn++
	close(events)
	close(failures)
	return events, failures
}

type echo struct {
	calls    int
	disposed bool
}

func (e *echo) Dispose() error { e.disposed = true; return nil }

func (*echo) Name() string                 { return "Echo" }
func (*echo) Description() string          { return "Return a fixed message." }
func (*echo) Category() tools.ToolCategory { return tools.CategoryRead }
func (*echo) Schema() map[string]any {
	return map[string]any{"name": "Echo", "description": "Echo", "input_schema": map[string]any{"type": "object", "properties": map[string]any{}}}
}
func (e *echo) Execute(context.Context, map[string]any) tools.ToolResult {
	e.calls++
	return tools.ToolResult{Output: "echo-result"}
}

var _ llm.Client = (*provider)(nil)
var _ tools.Tool = (*echo)(nil)

func TestManagedSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	tool := &echo{}
	client := &provider{}
	s, err := yukino.NewAgentSession(yukino.AgentSessionOptions{
		Cwd: t.TempDir(), Client: client,
		Tools:       map[string]bool{"ReadFile": true, "Bash": true},
		CustomTools: []tools.Tool{tool}, ExcludeTools: map[string]bool{"Bash": true},
		NoProjectResources: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Dispose()
	unsubscribe := s.Subscribe(func(event any) {
		if event.(map[string]any)["type"] == "run_started" {
			if _, err := s.Prompt(t.Context(), yukino.PromptInput{Text: "overlap"}); !errors.Is(err, yukino.ErrSessionBusy) {
				t.Errorf("overlapping prompt: %v", err)
			}
		}
	})
	defer unsubscribe()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result, err := s.Prompt(ctx, yukino.PromptInput{Text: "Run Echo"})
	if err != nil || result.Text != "done" || result.Status != "completed" || result.SessionID != s.SessionID() || result.RunID == "" || len(result.Messages) == 0 || tool.calls != 1 {
		t.Fatalf("result=%+v calls=%d err=%v", result, tool.calls, err)
	}
	inputs, err := history.LoadInputs()
	if err != nil || len(inputs) != 1 || inputs[0].Source != "sdk" {
		t.Fatalf("session history: %+v, %v", inputs, err)
	}
	slices.Sort(client.names)
	if !slices.Equal(client.names, []string{"Echo", "ReadFile"}) {
		t.Fatalf("tools: %v", client.names)
	}
	if err := s.Dispose(); err != nil || tool.disposed {
		t.Fatalf("dispose: %v, borrowed tool disposed: %v", err, tool.disposed)
	}
	if _, err := s.Prompt(ctx, yukino.PromptInput{Text: "again"}); !errors.Is(err, yukino.ErrSessionDisposed) {
		t.Fatalf("prompt after disposal: %v", err)
	}
}

func TestToolLoopAndSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	registry := tools.NewRegistry()
	defer registry.Dispose()
	registry.Register(&echo{})
	runner := agent.New(&provider{}, registry, "anthropic")
	runner.WorkDir = t.TempDir()
	runner.MaxIterations = 3
	runner.SessionID = session.NewID()
	runner.TranscriptPath = session.SessionFilePath(runner.WorkDir, runner.SessionID)
	conv := conversation.NewManager()
	conv.AddUserMessage("Run Echo")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var text string
	var result, complete bool
	for event := range runner.Run(ctx, conv) {
		switch event := event.(type) {
		case agent.StreamText:
			text += event.Text
		case agent.ToolResultEvent:
			result = event.Output == "echo-result" && !event.IsError
		case agent.LoopComplete:
			complete = true
		case agent.ErrorEvent:
			t.Fatal(event.Message)
		}
	}
	if text != "done" || !result || !complete {
		t.Fatalf("text=%q tool=%v complete=%v", text, result, complete)
	}
	saved, err := session.LoadSession(runner.WorkDir, runner.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := session.RebuildFromSession(saved, false)
	if err != nil || len(replay) == 0 {
		t.Fatalf("session round trip: %v, messages=%d", err, len(saved))
	}
}

func TestCancellation(t *testing.T) {
	registry := tools.NewRegistry()
	defer registry.Dispose()
	runner := agent.New(&provider{}, registry, "anthropic")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stopped bool
	for event := range runner.Run(ctx, conversation.NewManager()) {
		if event, ok := event.(agent.LoopComplete); ok {
			stopped = event.StopReason == "interrupted"
		}
	}
	if !stopped {
		t.Fatal("cancelled run did not report interruption")
	}
}
