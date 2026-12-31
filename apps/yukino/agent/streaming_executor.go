package agent

import (
	"context"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/parallel"
	"github.com/hangtiancheng/yukino-code/apps/yukino/telemetry"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type toolBatch struct {
	concurrent bool
	calls      []toolCallEntry
}

type toolCallEntry struct {
	tc    toolCallInfo
	index int
}

type toolCallInfo struct {
	scriptTool tools.Tool
	recovery   bool
	toolID     string
	toolName   string
	arguments  map[string]any
	parseError string
}

type StreamingExecutor struct {
	before    func(string) error
	onResult  func(ToolResultEvent) error
	failure   error
	registry  *tools.Registry
	events    *RunEvents
	telemetry *telemetry.AgentTelemetry

	mu    sync.Mutex
	calls []toolCallInfo
}

func NewStreamingExecutor(registry *tools.Registry, events *RunEvents, agentTelemetry *telemetry.AgentTelemetry) *StreamingExecutor {
	return &StreamingExecutor{
		registry:  registry,
		events:    events,
		telemetry: agentTelemetry,
	}
}

func (se *StreamingExecutor) Submit(tc toolCallInfo) {
	se.mu.Lock()
	se.calls = append(se.calls, tc)
	se.mu.Unlock()
}

// ExecuteAll mirrors the reference executeTools/executeBatch split: each
// concurrency batch first runs the loop-side preparation (abort check,
// filter, routing, hooks, permissions) sequentially for every call, and only
// then executes the approved calls — concurrently for parallel batches, one
// at a time otherwise. Results are emitted and finalized in completion
// order while the returned slice retains call order for persistence.
func (se *StreamingExecutor) ExecuteAll(ctx context.Context, agent *Agent) []ToolResultEvent {
	se.mu.Lock()
	calls := se.calls
	se.calls = nil
	se.mu.Unlock()

	results := make([]ToolResultEvent, len(calls))

	entries := make([]toolCallEntry, 0, len(calls))
	for i, c := range calls {
		entries = append(entries, toolCallEntry{tc: c, index: i})
	}

	batches := partitionToolCalls(entries, se.registry)

	for _, batch := range batches {
		if batch.concurrent && len(batch.calls) > 1 {
			type preparedEntry struct {
				entry toolCallEntry
				prep  *toolPreparation
			}
			ready := make([]preparedEntry, 0, len(batch.calls))
			for _, entry := range batch.calls {
				if !se.start(ctx, entry.tc.toolID) {
					return results
				}
				prep, immediate := se.prepare(ctx, agent, entry.tc)
				if immediate != nil {
					se.emitResult(*immediate)
					results[entry.index] = *immediate
					continue
				}
				ready = append(ready, preparedEntry{entry: entry, prep: prep})
			}
			done := make(chan int, len(ready))
			go func() {
				parallel.For(len(ready), func(i int) {
					pe := ready[i]
					results[pe.entry.index] = agent.executePreparedCall(ctx, pe.entry.tc, pe.prep, se.telemetry)
					done <- i
				})
				close(done)
			}()
			for i := range done {
				pe := ready[i]
				result := results[pe.entry.index]
				agent.finalizeToolResult(ctx, pe.entry.tc, pe.prep, result)
				se.emitResult(result)
			}
		} else {
			for _, entry := range batch.calls {
				if !se.start(ctx, entry.tc.toolID) {
					return results
				}
				prep, immediate := se.prepare(ctx, agent, entry.tc)
				if immediate != nil {
					se.emitResult(*immediate)
					results[entry.index] = *immediate
					continue
				}
				r := agent.executePreparedCall(ctx, entry.tc, prep, se.telemetry)
				agent.finalizeToolResult(ctx, entry.tc, prep, r)
				se.emitResult(r)
				results[entry.index] = r
			}
		}
	}

	return results
}

// prepare runs the loop-side pipeline for one call. A nil preparation with a
// nil result means the call goes to the executor untouched (parse errors are
// the executor's to report, like the reference).
func (se *StreamingExecutor) prepare(ctx context.Context, agent *Agent, tc toolCallInfo) (*toolPreparation, *ToolResultEvent) {
	if tc.parseError != "" {
		return nil, nil
	}
	return agent.prepareToolCall(ctx, se.events, tc)
}

func (se *StreamingExecutor) emitResult(r ToolResultEvent) {
	if se.onResult != nil {
		if se.failure == nil {
			se.failure = se.onResult(r)
		}
		return
	}
	se.events.Ch <- r
}

func partitionToolCalls(entries []toolCallEntry, registry *tools.Registry) []toolBatch {
	var batches []toolBatch
	for _, entry := range entries {
		tool := registry.Get(entry.tc.toolName)
		safe := tool != nil && tools.IsConcurrencySafe(tool, entry.tc.arguments)

		if safe && len(batches) > 0 && batches[len(batches)-1].concurrent {
			batches[len(batches)-1].calls = append(batches[len(batches)-1].calls, entry)
		} else {
			batches = append(batches, toolBatch{
				concurrent: safe,
				calls:      []toolCallEntry{entry},
			})
		}
	}
	return batches
}

func (se *StreamingExecutor) HasPending() bool {
	se.mu.Lock()
	defer se.mu.Unlock()
	return len(se.calls) > 0
}

func (se *StreamingExecutor) start(ctx context.Context, id string) bool {
	if se.before == nil {
		return true
	}
	if se.failure != nil || ctx.Err() != nil {
		return false
	}
	se.failure = se.before(id)
	return se.failure == nil
}
