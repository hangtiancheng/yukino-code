package workflow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
)

// RunWorkflowOptions starts one workflow execution.
type RunWorkflowOptions struct {
	StartedAt      int64
	Script         string
	Args           any
	RunID          string
	WorkflowName   string
	Ports          WorkflowPorts
	Host           *HostHandle
	Signal         context.Context
	Cwd            string
	BudgetTotal    *int
	MaxConcurrency *int
	Resume         bool
}

var rootLane, childLane = make(js_vm.Lane, 1), make(js_vm.Lane, 1)

// scriptLoop owns one QuickJS VM and serializes all access to it through
// posted tasks. QuickJS does not drain microtasks implicitly, so the loop
// pumps pending jobs after every resolve/reject to advance the script.
type scriptLoop struct {
	pending int
	vm      *js_vm.VM
	tasks   chan func(vm *js_vm.VM)
}

func newScriptLoop(vm *js_vm.VM) *scriptLoop {
	return &scriptLoop{vm: vm, tasks: make(chan func(vm *js_vm.VM), js_vm.MaxPending)}
}

func (l *scriptLoop) post(task func(vm *js_vm.VM)) {
	l.tasks <- task
}

// RunWorkflow executes a workflow script to completion, mirroring
// runWorkflow: abort propagation, journal load for resume, run_started /
// phase_done / run_done progress events, and killed/failed classification.
func RunWorkflow(opts RunWorkflowOptions) WorkflowRunResult {
	if opts.StartedAt == 0 {
		opts.StartedAt = nowMillis()
	}
	if opts.Signal == nil {
		opts.Signal = context.Background()
	}
	controllerCtx, controllerCancel := context.WithTimeout(opts.Signal, js_vm.Timeout)
	defer controllerCancel()
	var engineCtx *EngineContext
	var result WorkflowRunResult

	func() {
		if err := rootLane.Acquire(controllerCtx); err != nil {
			result = WorkflowRunResult{Status: "killed"}
			return
		}
		defer rootLane.Release()
		parsed, err := ParseScript(opts.Script)
		if err != nil {
			result = WorkflowRunResult{Status: "failed", Error: ErrorString(err)}
			controllerCancel()
			return
		}
		defer parsed.Close()
		var journal []JournalEntry
		if opts.Resume {
			if opts.Ports.JournalStore == nil {
				result = WorkflowRunResult{Status: "failed", Error: "Workflow resume requires a persistent session"}
				return
			}
			journal, err = opts.Ports.JournalStore.Read(opts.RunID)
			if err != nil {
				result = WorkflowRunResult{Status: "failed", Error: ErrorString(err)}
				controllerCancel()
				return
			}
		}
		workflowName := opts.WorkflowName
		if workflowName == "" {
			if parsed.Meta != nil && parsed.Meta.Name != "" {
				workflowName = parsed.Meta.Name
			} else {
				workflowName = "workflow"
			}
		}
		engineCtx = CreateEngineContext(EngineContextOptions{
			Ports:          opts.Ports,
			Host:           opts.Host,
			Ctx:            controllerCtx,
			RunID:          opts.RunID,
			WorkflowName:   workflowName,
			Cwd:            opts.Cwd,
			BudgetTotal:    opts.BudgetTotal,
			MaxConcurrency: opts.MaxConcurrency,
			Journal:        journal,
		})
		opts.Ports.ProgressEmitter.Emit(ProgressEvent{
			Type: "run_started", RunID: opts.RunID, WorkflowName: workflowName, Meta: parsed.Meta,
		})
		if controllerCtx.Err() != nil {
			result = WorkflowRunResult{Status: "killed"}
			return
		}

		stop := js_vm.InterruptOnCancel(controllerCtx, parsed.VM())
		defer stop()
		loop := newScriptLoop(parsed.VM())
		runSubWorkflow := func(sub SubWorkflowOptions) (any, error) {
			return runSubScript(engineCtx, opts, sub)
		}
		hooks := makeHooks(engineCtx, loop, runSubWorkflow, 0)
		topValue, err := parsed.Execute(hooks, opts.Args, opts.StartedAt)
		if err != nil {
			result = WorkflowRunResult{Status: "failed", Error: ErrorString(err)}
			controllerCancel()
			return
		}
		defer parsed.VM().Free(topValue)
		result = loop.drive(topValue, engineCtx.Ctx)
	}()

	if opts.Signal.Err() != nil {
		result = WorkflowRunResult{Status: "killed"}
	} else if errors.Is(controllerCtx.Err(), context.DeadlineExceeded) {
		result = WorkflowRunResult{Status: "failed", Error: "Workflow deadline exceeded"}
	}
	if engineCtx != nil {
		engineCtx.Mu.Lock()
		currentPhase := engineCtx.CurrentPhase
		engineCtx.Mu.Unlock()
		if currentPhase != "" {
			opts.Ports.ProgressEmitter.Emit(ProgressEvent{Type: "phase_done", RunID: opts.RunID, Phase: currentPhase})
		}
	}
	opts.Ports.ProgressEmitter.Emit(ProgressEvent{
		Type: "run_done", RunID: opts.RunID,
		Status: result.Status, ReturnValue: result.ReturnValue, Error: result.Error,
	})
	return result
}

