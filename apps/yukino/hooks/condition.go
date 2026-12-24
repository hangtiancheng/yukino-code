package hooks

import (
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
)

type condition struct {
	bytecode []byte
	err      error
}

func compileCondition(expression string) *condition {
	bytecode, err := js_vm.CompileSource(
		"hook-condition.js",
		`(function (event, tool, filePath, message, args) { "use strict"; return (`+expression+`); })`,
	)
	return &condition{bytecode, err}
}

func (c *condition) evaluate(ctx HookContext, options HookRuntimeOptions) (bool, error) {
	if c.err != nil {
		return false, c.err
	}
	abort, cancel := options.withTimeout()
	defer cancel()
	vm, err := js_vm.New()
	if err != nil {
		return false, err
	}
	defer vm.Close()
	stop := js_vm.InterruptOnCancel(abort, vm)
	defer stop()
	fn, err := vm.EvalBytecode(c.bytecode)
	if err != nil {
		return false, err
	}
	defer vm.Free(fn)
	args := ctx.Args
	if args == nil {
		args = map[string]any{}
	}
	event := vm.NewString(string(ctx.Event))
	defer vm.Free(event)
	tool := vm.NewString(ctx.ToolName)
	defer vm.Free(tool)
	filePath := vm.NewString(ctx.FilePath)
	defer vm.Free(filePath)
	message := vm.NewString(ctx.Message)
	defer vm.Free(message)
	argsVal, err := vm.FromGo(args)
	if err != nil {
		return false, err
	}
	defer vm.Free(argsVal)
	result, err := vm.Call(fn, vm.Undefined(), event, tool, filePath, message, argsVal)
	if err != nil {
		return false, err
	}
	defer vm.Free(result)
	if abort.Err() != nil {
		return false, abort.Err()
	}
	return vm.Bool(result), nil
}
