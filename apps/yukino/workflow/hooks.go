package workflow

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	jsonschema "github.com/hangtiancheng/yukino-code/apps/yukino/internal/schema"
)

// SubWorkflowRunner executes a nested workflow() call.
type SubWorkflowRunner func(opts SubWorkflowOptions) (any, error)

// SubWorkflowOptions identifies a sub-workflow launch.
type SubWorkflowOptions struct {
	Name       string
	ScriptPath string
	Args       any
	Depth      int
}

// Hooks binds the engine context to one script VM. All VM access happens on
// the loop goroutine; agent workers post resolutions through post.
type Hooks struct {
	ctx            *EngineContext
	vm             *js_vm.VM
	loop           *scriptLoop
	runSubWorkflow SubWorkflowRunner
	depth          int
}

func makeHooks(ctx *EngineContext, loop *scriptLoop, runSubWorkflow SubWorkflowRunner, depth int) *Hooks {
	return &Hooks{ctx: ctx, vm: loop.vm, loop: loop, runSubWorkflow: runSubWorkflow, depth: depth}
}

func (h *Hooks) invoke(name, encoded string) js_vm.Value {
	invalid := func(msg string) js_vm.Value { return h.rejectAsync("WorkflowError", msg) }
	raw := []byte(encoded)
	if err := js_vm.ValidateJSON(raw, 256<<10, true); err != nil {
		return invalid(err.Error())
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return invalid("Invalid Workflow call")
	}
	switch name {
	case "agent":
		prompt, ok := payload["prompt"].(string)
		options, valid := payload["options"].(map[string]any)
		if ok && valid {
			var original struct {
				Options struct{ Schema json.RawMessage }
			}
			if options["schema"] != nil {
				if err := json.Unmarshal(raw, &original); err != nil {
					return invalid(err.Error())
				}
			}
			return h.agent(prompt, options, string(original.Options.Schema))
		}
	case "workflow":
		opts := SubWorkflowOptions{Depth: h.depth + 1, Args: payload["args"]}
		switch ref := payload["ref"].(type) {
		case string:
			if ref != "" && len(ref) <= 1000 {
				opts.Name = ref
				return h.workflow(opts)
			}
		case map[string]any:
			if path, ok := ref["scriptPath"].(string); ok && len(ref) == 1 && path != "" && len(path) <= 4096 {
				opts.ScriptPath = path
				return h.workflow(opts)
			}
		}
	case "phase", "log":
		if value, ok := payload["value"].(string); ok && value != "" && len(value) <= 10000 {
			if name == "phase" {
				h.phase(value)
			} else {
				h.emit(ProgressEvent{Type: "log", RunID: h.ctx.RunID, Message: value})
			}
			return h.vm.Null()
		}
	}
	return invalid("Invalid Workflow " + name + " arguments")
}

func (h *Hooks) emit(event ProgressEvent) {
	h.ctx.Ports.ProgressEmitter.Emit(event)
}

// jsError builds a JS Error with the given name, mirroring the reference
// error classes.
func jsError(vm *js_vm.VM, name, message string) js_vm.Value {
	value := vm.NewError(message)
	nameVal := vm.NewString(name)
	vm.SetProp(value, "name", nameVal)
	vm.Free(nameVal)
	return value
}

// rejectAsync/resolveAsync settle a call on the loop goroutine via a posted
// task. Resolving inside the host call would nest reentrant WASM execution
// deep enough to overflow the native stack, so settlement is deferred to the
// drive loop's top level (matching the TS worker's macrotask delivery).
func (h *Hooks) rejectAsync(name, message string) js_vm.Value {
	promise, resolve, reject := h.vm.NewPromise()
	h.loop.pending++
	h.postReject(resolve, reject, name, message)
	return promise
}

func (h *Hooks) resolveAsync(output any) js_vm.Value {
	promise, resolve, reject := h.vm.NewPromise()
	h.loop.pending++
	h.postResolve(resolve, reject, output)
	return promise
}

// postResolve/postReject settle a pending call on the loop goroutine and
// release both deferred function handles.
func (h *Hooks) postResolve(resolve, reject js_vm.Value, output any) {
	h.loop.post(func(vm *js_vm.VM) {
		val, err := vm.FromGo(output)
		if err != nil {
			val = vm.Null()
		}
		_, _ = vm.Call(resolve, vm.Undefined(), val)
		vm.Free(val)
		vm.Free(resolve)
		vm.Free(reject)
	})
}

func (h *Hooks) postReject(resolve, reject js_vm.Value, name, message string) {
	h.loop.post(func(vm *js_vm.VM) {
		reason := jsError(vm, name, message)
		_, _ = vm.Call(reject, vm.Undefined(), reason)
		vm.Free(reason)
		vm.Free(resolve)
		vm.Free(reject)
	})
}

