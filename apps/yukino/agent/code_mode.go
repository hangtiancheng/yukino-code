package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/telemetry"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func (a *Agent) scriptAllowed(name string) bool {
	return code_mode.Callable(name) && (a.ToolNameFilter == nil || a.ToolNameFilter(name))
}
func (a *Agent) codeGuidance() string {
	mode, ok := a.Registry.Get(code_mode.Name).(*code_mode.Tool)
	if !ok {
		return ""
	}
	var b strings.Builder
	b.WriteString("Code Mode callable tools (use describeTool for full schemas or searchTools for additional tools):")
	remaining := mode.Config.InlineBudget
	for _, t := range a.Registry.ListTools() {
		if remaining <= 0 {
			break
		}
		if !tools.CanExpose(t, true) || !a.scriptAllowed(t.Name()) {
			continue
		}
		input, err := json.Marshal(t.Schema()["input_schema"])
		if err != nil {
			continue
		}
		line := fmt.Sprintf("\n%s: %s\nInput: %s\n", t.Name(), t.Description(), input)
		if len(line) <= remaining {
			b.WriteString(line)
			remaining -= len(line)
		}
	}
	return b.String()
}
func (a *Agent) codeHost(parent string, events chan AgentEvent, metrics *telemetry.AgentTelemetry) code_mode.Host {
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
	return code_mode.Host{Path: a.sessionFilePath(), Tools: declarations, Execute: func(ctx context.Context, calls []code_mode.Call) []code_mode.Delivery {
		executor := NewStreamingExecutor(a.Registry, events, metrics)
		ids := make(map[string]int, len(calls))
		out := make([]code_mode.Delivery, 0, len(calls))
		executor.onResult = func(r toolExecResult) {
			out = append(out, code_mode.Delivery{ID: ids[r.toolID], Result: tools.ToolResult{Output: r.output, IsError: r.isError, ContentBlocks: r.contentBlocks, StructuredContent: r.structuredContent}})
		}
		for _, c := range calls {
			tc := toolCallInfo{toolID: fmt.Sprintf("%s:%d", parent, c.ID), toolName: c.Name, arguments: c.Args, scriptTool: allowed[c.Name]}
			if tc.scriptTool == nil {
				tc.parseError = "Code Mode called an unavailable tool"
			}
			ids[tc.toolID] = c.ID
			events <- ToolUseEvent{ToolID: tc.toolID, ToolName: tc.toolName, Args: tc.arguments}
			executor.Submit(tc)
		}
		executor.ExecuteAll(ctx, a)
		return out
	}}
}
