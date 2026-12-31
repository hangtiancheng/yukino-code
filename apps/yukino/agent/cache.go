package agent

import (
	"context"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

// EnableCacheWarming wraps the agent client with the runtime cache controller
// (request tracking + prompt-cache warming). systemPrompt must match the
// prompt the client was created with.
func (a *Agent) EnableCacheWarming(provider *config.ProviderConfig, systemPrompt string) {
	if provider == nil || a.Client == nil || a.Cache != nil {
		return
	}
	goalStatus := func() string {
		if a.GoalManager == nil {
			return ""
		}
		if g := a.GoalManager.Get(); g != nil {
			return g.Status
		}
		return ""
	}
	branchCurrent := func(branch string) bool {
		current := a.SessionID
		if path := a.sessionFilePath(); path != "" {
			if leaf, err := session.ActiveLeaf(path); err == nil && leaf != "" {
				current = leaf
			}
		}
		return branch == current
	}
	var acquire func() (func() error, error)
	if target, ok := a.storageTarget(); ok {
		acquire = func() (func() error, error) {
			lease, err := session.AcquireRunLease(target, "warming")
			if err != nil {
				return nil, err
			}
			return lease.Release, nil
		}
	}
	controller := llm.NewRuntimeCacheController(llm.RuntimeCacheControllerOptions{
		Provider: provider,
		Client:   a.Client,
		Context: llm.ExecutionContext{
			SessionID: a.SessionID,
			AgentID:   a.agentName(),
			Purpose:   llm.PurposeMain,
			Scope:     llm.ExecutionScope{SessionID: a.SessionID},
		},
		SystemPrompt:  systemPrompt,
		Cwd:           a.CurrentCwd(),
		AcquireLease:  acquire,
		ContextWindow: a.ContextWindow,
		Schemas:       a.currentToolSchemas,
		GoalStatus:    goalStatus,
		Branch:        branchCurrent,
	})
	a.Cache = controller
	a.Client = controller.Client
}

// GetCacheStatus exposes the runtime status for remote runtime_status emission.
func (a *Agent) GetCacheStatus() llm.RuntimeStatus {
	if a.Cache == nil {
		return llm.RuntimeStatus{}
	}
	return a.Cache.GetRuntimeStatus()
}

func cacheEventKind(event AgentEvent) (string, string) {
	switch e := event.(type) {
	case CompactEvent:
		return "compact", ""
	case ErrorEvent:
		return "error", ""
	case LoopComplete:
		return "loop_complete", e.StopReason
	case TurnComplete:
		return "turn_complete", ""
	default:
		return "", ""
	}
}

// observeCacheEvents forwards agent events through the cache controller and
// ends the run once the event stream drains, mirroring the reference runtime's
// handleAgentEvent/endRun loop.
func (a *Agent) observeCacheEvents(ctx context.Context, inner <-chan AgentEvent) <-chan AgentEvent {
	outer := make(chan AgentEvent, 32)
	go func() {
		defer close(outer)
		completed, failed := false, false
		for event := range inner {
			kind, stopReason := cacheEventKind(event)
			a.Cache.HandleAgentEvent(kind, stopReason)
			switch e := event.(type) {
			case ErrorEvent:
				failed = true
			case LoopComplete:
				completed = e.StopReason != "interrupted" && e.StopReason != "retry_aborted" && e.StopReason != "budget_limited"
			}
			outer <- event
		}
		a.Cache.EndRun(completed && !failed && ctx.Err() == nil)
	}()
	return outer
}
