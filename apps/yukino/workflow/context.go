package workflow

import (
	"context"
	"sync"
)

// SharedResources are the per-run concurrency and accounting primitives.
type SharedResources struct {
	Semaphore  *Semaphore
	Budget     *Budget
	AgentIDSeq int
}

// EngineContext is the mutable state of one workflow execution. Fields
// guarded by Mu are shared between the VM loop and agent workers.
type EngineContext struct {
	Ports        WorkflowPorts
	Host         *HostHandle
	Ctx          context.Context
	RunID        string
	WorkflowName string
	Cwd          string
	Resources    *SharedResources

	Mu                 sync.Mutex
	Journal            map[int]JournalEntry
	JournalInvalidated bool
	CurrentPhase       string
}

func CreateSharedResources(budgetTotal *int, maxConcurrency *int) *SharedResources {
	return &SharedResources{
		Semaphore: NewSemaphore(ClampMaxConcurrency(maxConcurrency)),
		Budget:    NewBudget(budgetTotal),
	}
}

// EngineContextOptions builds an EngineContext.
type EngineContextOptions struct {
	Ports          WorkflowPorts
	Host           *HostHandle
	Ctx            context.Context
	RunID          string
	WorkflowName   string
	Cwd            string
	BudgetTotal    *int
	MaxConcurrency *int
	Journal        []JournalEntry
}

func CreateEngineContext(opts EngineContextOptions) *EngineContext {
	journal := make(map[int]JournalEntry, len(opts.Journal))
	for _, entry := range opts.Journal {
		journal[entry.Seq] = entry
	}
	return &EngineContext{
		Ports:        opts.Ports,
		Host:         opts.Host,
		Ctx:          opts.Ctx,
		RunID:        opts.RunID,
		WorkflowName: opts.WorkflowName,
		Cwd:          opts.Cwd,
		Resources:    CreateSharedResources(opts.BudgetTotal, opts.MaxConcurrency),
		Journal:      journal,
	}
}
