package js_vm

import (
	"fmt"
	"sync"
)

// CompileBody compiles a single async function body to portable QuickJS
// bytecode. The wrapper forces function context (top-level return/await are
// valid); syntax errors surface from the compile-only pass.
func CompileBody(vm *VM, name, body string) ([]byte, error) {
	wrapper := "(async function(){\"use strict\";\n" + body + "\n})"
	return vm.Compile(wrapper, name)
}

var (
	compileMu sync.Mutex
	compileVM *VM
)

// CompileSource compiles arbitrary source to bytecode using a shared
// compile-only VM. QuickJS bytecode is portable across VM instances of the
// same engine, so callers cache the result and EvalBytecode it per run.
func CompileSource(name, source string) ([]byte, error) {
	compileMu.Lock()
	defer compileMu.Unlock()
	if compileVM == nil {
		vm, err := New()
		if err != nil {
			return nil, err
		}
		compileVM = vm
	}
	bc, err := compileVM.Compile(source, name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return bc, nil
}
