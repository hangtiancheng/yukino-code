package agent

import (
	"context"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type AgentEvent interface{ agentEvent() }

type StreamText struct{ Text string }
type ThinkingText struct{ Text string }
type ThinkingComplete struct{ Thinking, Signature string }
type SteeringDelivered struct{ Text, InputID string }
type FollowUpDelivered struct{ Text, InputID string }
type ToolUseEvent struct {
	ToolID   string
	ToolName string
	Args     map[string]any
}
type ToolResultEvent struct {
	tools.ToolResult
	ToolID   string
	ToolName string
	Elapsed  time.Duration
}

func (e ToolResultEvent) Payload() map[string]any {
	data := map[string]any{"toolName": e.ToolName, "toolId": e.ToolID, "output": e.Output, "isError": e.IsError, "elapsed": e.Elapsed.Seconds()}
	if e.McpApp != nil {
		data["mcpApp"] = e.McpApp
	}
	if e.StructuredContent != nil {
		data["structuredContent"] = e.StructuredContent
	}
	if e.ContentBlocks != nil {
		data["contentBlocks"] = e.ContentBlocks
	}
	if e.RawContent != nil {
		data["rawContent"] = e.RawContent
	}
	if e.Artifact != nil {
		data["artifact"] = e.Artifact
	}
	if e.Suspended {
		data["suspended"] = true
	}
	return data
}

type TurnComplete struct{ Turn int }
type LoopComplete struct {
	TotalTurns int
	PlanReady  bool
	StopReason string
}
type UsageEvent llm.UsageInfo

func (e UsageEvent) Payload() map[string]any {
	usage := map[string]any{"inputTokens": e.InputTokens, "outputTokens": e.OutputTokens, "cacheReadInputTokens": e.CacheReadTokens, "cacheCreationInputTokens": e.CacheCreationTokens}
	if e.ReasoningTokens != nil {
		usage["reasoningTokens"] = *e.ReasoningTokens
	}
	if e.CacheCreationByTTL != nil {
		usage["cacheCreationByTTL"] = e.CacheCreationByTTL
	}
	return map[string]any{"usage": usage}
}

type ErrorEvent struct{ Message string }
type CompactEvent struct {
	Message  string
	Boundary *session.CompactBoundary
}

func (e CompactEvent) Payload() map[string]any {
	data := map[string]any{"message": e.Message}
	if e.Boundary != nil {
		data["boundary"] = e.Boundary
	}
	return data
}

type RetryEvent struct {
	Reason string
	Wait   time.Duration
}

type PermissionResponse int

const (
	PermAllow PermissionResponse = iota
	PermDeny
	PermAllowAlways
)

type PermissionReply struct {
	Response PermissionResponse
}

type PermissionRequestEvent struct {
	Context    context.Context
	AgentName  string
	Cwd        string
	ToolID     string
	Args       map[string]any
	Decision   permissions.Decision
	ToolName   string
	Desc       string
	ResponseCh chan<- PermissionReply
}

func (StreamText) agentEvent() {}

func (ThinkingText) agentEvent()      {}
func (ThinkingComplete) agentEvent()  {}
func (SteeringDelivered) agentEvent() {}
func (FollowUpDelivered) agentEvent() {}

func (ToolUseEvent) agentEvent()    {}
func (ToolResultEvent) agentEvent() {}

func (TurnComplete) agentEvent() {}

func (LoopComplete) agentEvent() {}
func (UsageEvent) agentEvent()   {}
func (ErrorEvent) agentEvent()   {}
func (CompactEvent) agentEvent() {}

func (RetryEvent) agentEvent()             {}
func (PermissionRequestEvent) agentEvent() {}

type AskUserQuestionEvent struct {
	Questions  []tools.Question
	ResponseCh chan map[string]string
}

func (AskUserQuestionEvent) agentEvent() {}

func (result ToolResultEvent) block() conversation.ToolResultBlock {
	return conversation.ToolResultBlock{ToolUseID: result.ToolID, Content: result.Output, IsError: result.IsError, ContentBlocks: result.ContentBlocks, StructuredContent: result.StructuredContent, RawContent: result.RawContent, Artifact: result.Artifact}
}
