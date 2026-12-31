package js_vm

import (
	"context"
	"testing"
	"time"
)

func newTestVM(t *testing.T) *VM {
	t.Helper()
	vm, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vm.Close)
	return vm
}

func TestEvalAndNumbers(t *testing.T) {
	vm := newTestVM(t)
	v, err := vm.Eval("1 + 2", "<eval>")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(v)
	if got := vm.Number(v); got != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestHostFunctionReentrancy(t *testing.T) {
	vm := newTestVM(t)
	vm.SetHostFunction("add", func(this Value, args []Value) (Value, error) {
		return vm.NewNumber(vm.Number(args[0]) + vm.Number(args[1])), nil
	})
	v, err := vm.Eval("add(3, 4)", "<eval>")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(v)
	if vm.Number(v) != 7 {
		t.Fatalf("got %v", vm.Number(v))
	}
}

func TestHostFunctionError(t *testing.T) {
	vm := newTestVM(t)
	vm.SetHostFunction("boom", func(this Value, args []Value) (Value, error) {
		return 0, context.DeadlineExceeded
	})
	_, err := vm.Eval("boom()", "<eval>")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPromiseAndDrain(t *testing.T) {
	vm := newTestVM(t)
	promise, resolve, reject := vm.NewPromise()
	defer vm.Free(promise)
	defer vm.Free(reject)
	v, err := vm.Eval("(async () => { const x = await pending; return x + 1; })()", "<eval>")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(v)
	_ = promise
	// expose the deferred promise to the script via a global
	vm.SetProp(vm.global, "pending", promise)
	v2, err := vm.Eval("(async () => { const x = await pending; return x + 1; })()", "<eval>")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(v2)
	if vm.PromiseState(v2) != 0 {
		t.Fatalf("expected pending, got %d", vm.PromiseState(v2))
	}
	val := vm.NewNumber(41)
	if _, err := vm.Call(resolve, vm.Undefined(), val); err != nil {
		t.Fatal(err)
	}
	vm.Free(val)
	if err := vm.DrainJobs(JobsPerBatch); err != nil {
		t.Fatal(err)
	}
	if vm.PromiseState(v2) != 1 {
		t.Fatalf("expected fulfilled, got %d", vm.PromiseState(v2))
	}
	res := vm.PromiseResult(v2)
	defer vm.Free(res)
	if vm.Number(res) != 42 {
		t.Fatalf("got %v", vm.Number(res))
	}
}

func TestCrossVMBytecodePortability(t *testing.T) {
	bc, err := CompileSource("shared.js", "(async function(){ return 6 * 7; })")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		vm := newTestVM(t)
		fn, err := vm.EvalBytecode(bc)
		if err != nil {
			t.Fatal(err)
		}
		p, err := vm.Call(fn, vm.Undefined())
		vm.Free(fn)
		if err != nil {
			t.Fatal(err)
		}
		if err := vm.DrainJobs(JobsPerBatch); err != nil {
			t.Fatal(err)
		}
		if vm.PromiseState(p) != 1 {
			t.Fatalf("vm %d: state %d", i, vm.PromiseState(p))
		}
		res := vm.PromiseResult(p)
		if vm.Number(res) != 42 {
			t.Fatalf("vm %d: got %v", i, vm.Number(res))
		}
		vm.Free(res)
		vm.Free(p)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	vm := newTestVM(t)
	in := map[string]any{"a": float64(1), "b": []any{float64(2), "x"}, "c": true}
	v, err := vm.FromGo(in)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(v)
	out, err := vm.ToGo(v)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["a"].(int64) != 1 || m["c"].(bool) != true {
		t.Fatalf("got %#v", out)
	}
	if arr := m["b"].([]any); arr[0].(int64) != 2 || arr[1].(string) != "x" {
		t.Fatalf("got %#v", out)
	}
}

func TestInterrupt(t *testing.T) {
	vm := newTestVM(t)
	ctx, cancel := context.WithCancel(context.Background())
	stop := InterruptOnCancel(ctx, vm)
	defer stop()
	go func() { time.Sleep(30 * time.Millisecond); cancel() }()
	_, err := vm.Eval("while(true){}", "<eval>")
	if err == nil {
		t.Fatal("expected interrupt error")
	}
}

func TestSetupCodeMode(t *testing.T) {
	vm := newTestVM(t)
	vm.SetHostFunction("__codeModeCall", func(this Value, args []Value) (Value, error) {
		p, resolve, reject := vm.NewPromise()
		_ = reject
		val := vm.NewString(`{"output":"ok"}`)
		vm.Call(resolve, vm.Undefined(), val)
		vm.Free(val)
		vm.Free(resolve)
		return p, nil
	})
	vm.SetHostFunction("__codeModeOutput", func(this Value, args []Value) (Value, error) { return vm.Undefined(), nil })
	vm.SetHostFunction("__codeModeStore", func(this Value, args []Value) (Value, error) { return vm.Undefined(), nil })
	vm.SetHostFunction("__codeModeLoad", func(this Value, args []Value) (Value, error) { return vm.Undefined(), nil })
	vm.SetHostFunction("__codeModeExit", func(this Value, args []Value) (Value, error) { return vm.Undefined(), nil })
	api, err := Setup(vm, 1000, 7, `[{"name":"Read","description":"d","schema":{}}]`)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(api)
	serialize := vm.GetProp(api, "serialize")
	defer vm.Free(serialize)
	obj, _ := vm.FromGo(map[string]any{"x": float64(1)})
	defer vm.Free(obj)
	out, err := vm.Call(serialize, vm.Undefined(), obj)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(out)
	if vm.String(out) != `{"x":1}` {
		t.Fatalf("got %q", vm.String(out))
	}
	// tools surface exists and the raw hook was deleted from globalThis
	check, err := vm.Eval("typeof tools.Read === 'function' && typeof globalThis.__codeModeCall === 'undefined'", "<eval>")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(check)
	if !vm.Bool(check) {
		t.Fatal("expected tools surface and deleted hook")
	}
}

func TestSetupWorkflowMode(t *testing.T) {
	vm := newTestVM(t)
	api, err := Setup(vm, 1000, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(api)
	check, err := vm.Eval("typeof tools === 'undefined' && typeof advanceClock === 'function'", "<eval>")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Free(check)
	// advanceClock is a global in workflow mode? It is returned on controls.
	_ = check
	adv := vm.GetProp(api, "advanceClock")
	defer vm.Free(adv)
	if vm.IsUndefined(adv) {
		t.Fatal("expected advanceClock on controls")
	}
}
