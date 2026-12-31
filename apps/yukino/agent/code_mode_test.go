package agent

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/telemetry"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestCodeMode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	reg := tools.NewRegistry()
	reg.Register(&mockTool{name: "Read", result: "read"})
	reg.Register(&mockTool{name: "Secret"})
	reg.Register(&mockTool{name: "Workflow"})
	code_mode.Register(reg, config.CodeModeConfig{Mode: "only", InlineBudget: 12000})
	a := New(nil, reg, "anthropic")
	a.ToolNameFilter = func(name string) bool { return name != "Secret" }
	if got := a.currentToolSchemas(); len(got) != 2 || !a.hasToolSchema(got, "Workflow") || !a.hasToolSchema(got, "CodeMode") {
		t.Fatal(got)
	}
	events := NewRunEvents(nil)
	metrics := telemetry.StartAgentTelemetry("", nil)
	defer telemetry.EndAgentTelemetry(metrics, "completed")
	if _, result := a.prepareToolCall(t.Context(), events, toolCallInfo{toolName: "Read"}); result == nil || !result.IsError {
		t.Fatal("direct call in only mode")
	}
	count := 0
	run := func(code string, timeout int) ToolResultEvent {
		count++
		e := NewStreamingExecutor(reg, events, metrics)
		e.Submit(toolCallInfo{toolID: fmt.Sprintf("outer-%d", count), toolName: "CodeMode", arguments: map[string]any{"code": code, "timeout_ms": timeout}})
		return e.ExecuteAll(t.Context(), a)[0]
	}
	got := run(`const found = searchTools("Read")
 if (found.length!==1 || describeTool("Read").namespace!=="builtin" || tools.Secret || tools.Workflow || tools.CodeMode || globalThis.process) throw Error("unexpected declarations")
 const pair=await Promise.all([tools.Read({}),namespaces.builtin.Read()])
 store("answer",pair.map(x=>x.output))
 text(load("answer"))
 return (await tools.Read()).output`, 15000)
	if got.StructuredContent["value"] != "read" || len(got.RawContent) != 2 {
		t.Fatalf("missing script result details: %+v", got)
	}
	if got.IsError || got.Output != "Script completed\n[\"read\",\"read\"]\nread" {
		t.Fatal(got)
	}
	if got := run(`store("answer",0); throw Error("stop")`, 15000); !got.IsError {
		t.Fatal(got)
	}
	if got := run(`return load("answer")`, 15000); got.Output != "Script completed\n[\"read\",\"read\"]" {
		t.Fatal(got)
	}
	if got := run("while(true){}", 20); !got.IsError || !strings.Contains(got.Output, "deadline") {
		t.Fatal(got)
	}
}

func TestCodeModeNestedPermission(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	write := &writeMockTool{}
	client := &mockClient{}
	a, path := newAskAgent(t, client, write)
	a.SessionID = "script"
	persistTestInput(t, a)
	code_mode.Register(a.Registry, config.CodeModeConfig{Mode: "on"})
	client.responses = writeCallResponses(path, 1)
	client.responses[0][0] = llm.ToolCallStart{ToolName: "CodeMode", ToolID: "script"}
	client.responses[0][1] = llm.ToolCallComplete{ToolName: "CodeMode", ToolID: "script", Arguments: map[string]any{"code": fmt.Sprintf(`return (await tools.WriteFile({file_path:%q,content:"x"})).isError`, path)}}
	approved := false
	var result string
	for ev := range a.Run(t.Context(), conversation.NewManager()) {
		switch e := ev.(type) {
		case PermissionRequestEvent:
			approved = e.ToolName == "WriteFile"
			e.ResponseCh <- PermissionReply{Response: PermDeny}
		case ErrorEvent:
			t.Error(e)
		case ToolResultEvent:
			if e.ToolName == "CodeMode" {
				result = e.Output
			}
		}
	}
	if !approved || write.executions != 0 || result != "Script completed\ntrue" {
		t.Fatal(approved, write.executions, result)
	}
	records, err := session.LoadSession(a.WorkDir, a.SessionID)
	if err != nil || len(records) < 8 || records[2].Type != session.CodeModeRecord {
		t.Fatal(err, records)
	}
}

func TestCodeModeResumeBeforePrompt(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			defer storage.CloseDatabase()
			write := &writeMockTool{}
			ag, file := newAskAgent(t, &mockClient{}, write)
			ag.WorkDir = home
			ag.SessionID = "resume"
			if enabled {
				code_mode.Register(ag.Registry, config.CodeModeConfig{Mode: "on"})
			}
			code := fmt.Sprintf(`return (await tools.WriteFile({file_path:%q,content:"x"})).isError`, file)
			use := conversation.ToolUseBlock{ToolUseID: "pending", ToolName: "CodeMode", Arguments: map[string]any{"code": code}}
			conv := conversation.NewManager()
			conv.AddAssistantMessageWithTools("", []conversation.ToolUseBlock{use, {ToolName: "WriteFile", ToolUseID: "ordinary", Arguments: map[string]any{"file_path": file, "content": "never retry"}}})
			if err := ag.persistLastMessage(conv); err != nil {
				t.Fatal(err)
			}
			input, err := history.RecordInput(history.InputOptions{Cwd: home, SessionID: &ag.SessionID, Source: "sdk", Text: "next"})
			if err != nil {
				t.Fatal(err)
			}
			msg, err := session.SavePrompt(conv, home, ag.SessionID, input, session.Message{Content: "next"})
			if err != nil {
				t.Fatal(err)
			}
			conv.AppendMessages([]conversation.Message{msg.ToConversation()})
			asked := false
			var results []ToolResultEvent
			for ev := range ag.Run(t.Context(), conv) {
				switch e := ev.(type) {
				case PermissionRequestEvent:
					asked = e.ToolID == "pending/c1" && e.ToolName == "WriteFile"
					e.ResponseCh <- PermissionReply{Response: PermDeny}
				case ToolResultEvent:
					results = append(results, e)
				case ErrorEvent:
					t.Fatal(e)
				}
			}
			if asked != enabled || write.executions != 0 || len(results) != 1 || results[0].ToolID != "pending" || results[0].IsError == enabled || enabled && results[0].Output != "Script completed\ntrue" {
				t.Fatal(asked, write.executions, results)
			}
			saved, err := session.LoadSession(home, ag.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := session.RebuildFromSession(saved, false)
			if err != nil || len(restored) < 3 || len(restored[1].ToolResults) != 2 || restored[1].ToolResults[0].Content != conversation.InterruptedToolResult || restored[1].ToolResults[1].ToolUseID != "pending" || restored[2].Content != "next" || conv.HasPendingToolResults() {
				t.Fatal(err, restored)
			}
		})
	}
}