// agent implements the injected agent() primitive, mirroring callAgent:
// journal replay, semaphore, budget, retry-once adapter execution, journal
// append.
func (h *Hooks) agent(prompt string, opts map[string]any, schemaRaw string) js_vm.Value {
	ctx := h.ctx
	if ctx.Ctx.Err() != nil {
		return h.rejectAsync("WorkflowAbortedError", "workflow has been aborted")
	}

	ctx.Mu.Lock()
	agentID := ctx.Resources.AgentIDSeq
	ctx.Resources.AgentIDSeq++
	ctx.Mu.Unlock()
	if agentID >= MaxTotalAgents {
		return h.rejectAsync("WorkflowError", fmt.Sprintf("workflow exceeds total agent cap (%d)", MaxTotalAgents))
	}

	params, err := ParseAgentRunParams(prompt, opts)
	if err != nil {
		return h.rejectAsync("Error", err.Error())
	}
	params.SchemaRaw = schemaRaw
	if params.Schema != nil {
		if err := jsonschema.Check(params.Schema); err != nil {
			return h.rejectAsync("Error", err.Error())
		}
	}
	key := AgentCallKey(prompt, params)
	label := params.Label
	phase := params.Phase
	if phase == "" {
		ctx.Mu.Lock()
		phase = ctx.CurrentPhase
		ctx.Mu.Unlock()
	}
	done := func(result AgentRunResult) {
		h.emit(ProgressEvent{Type: "agent_done", RunID: ctx.RunID, AgentID: agentID, Label: label, Phase: phase, Result: &result})
	}

	// Journal replay: a matching completed entry short-circuits the call;
	// divergence invalidates the replay prefix and checkpoints it.
	ctx.Mu.Lock()
	if !ctx.JournalInvalidated && len(ctx.Journal) > 0 {
		entry, ok := ctx.Journal[agentID]
		if ok && entry.Key == key && entry.Result.Kind == "ok" && validateStructuredResult(entry.Result, params.Schema).Kind == "ok" {
			result := entry.Result
			ctx.Mu.Unlock()
			if result.Usage != nil {
				ctx.Resources.Budget.AddOutputTokens(result.Usage.OutputTokens)
			}
			done(result)
			return h.resolveAsync(result.Output)
		}
		// Keep the replayed prefix and the saved source when execution diverges.
		ctx.JournalInvalidated = true
		var prefix []JournalEntry
		for _, item := range ctx.Journal {
			if item.Seq < agentID {
				prefix = append(prefix, item)
			}
		}
		ctx.Mu.Unlock()
		if err := ctx.Ports.JournalStore.Replace(ctx.RunID, prefix); err != nil {
			return h.rejectAsync("Error", err.Error())
		}
	} else {
		ctx.Mu.Unlock()
	}

	if h.loop.pending >= js_vm.MaxPending {
		return h.rejectAsync("WorkflowError", "Too many pending Workflow calls")
	}
	promise, resolve, reject := h.vm.NewPromise()
	h.loop.pending++
	go h.runAgent(agentID, key, params, label, phase, resolve, reject)
	return promise
}

