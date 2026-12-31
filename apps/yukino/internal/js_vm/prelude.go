package js_vm

import (
	_ "embed"
	"encoding/json"
	"errors"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

//go:generate node ../../scripts/sync-code-mode.ts
//go:embed prelude.js
var prelude string

//go:embed workflow.js
var workflowPrelude string

//go:embed workflow_bridge.js
var workflowBridge string

var (
	preludeBytecode  = sync.OnceValues(func() ([]byte, error) { return CompileSource("code-mode.js", prelude) })
	workflowBytecode = sync.OnceValues(func() ([]byte, error) { return CompileSource("workflow.js", workflowPrelude) })
	bridgeBytecode   = sync.OnceValues(func() ([]byte, error) { return CompileSource("workflow-bridge.js", workflowBridge) })
)

func evalCached(vm *VM, cache func() ([]byte, error)) (Value, error) {
	bc, err := cache()
	if err != nil {
		return 0, err
	}
	return vm.EvalBytecode(bc)
}

// Setup runs the CodeMode prelude and returns the controls object exposing
// advanceClock and serialize. An empty declarations string selects workflow
// mode (sandbox only, no tool surface).
func Setup(vm *VM, startedAt int64, seed uint32, declarations string) (Value, error) {
	setup, err := evalCached(vm, preludeBytecode)
	if err != nil {
		return 0, err
	}
	defer vm.Free(setup)
	config := vm.NewObject()
	defer vm.Free(config)
	tj := vm.NewString(declarations)
	vm.SetProp(config, "toolsJson", tj)
	vm.Free(tj)
	workflow := vm.falseVal
	if declarations == "" {
		workflow = vm.trueVal
	}
	vm.SetProp(config, "workflow", workflow)
	st := vm.NewNumber(float64(startedAt))
	vm.SetProp(config, "startedAt", st)
	vm.Free(st)
	sd := vm.NewNumber(float64(seed))
	vm.SetProp(config, "seed", sd)
	vm.Free(sd)
	return vm.Call(setup, vm.Undefined(), config)
}

// ValidateJSON checks the data that crosses the VM boundary after serialization.
func ValidateJSON(data []byte, limit int, workflow bool) error {
	if len(data) > limit && (workflow || utils.UTF16Len(string(data)) > limit) {
		return errors.New("VM JSON size limit exceeded")
	}
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return err
	}
	remaining := MaxNodes
	var visit func(any, int) bool
	visit = func(v any, depth int) bool {
		remaining--
		if depth > MaxDepth || remaining < 0 {
			return false
		}
		switch x := v.(type) {
		case []any:
			for _, child := range x {
				if !visit(child, depth+1) {
					return false
				}
			}
		case map[string]any:
			for k, child := range x {
				if workflow && (k == "constructor" || k == "__proto__" || k == "prototype") {
					return false
				}
				if !visit(child, depth+1) {
					return false
				}
			}
		}
		return true
	}
	if !visit(root, 0) {
		return errors.New("invalid or oversized VM JSON structure")
	}
	return nil
}

// ExecuteWorkflow wires the workflow prelude and bridge around a compiled
// script body. invoke dispatches agent/workflow/phase/log calls; spent reports
// cumulative budget. It returns the top-level script promise.
func ExecuteWorkflow(vm *VM, startedAt int64, config []byte, body Value, invoke func(name, encoded string) Value, spent func() int) (Value, error) {
	controls, err := Setup(vm, startedAt, 0, "")
	if err != nil {
		return 0, err
	}
	defer vm.Free(controls)
	setup, err := evalCached(vm, workflowBytecode)
	if err != nil {
		return 0, err
	}
	defer vm.Free(setup)
	bridge, err := evalCached(vm, bridgeBytecode)
	if err != nil {
		return 0, err
	}
	defer vm.Free(bridge)

	invokeFn := vm.NewHostFunction("__workflowInvoke", func(this Value, args []Value) (Value, error) {
		return invoke(vm.String(args[0]), vm.String(args[1])), nil
	})
	defer vm.Free(invokeFn)
	spentFn := vm.NewHostFunction("__workflowSpent", func(this Value, args []Value) (Value, error) {
		return vm.NewNumber(float64(spent())), nil
	})
	defer vm.Free(spentFn)
	configStr := vm.NewString(string(config))
	defer vm.Free(configStr)

	return vm.Call(bridge, vm.Undefined(), setup, configStr, controls, body, invokeFn, spentFn)
}
