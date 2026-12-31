package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/telemetry"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func (a *Agent) scriptAllowed(name string) bool {
	return js_vm.Callable(name) && (a.ToolNameFilter == nil || a.ToolNameFilter(name))
}

func (a *Agent) codeGuidance() string {
	mode, ok := a.Registry.Get(code_mode.Name).(*code_mode.Tool)
	if !ok {
		return ""
	}
	var b strings.Builder
	b.WriteString("Code Mode callable tools (use describeTool for full schemas or searchTools for additional tools):\n")
	first := true
	remaining := mode.Config.InlineBudget
	for _, t := range a.Registry.ListTools() {
		if remaining <= 0 {
			break
		}
		if !tools.CanExpose(t, true) || !a.scriptAllowed(t.Name()) {
			continue
		}
		input, err := utils.StableJSON(t.Schema()["input_schema"])
		if err != nil {
			continue
		}
		line := fmt.Sprintf("%s: %s\nInput: %s", t.Name(), t.Description(), input)
		if !first {
			line = "\n\n" + line
		}
		cost := utils.UTF16Len(line)
		if cost <= remaining {
			first = false
			b.WriteString(line)
			remaining -= cost
		}
	}
	return b.String()
}

func (a *Agent) codeHost(parent string, events *RunEvents, metrics *telemetry.AgentTelemetry) code_mode.Host {
	declarations := []code_mode.Declaration{}
	allowed := make(map[string]tools.Tool)
	for _, t := range a.Registry.ListTools() {
		if !tools.CanExpose(t, true) || !a.scriptAllowed(t.Name()) {
			continue
		}
		d := code_mode.Declaration{Name: t.Name(), Description: t.Description(), Schema: t.Schema(), Namespace: "builtin", Source: map[string]string{"kind": "builtin"}}
		if mcp, ok := t.(tools.MCPTool); ok {
			d.Namespace = mcp.MCPServerName()
			d.Source = map[string]string{"kind": "mcp", "id": d.Namespace}
		}
		declarations = append(declarations, d)
		allowed[t.Name()] = t
	}
	return code_mode.Host{Path: a.sessionFilePath(), Tools: declarations, Execute: func(ctx context.Context, calls []code_mode.Call, before func(int) error, receive func(int, tools.ToolResult) error) error {
		executor := NewStreamingExecutor(a.Registry, events, metrics)
		ids := make(map[string]int, len(calls))
		for _, c := range calls {
			tool := allowed[c.Name]
			id := fmt.Sprintf("%s/c%d", parent, c.ID)
			tc := toolCallInfo{toolID: id, toolName: c.Name, arguments: c.Args, scriptTool: tool}
			if tool == nil || !a.authorizedTool(tc, tool, nil) {
				return errors.New("Code Mode called an unavailable tool.")
			}
			ids[id] = c.ID
			executor.Submit(tc)
		}
		executor.before = func(id string) error { return before(ids[id]) }
		executor.onResult = func(result ToolResultEvent) error { return receive(ids[result.ToolID], result.ToolResult) }
		executor.ExecuteAll(ctx, a)
		return executor.failure
	}}
}

func (a *Agent) recoverCodeMode(ctx context.Context, events *RunEvents, conv *conversation.Manager, metrics *telemetry.AgentTelemetry) error {
	calls := conv.PendingToolUses(code_mode.Name)
	if len(calls) == 0 {
		return nil
	}
	path := a.sessionFilePath()
	ctx, release, err := code_mode.LockRecovery(ctx, path, calls)
	if err != nil {
		return err
	}
	defer release()
	var interrupted []conversation.ToolResultBlock
	for _, use := range conv.PendingToolUses("") {
		if use.ToolName != code_mode.Name {
			interrupted = append(interrupted, conversation.ToolResultBlock{ToolUseID: use.ToolUseID, Content: conversation.InterruptedToolResult, IsError: true})
		}
	}
	if len(interrupted) > 0 && path != "" {
		msg := session.FromConversation(conversation.Message{Role: "user", ToolResults: interrupted})
		if err := session.SaveTranscriptMessage(path, msg); err != nil {
			return err
		}
	}
	for _, result := range interrupted {
		conv.InsertRecoveredToolResult(result)
	}
	for _, c := range calls {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		tc := toolCallInfo{toolID: c.ToolUseID, toolName: c.ToolName, arguments: c.Arguments, recovery: true}
		result := ToolResultEvent{ToolID: tc.toolID, ToolName: tc.toolName, ToolResult: tools.ToolResult{Output: "Code Mode recovery is disabled or not available to this agent.", IsError: true}}
		if tool, ok := a.Registry.Get(code_mode.Name).(*code_mode.Tool); ok && a.CanInvokeDirect(tool) && path != "" {
			prep, immediate := a.prepareToolCall(ctx, events, tc)
			if immediate != nil {
				result = *immediate
			} else {
				result = a.executePreparedCall(ctx, tc, prep, metrics)
				result.Elapsed = 0
			}
		}
		if result.Suspended {
			return context.Canceled
		}
		if err := code_mode.SaveRecovery(path, c.ToolUseID, result.ToolResult); err != nil {
			return err
		}
		conv.InsertRecoveredToolResult(result.block())
		events.Ch <- result
	}
	return nil
}
