package js_vm

import "testing"

func TestNestedResolve(t *testing.T) {
	vm := newTestVM(t)
	vm.SetHostFunction("syncAgent", func(this Value, args []Value) (Value, error) {
		promise, resolve, reject := vm.NewPromise()
		val, err := vm.FromGo("data")
		if err != nil {
			return 0, err
		}
		if _, err := vm.Call(resolve, vm.Undefined(), val); err != nil {
			vm.Free(val)
			return 0, err
		}
		vm.Free(val)
		vm.Free(resolve)
		vm.Free(reject)
		return promise, nil
	})
	task, err := vm.Eval("(async () => { const a = await syncAgent(); const b = await syncAgent(); return a + '/' + b; })()", "<eval>")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(task)
	if err := vm.DrainJobs(50); err != nil {
		t.Fatal(err)
	}
	if vm.PromiseState(task) != 1 {
		t.Fatalf("state %d", vm.PromiseState(task))
	}
	res := vm.PromiseResult(task)
	defer vm.Free(res)
	if vm.String(res) != "data/data" {
		t.Fatalf("got %q", vm.String(res))
	}
}
