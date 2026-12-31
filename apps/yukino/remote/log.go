package remote

import (
	"fmt"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

var eventLog = logger.CreateChildLogger("remote")

func preview(text string, size int) string {
	if size <= TextPreviewChars {
		return text
	}
	return fmt.Sprintf("%s… (+%d chars)", utils.TruncateUTF16(text, TextPreviewChars), size-TextPreviewChars)
}

// AgentEventLogger logs noteworthy AgentEvents as structured lines: failed
// tool results and compact/retry (degraded service) at warn, agent errors at
// error. Routine progress events are dropped.
type AgentEventLogger struct{}

func (AgentEventLogger) OnEvent(ev agent.AgentEvent) {
	switch event := ev.(type) {
	case agent.ToolResultEvent:
		if !event.IsError {
			return
		}
		size := utils.UTF16Len(event.Output)
		eventLog.Warn(map[string]any{
			"event":       "tool_result",
			"tool":        event.ToolName,
			"toolId":      event.ToolID,
			"isError":     true,
			"elapsedMs":   event.Elapsed.Round(time.Millisecond).Milliseconds(),
			"outputChars": size,
			"output":      preview(event.Output, size),
		}, "agent event")
	case agent.RetryEvent:
		eventLog.Warn(map[string]any{"event": "retry", "reason": event.Reason, "delayMs": event.Wait.Milliseconds()}, "agent event")
	case agent.CompactEvent:
		eventLog.Warn(map[string]any{"event": "compact", "message": event.Message}, "agent event")
	case agent.ErrorEvent:
		eventLog.Error(map[string]any{"event": "error", "err": event.Message}, "agent event")
	}
}
