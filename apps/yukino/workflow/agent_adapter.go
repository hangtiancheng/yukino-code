package workflow

import "context"

// AgentAdapterContext carries the per-call execution context.
type AgentAdapterContext struct {
	Host       *HostHandle
	Ctx        context.Context
	RunID      string
	AgentID    int
	OnProgress func(update AgentProgressUpdate)
}

// AgentAdapter runs one workflow agent call.
type AgentAdapter interface {
	Run(params *AgentRunParams, ctx *AgentAdapterContext) (AgentRunResult, error)
}
