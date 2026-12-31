package agent

import (
	"context"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type PermissionCallback func(context.Context, PermissionRequestEvent) PermissionReply

// RunEvents owns one ordered event stream. Only the run owner calls Close.
type RunEvents struct {
	Ch   chan AgentEvent
	host PermissionCallback
	done chan struct{}
	mu   sync.RWMutex
}

func NewRunEvents(host PermissionCallback) *RunEvents {
	return &RunEvents{Ch: make(chan AgentEvent, 32), host: host, done: make(chan struct{})}
}

func (r *RunEvents) Close() {
	// Wake blocked senders before waiting for them to leave the send select.
	close(r.done)
	r.mu.Lock()
	close(r.Ch)
	r.mu.Unlock()
}

func (r *RunEvents) sendPermission(ctx context.Context, event PermissionRequestEvent) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	select {
	case <-r.done:
		return false
	default:
	}
	select {
	case r.Ch <- event:
		return true
	case <-ctx.Done():
	case <-r.done:
	}
	return false
}

func (r *RunEvents) request(event PermissionRequestEvent, background bool) PermissionReply {
	ctx := event.Context
	deny := PermissionReply{Response: PermDeny}
	if ctx.Err() != nil {
		return deny
	}
	if background && r.host != nil {
		return r.host(ctx, event)
	}
	response := make(chan PermissionReply, 1)
	event.ResponseCh = response
	if !r.sendPermission(ctx, event) {
		if r.host != nil && ctx.Err() == nil {
			return r.host(ctx, event)
		}
		return deny
	}
	select {
	case reply := <-response:
		return reply
	case <-ctx.Done():
	case <-r.done:
	}
	return deny
}

func NewPermissionRequestEvent(ctx context.Context, request tools.PermissionRequest) PermissionRequestEvent {
	return PermissionRequestEvent{
		Context: ctx, AgentName: request.AgentName, Cwd: request.Cwd,
		ToolName: request.ToolName, ToolID: request.ToolCallID, Args: request.Args, Desc: request.Desc,
		Decision: permissions.Decision{Effect: permissions.Ask, Reason: request.Reason, RememberPatterns: request.RememberPatterns},
	}
}

func (r *RunEvents) RequestPermission(ctx context.Context, request tools.PermissionRequest) int {
	return int(r.request(NewPermissionRequestEvent(ctx, request), request.Background).Response)
}
