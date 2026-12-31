package yukino

import (
	"context"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
)

func TestCanceledPermissionSkipsInteraction(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	event := agent.PermissionRequestEvent{Context: ctx, ToolName: "WriteFile"}
	s := &AgentSession{interact: func(context.Context, string, any, func(any) (any, error)) (any, error) {
		t.Error("invoked the host for a canceled permission")
		return "allow", nil
	}}
	cancel()
	if reply := s.handlePermission(event.Context, event); reply.Response != agent.PermDeny {
		t.Fatalf("expected denial, got %v", reply)
	}
}
