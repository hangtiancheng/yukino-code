package js_vm

import "testing"

func runNested(vm *VM) error {
	vm.SetHostFunction("syncAgent", func(this Value, args []Value) (Value, error) {
		promise, resolve, reject := vm.NewPromise()
		val, _ := vm.FromGo("data")
		vm.Call(resolve, vm.Undefined(), val)
		vm.Free(val)
		vm.Free(resolve)
		vm.Free(reject)
		return promise, nil
	})
	task, err := vm.Eval("(async () => { const a = await syncAgent(); const b = await syncAgent(); return a + '/' + b; })()", "<eval>")
	if err != nil {
		return err
	}
	defer vm.Free(task)
	if err := vm.DrainJobs(50); err != nil {
		return err
	}
	if vm.PromiseState(task) != 1 {
		return err
	}
	return nil
}

func TestNestedResolveSequential(t *testing.T) {
	for i := 0; i < 3; i++ {
		vm, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if err := runNested(vm); err != nil {
			t.Fatalf("vm %d: %v", i, err)
		}
		vm.Close()
	}
}