func (h *Hooks) runAgent(agentID int, key string, params *AgentRunParams, label, phase string, resolve, reject js_vm.Value) {
	ctx := h.ctx

	release, err := ctx.Resources.Semaphore.Acquire(ctx.Ctx)
	if err != nil {
		h.postReject(resolve, reject, "WorkflowAbortedError", "workflow has been aborted")
		return
	}
	defer release()

	agentCtx, agentCancel := context.WithCancel(ctx.Ctx)
	defer agentCancel()

	ctx.Mu.Lock()
	if ctx.Ctx.Err() != nil {
		ctx.Mu.Unlock()
		h.postReject(resolve, reject, "WorkflowAbortedError", "workflow has been aborted")
		return
	}
	if err := ctx.Resources.Budget.AssertCanSpend(); err != nil {
		ctx.Mu.Unlock()
		h.postReject(resolve, reject, "BudgetExhaustedError", err.Error())
		return
	}
	ctx.Mu.Unlock()
	if track := ctx.Ports.TrackAgent; track != nil {
		defer track(agentID, agentCancel)()
	}

	h.emit(ProgressEvent{Type: "agent_started", RunID: ctx.RunID, AgentID: agentID, Label: label, Phase: phase})

	adapter, err := ctx.Ports.AgentAdapterRegistry.Resolve(params)
	if err != nil {
		h.postReject(resolve, reject, "AdapterNotFoundError", err.Error())
		return
	}

	if journal := ctx.Ports.JournalStore; journal != nil {
		if err := journal.Start(ctx.RunID, agentID, key); err != nil {
			h.postReject(resolve, reject, "Error", err.Error())
			return
		}
	}
	result := DeadResult("unknown", "")
	for attempt := 0; attempt < 2; attempt++ {
		runResult, runErr := runAdapterSafely(adapter, params, &AgentAdapterContext{
			Host:    ctx.Host,
			Ctx:     agentCtx,
			RunID:   ctx.RunID,
			AgentID: agentID,
			OnProgress: func(update AgentProgressUpdate) {
				h.emit(ProgressEvent{
					Type: "agent_progress", RunID: ctx.RunID, AgentID: agentID, Label: label, Phase: phase,
					TokenCount: update.TokenCount, ToolCount: update.ToolCount,
				})
			},
		})
		if runErr != nil {
			if ctx.Ctx.Err() != nil {
				h.postReject(resolve, reject, "WorkflowAbortedError", "workflow has been aborted")
				return
			}
			if agentCtx.Err() != nil {
				result = SkippedResult()
			} else {
				result = DeadResult("run-agent-threw", ErrorString(runErr))
			}
		} else {
			result = validateStructuredResult(runResult, params.Schema)
		}
		if ctx.Ctx.Err() != nil {
			h.postReject(resolve, reject, "WorkflowAbortedError", "workflow has been aborted")
			return
		}
		if agentCtx.Err() != nil {
			result = SkippedResult()
		}
		if result.Kind != "dead" {
			break
		}
		detail := result.Detail
		if detail == "" {
			detail = result.Reason
		}
		ctx.Ports.Logger.Warn(fmt.Sprintf("workflow agent %d: %s", agentID, detail))
	}

	if result.Kind == "ok" && result.Usage != nil {
		ctx.Resources.Budget.AddOutputTokens(result.Usage.OutputTokens)
	}
	doneResult := result
	h.emit(ProgressEvent{Type: "agent_done", RunID: ctx.RunID, AgentID: agentID, Label: label, Phase: phase, Result: &doneResult})

	if journal := ctx.Ports.JournalStore; journal != nil {
		if err := journal.Append(ctx.RunID, JournalEntry{Key: key, Seq: agentID, Result: result}); err != nil {
			h.postReject(resolve, reject, "Error", err.Error())
			return
		}
	}
	var output any
	if result.Kind == "ok" {
		output = result.Output
	}
	h.postResolve(resolve, reject, output)
}

// runAdapterSafely converts adapter panics into errors, mirroring the
// reference try/catch around adapter.run.
func runAdapterSafely(adapter AgentAdapter, params *AgentRunParams, ctx *AgentAdapterContext) (result AgentRunResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			result = AgentRunResult{}
			err = fmt.Errorf("%v", r)
		}
	}()
	return adapter.Run(params, ctx)
}

func (h *Hooks) phase(title string) {
	ctx := h.ctx
	ctx.Mu.Lock()
	previous := ctx.CurrentPhase
	ctx.CurrentPhase = title
	ctx.Mu.Unlock()
	if previous != "" {
		h.emit(ProgressEvent{Type: "phase_done", RunID: ctx.RunID, Phase: previous})
	}
	h.emit(ProgressEvent{Type: "phase_started", RunID: ctx.RunID, Phase: title})
}

func (h *Hooks) workflow(opts SubWorkflowOptions) js_vm.Value {
	if h.depth >= 1 {
		return h.rejectAsync("WorkflowError", "workflow() nesting allows only one level")
	}
	if h.loop.pending >= js_vm.MaxPending {
		return h.rejectAsync("WorkflowError", "Too many pending Workflow calls")
	}
	promise, resolve, reject := h.vm.NewPromise()
	h.loop.pending++
	go func() {
		result, err := h.runSubWorkflow(opts)
		if err != nil {
			name := "WorkflowError"
			if IsWorkflowAborted(err) {
				name = "WorkflowAbortedError"
			}
			h.postReject(resolve, reject, name, err.Error())
			return
		}
		h.postResolve(resolve, reject, result)
	}()
	return promise
}

// validateStructuredResult mirrors validateStructuredResult.
func validateStructuredResult(result AgentRunResult, schema map[string]any) AgentRunResult {
	if schema == nil || result.Kind != "ok" {
		return result
	}
	valid, errors := jsonschema.Validate(result.Output, schema)
	if valid {
		return result
	}
	detail := ""
	for i, message := range errors {
		if i > 0 {
			detail += "; "
		}
		detail += message
	}
	return DeadResult("invalid-structured-output", detail)
}