// Each pending call posts exactly one task. A full batch still fits in the
// channel if the VM is interrupted before it can drain the results.
func (l *scriptLoop) drive(topValue js_vm.Value, ctx context.Context) (result WorkflowRunResult) {
	vm := l.vm
	defer func() {
		if p := recover(); p != nil {
			if ctx.Err() != nil {
				result = WorkflowRunResult{Status: "killed"}
			} else {
				result = WorkflowRunResult{Status: "failed", Error: fmt.Sprintf("%v", p)}
			}
		}
	}()
	if !vm.IsPromise(topValue) {
		return WorkflowRunResult{Status: "failed", Error: "expected workflow promise"}
	}
	if err := vm.DrainJobs(js_vm.JobsPerBatch); err != nil {
		return WorkflowRunResult{Status: "failed", Error: err.Error()}
	}
	for l.pending > 0 {
		select {
		case task := <-l.tasks:
			l.pending--
			task(vm)
			if err := vm.DrainJobs(js_vm.JobsPerBatch); err != nil {
				return WorkflowRunResult{Status: "failed", Error: err.Error()}
			}
		case <-ctx.Done():
			return WorkflowRunResult{Status: "killed"}
		}
	}
	switch vm.PromiseState(topValue) {
	case 1:
		value := vm.PromiseResult(topValue)
		defer vm.Free(value)
		converted, err := vm.ToGo(value)
		if err != nil {
			return WorkflowRunResult{Status: "failed", Error: err.Error()}
		}
		return WorkflowRunResult{Status: "completed", ReturnValue: converted}
	case 2:
		reason := vm.PromiseResult(topValue)
		defer vm.Free(reason)
		if IsWorkflowAbortedValue(vm, reason) || ctx.Err() != nil {
			return WorkflowRunResult{Status: "killed"}
		}
		return WorkflowRunResult{Status: "failed", Error: ExportErrorMessage(vm, reason)}
	default:
		return WorkflowRunResult{Status: "failed", Error: "workflow is waiting on an unresolved promise"}
	}
}

// IsWorkflowAbortedValue reports whether a JS rejection reason is a
// WorkflowAbortedError.
func IsWorkflowAbortedValue(vm *js_vm.VM, value js_vm.Value) bool {
	if value == 0 || vm.IsUndefined(value) || vm.IsNull(value) {
		return false
	}
	name := vm.GetProp(value, "name")
	defer vm.Free(name)
	if vm.IsUndefined(name) || vm.IsNull(name) {
		return false
	}
	return vm.String(name) == "WorkflowAbortedError"
}

// runSubScript executes a workflow() composition on its own VM while sharing
// the parent engine context, mirroring the runSubWorkflow closure.
func runSubScript(engineCtx *EngineContext, opts RunWorkflowOptions, sub SubWorkflowOptions) (any, error) {
	if err := childLane.Acquire(engineCtx.Ctx); err != nil {
		return nil, NewWorkflowAbortedError()
	}
	defer childLane.Release()
	var source string
	if sub.Name != "" {
		_, content, ok := ResolveNamedWorkflow(filepath.Join(opts.Cwd, WorkflowDirName), sub.Name)
		if !ok {
			return nil, NewWorkflowError(fmt.Sprintf("Sub-workflow %q not found", sub.Name))
		}
		source = content
	} else {
		var err error
		source, err = resolveScript(opts.Cwd, sub.ScriptPath)
		if err != nil {
			return nil, err
		}
	}
	parsed, err := ParseScript(source)
	if err != nil {
		return nil, err
	}
	defer parsed.Close()
	stop := js_vm.InterruptOnCancel(engineCtx.Ctx, parsed.VM())
	defer stop()
	loop := newScriptLoop(parsed.VM())
	runNested := func(nested SubWorkflowOptions) (any, error) {
		return runSubScript(engineCtx, opts, nested)
	}
	hooks := makeHooks(engineCtx, loop, runNested, sub.Depth)
	topValue, err := parsed.Execute(hooks, sub.Args, opts.StartedAt)
	if err != nil {
		return nil, err
	}
	defer parsed.VM().Free(topValue)
	result := loop.drive(topValue, engineCtx.Ctx)
	switch result.Status {
	case "completed":
		return result.ReturnValue, nil
	case "killed":
		return nil, NewWorkflowAbortedError()
	default:
		return nil, errors.New(result.Error)
	}
}
