package js_vm

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// quickjs.wasm is the quickjs-wasi 3.6.2 module (QuickJS-NG 0.17.0, MIT,
// github.com/vercel-labs/quickjs-wasi) shared with the TypeScript runtime.
//
//go:embed quickjs.wasm
var quickjsWasm []byte

const (
	memoryLimit     = 256 << 20
	stackLimit      = 256 << 10
	wasmMemoryPages = 8192
	// Intrinsics.ALL & ~WEAK_REF & ~PERFORMANCE, matching the TS worker.
	intrinsicsMask = 0xFFFFF9FF
)

// Value is a pointer to a refcounted JSValue box in the VM's linear memory.
// Owned values must be released with Free; singleton accessors (Undefined,
// Null, Global) return cached boxes that must not be freed. Arguments passed
// to a HostFunc are borrowed from the C trampoline and must not be freed.
type Value uint32

// HostFunc implements a guest-callable host function. Returning an error
// throws it into the guest as a JS Error; the returned Value is duplicated by
// the trampoline, so the callback retains ownership of it.
type HostFunc func(this Value, args []Value) (Value, error)

type VM struct {
	name      string
	mod       api.Module
	ctx       context.Context
	callbacks map[string]HostFunc
	handler   func() bool
	flag      atomic.Bool
	closed    bool

	undef, null, trueVal, falseVal, global Value
	fn                                     map[string]api.Function
}

var (
	vmRegistry sync.Map
	vmSeq      atomic.Uint64
	engineOnce sync.Once
	engineRT   wazero.Runtime
	engineMod  wazero.CompiledModule
	engineErr  error
)

func engine() (wazero.Runtime, wazero.CompiledModule, error) {
	engineOnce.Do(func() {
		ctx := context.Background()
		r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(wasmMemoryPages))
		wasi_snapshot_preview1.MustInstantiate(ctx, r)
		env := r.NewHostModuleBuilder("env")
		env.NewFunctionBuilder().WithFunc(hostCall).Export("host_call")
		env.NewFunctionBuilder().WithFunc(hostInterrupt).Export("host_interrupt")
		env.NewFunctionBuilder().WithFunc(hostTimezone).Export("host_get_timezone_offset")
		env.NewFunctionBuilder().WithFunc(hostRejection).Export("host_promise_rejection")
		env.NewFunctionBuilder().WithFunc(hostNormalize).Export("host_module_normalize")
		env.NewFunctionBuilder().WithFunc(hostLoad).Export("host_module_load")
		if _, err := env.Instantiate(ctx); err != nil {
			engineErr = err
			return
		}
		engineMod, engineErr = r.CompileModule(ctx, quickjsWasm)
		engineRT = r
	})
	return engineRT, engineMod, engineErr
}

func lookupVM(mod api.Module) *VM {
	v, ok := vmRegistry.Load(mod.Name())
	if !ok {
		return nil
	}
	return v.(*VM)
}

func hostCall(ctx context.Context, mod api.Module, namePtr, nameLen, thisPtr, argc, argvPtr uint32) uint32 {
	vm := lookupVM(mod)
	if vm == nil {
		return 0
	}
	nameBytes, ok := mod.Memory().Read(namePtr, nameLen)
	if !ok {
		return 0
	}
	cb, ok := vm.callbacks[string(nameBytes)]
	if !ok {
		vm.throwString(fmt.Sprintf("Host callback %q is not registered", string(nameBytes)))
		return 0
	}
	args := make([]Value, argc)
	for i := uint32(0); i < argc; i++ {
		p, ok := mod.Memory().ReadUint32Le(argvPtr + i*4)
		if !ok {
			vm.throwString("invalid host call arguments")
			return 0
		}
		args[i] = Value(p)
	}
	result, err := cb(Value(thisPtr), args)
	if err != nil {
		vm.throwString(err.Error())
		return 0
	}
	dup := vm.rawDup(result)
	if !vm.isSingleton(result) {
		vm.rawFree(result)
	}
	return dup
}

func (vm *VM) isSingleton(v Value) bool {
	return v == vm.undef || v == vm.null || v == vm.trueVal || v == vm.falseVal || v == vm.global
}

func hostInterrupt(ctx context.Context, mod api.Module) uint32 {
	vm := lookupVM(mod)
	if vm == nil {
		return 0
	}
	if vm.flag.Swap(false) {
		return 1
	}
	if vm.handler != nil && vm.handler() {
		return 1
	}
	return 0
}

// Timezone is fixed to UTC, matching the TS worker (timezoneOffset: 0).
func hostTimezone(hi, lo uint32) uint32 { return 0 }

func hostRejection(ctx context.Context, mod api.Module, promisePtr, reasonPtr, isHandled uint32) {
	vm := lookupVM(mod)
	if vm == nil {
		return
	}
	vm.rawFree(Value(promisePtr))
	vm.rawFree(Value(reasonPtr))
}

func hostNormalize(basePtr, namePtr uint32) uint32 { return 0 }
func hostLoad(namePtr, outLenPtr uint32) uint32    { return 0 }

// New instantiates a fresh QuickJS VM from the shared compiled module.
// Compilation happens once per process; instantiation is sub-millisecond.
func New() (*VM, error) {
	r, compiled, err := engine()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	name := fmt.Sprintf("qjs-%d", vmSeq.Add(1))
	mod, err := r.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithName(name))
	if err != nil {
		return nil, err
	}
	vm := &VM{name: name, mod: mod, ctx: ctx, callbacks: map[string]HostFunc{}, fn: map[string]api.Function{}}
	vmRegistry.Store(name, vm)
	for _, export := range []string{
		"_initialize", "qjs_init2", "qjs_set_memory_limit", "qjs_set_max_stack_size",
		"qjs_set_interrupt_handler", "qjs_eval", "qjs_compile", "qjs_eval_bytecode",
		"qjs_new_string", "qjs_new_number", "qjs_new_object", "qjs_new_array", "qjs_new_error",
		"qjs_get_undefined", "qjs_get_null", "qjs_get_true", "qjs_get_false", "qjs_get_global",
		"qjs_get_string", "qjs_free_cstring", "qjs_get_float64", "qjs_get_bool", "qjs_typeof",
		"qjs_is_exception", "qjs_is_undefined", "qjs_is_null", "qjs_is_promise",
		"qjs_get_prop_string", "qjs_set_prop_string", "qjs_call", "qjs_new_host_function",
		"qjs_new_promise", "qjs_promise_state", "qjs_promise_result",
		"qjs_is_job_pending", "qjs_execute_pending_job", "qjs_get_exception", "qjs_throw",
		"qjs_dup_value", "qjs_free_value", "wasm_malloc", "wasm_free",
	} {
		vm.fn[export] = mod.ExportedFunction(export)
	}
	vm.call("_initialize")
	if vm.call("qjs_init2", intrinsicsMask) != 0 {
		vm.Close()
		return nil, errors.New("failed to initialize QuickJS runtime")
	}
	vm.call("qjs_set_memory_limit", memoryLimit)
	vm.call("qjs_set_max_stack_size", stackLimit)
	vm.call("qjs_set_interrupt_handler", 1)
	vm.undef = Value(vm.call("qjs_get_undefined"))
	vm.null = Value(vm.call("qjs_get_null"))
	vm.trueVal = Value(vm.call("qjs_get_true"))
	vm.falseVal = Value(vm.call("qjs_get_false"))
	vm.global = Value(vm.call("qjs_get_global"))
	return vm, nil
}

func (vm *VM) Close() {
	if vm.closed {
		return
	}
	vm.closed = true
	vmRegistry.Delete(vm.name)
	vm.mod.Close(vm.ctx)
}

func (vm *VM) call(name string, args ...uint64) uint32 {
	res, err := vm.fn[name].Call(vm.ctx, args...)
	if err != nil {
		panic(fmt.Sprintf("quickjs %s: %v", name, err))
	}
	if len(res) == 0 {
		return 0
	}
	return uint32(res[0])
}

func (vm *VM) callF64(name string, args ...uint64) float64 {
	res, err := vm.fn[name].Call(vm.ctx, args...)
	if err != nil {
		panic(fmt.Sprintf("quickjs %s: %v", name, err))
	}
	return api.DecodeF64(res[0])
}

func (vm *VM) rawDup(v Value) uint32    { return vm.call("qjs_dup_value", uint64(v)) }
func (vm *VM) rawFree(v Value)          { vm.call("qjs_free_value", uint64(v)) }
func (vm *VM) Free(v Value)             { vm.rawFree(v) }
func (vm *VM) Dup(v Value) Value        { return Value(vm.rawDup(v)) }
func (vm *VM) Undefined() Value         { return vm.undef }
func (vm *VM) Null() Value              { return vm.null }
func (vm *VM) Global() Value            { return vm.global }
func (vm *VM) IsUndefined(v Value) bool { return vm.call("qjs_is_undefined", uint64(v)) != 0 }
func (vm *VM) IsNull(v Value) bool      { return vm.call("qjs_is_null", uint64(v)) != 0 }
func (vm *VM) IsPromise(v Value) bool   { return vm.call("qjs_is_promise", uint64(v)) != 0 }

func (vm *VM) writeString(s string) (uint32, uint32) {
	b := []byte(s)
	ptr := vm.call("wasm_malloc", uint64(len(b)+1))
	if ptr == 0 {
		panic("quickjs: wasm_malloc failed")
	}
	vm.mod.Memory().Write(ptr, append(b, 0))
	return ptr, uint32(len(b))
}

func (vm *VM) readCString(ptr uint32) string {
	mem := vm.mod.Memory()
	var out []byte
	for i := ptr; ; i++ {
		b, ok := mem.ReadByte(i)
		if !ok || b == 0 {
			break
		}
		out = append(out, b)
	}
	return string(out)
}

func (vm *VM) NewString(s string) Value {
	ptr, n := vm.writeString(s)
	v := Value(vm.call("qjs_new_string", uint64(ptr), uint64(n)))
	vm.call("wasm_free", uint64(ptr))
	return v
}

func (vm *VM) NewNumber(f float64) Value {
	return Value(vm.call("qjs_new_number", api.EncodeF64(f)))
}
func (vm *VM) NewObject() Value { return Value(vm.call("qjs_new_object")) }
func (vm *VM) NewArray() Value  { return Value(vm.call("qjs_new_array")) }

func (vm *VM) NewError(message string) Value {
	v := Value(vm.call("qjs_new_error"))
	msg := vm.NewString(message)
	vm.SetProp(v, "message", msg)
	vm.Free(msg)
	return v
}

func (vm *VM) String(v Value) string {
	cp := vm.call("qjs_get_string", uint64(v))
	s := vm.readCString(cp)
	vm.call("qjs_free_cstring", uint64(cp))
	return s
}

func (vm *VM) Number(v Value) float64 { return vm.callF64("qjs_get_float64", uint64(v)) }
func (vm *VM) Bool(v Value) bool      { return vm.call("qjs_get_bool", uint64(v)) != 0 }

func (vm *VM) GetProp(obj Value, key string) Value {
	np, _ := vm.writeString(key)
	v := Value(vm.call("qjs_get_prop_string", uint64(obj), uint64(np)))
	vm.call("wasm_free", uint64(np))
	return v
}

func (vm *VM) SetProp(obj Value, key string, val Value) {
	np, _ := vm.writeString(key)
	vm.call("qjs_set_prop_string", uint64(obj), uint64(np), uint64(val))
	vm.call("wasm_free", uint64(np))
}

func (vm *VM) exception() error {
	e := Value(vm.call("qjs_get_exception"))
	msg := vm.String(e)
	vm.Free(e)
	if msg == "" {
		msg = "unknown JS exception"
	}
	return errors.New(msg)
}

func (vm *VM) throwString(message string) {
	e := vm.NewError(message)
	vm.call("qjs_throw", uint64(e))
	vm.Free(e)
}

// ThrowError throws a JS Error into the guest from within a HostFunc.
func (vm *VM) ThrowError(message string) { vm.throwString(message) }

func (vm *VM) evalPtr(ptr Value) (Value, error) {
	if vm.call("qjs_is_exception", uint64(ptr)) != 0 {
		vm.Free(ptr)
		return 0, vm.exception()
	}
	return ptr, nil
}

func (vm *VM) Eval(code, filename string) (Value, error) {
	cp, cn := vm.writeString(code)
	fp, _ := vm.writeString(filename)
	ptr := Value(vm.call("qjs_eval", uint64(cp), uint64(cn), uint64(fp), 0))
	vm.call("wasm_free", uint64(cp))
	vm.call("wasm_free", uint64(fp))
	return vm.evalPtr(ptr)
}

func (vm *VM) Compile(code, filename string) ([]byte, error) {
	cp, cn := vm.writeString(code)
	fp, _ := vm.writeString(filename)
	outLen := vm.call("wasm_malloc", 4)
	buf := vm.call("qjs_compile", uint64(cp), uint64(cn), uint64(fp), 0, 0, uint64(outLen))
	vm.call("wasm_free", uint64(cp))
	vm.call("wasm_free", uint64(fp))
	if buf == 0 {
		vm.call("wasm_free", uint64(outLen))
		return nil, vm.exception()
	}
	n, _ := vm.mod.Memory().ReadUint32Le(outLen)
	vm.call("wasm_free", uint64(outLen))
	view, _ := vm.mod.Memory().Read(buf, n)
	bc := append([]byte{}, view...)
	vm.call("wasm_free", uint64(buf))
	return bc, nil
}

func (vm *VM) EvalBytecode(bc []byte) (Value, error) {
	ptr := vm.call("wasm_malloc", uint64(len(bc)))
	vm.mod.Memory().Write(ptr, bc)
	v := Value(vm.call("qjs_eval_bytecode", uint64(ptr), uint64(len(bc))))
	vm.call("wasm_free", uint64(ptr))
	return vm.evalPtr(v)
}

func (vm *VM) Call(fn, this Value, args ...Value) (Value, error) {
	var argvPtr uint32
	if len(args) > 0 {
		argvPtr = vm.call("wasm_malloc", uint64(len(args)*4))
		for i, a := range args {
			vm.mod.Memory().WriteUint32Le(argvPtr+uint32(i)*4, uint32(a))
		}
	}
	ptr := Value(vm.call("qjs_call", uint64(fn), uint64(this), uint64(len(args)), uint64(argvPtr)))
	if argvPtr != 0 {
		vm.call("wasm_free", uint64(argvPtr))
	}
	return vm.evalPtr(ptr)
}

func (vm *VM) NewHostFunction(name string, fn HostFunc) Value {
	vm.callbacks[name] = fn
	np, nl := vm.writeString(name)
	v := Value(vm.call("qjs_new_host_function", uint64(np), uint64(nl), 0))
	vm.call("wasm_free", uint64(np))
	return v
}

// SetHostFunction registers fn as a global host function.
func (vm *VM) SetHostFunction(name string, fn HostFunc) {
	v := vm.NewHostFunction(name, fn)
	vm.SetProp(vm.global, name, v)
	vm.Free(v)
}

func (vm *VM) NewPromise() (promise, resolve, reject Value) {
	rp := vm.call("wasm_malloc", 4)
	jp := vm.call("wasm_malloc", 4)
	promise = Value(vm.call("qjs_new_promise", uint64(rp), uint64(jp)))
	r, _ := vm.mod.Memory().ReadUint32Le(rp)
	j, _ := vm.mod.Memory().ReadUint32Le(jp)
	vm.call("wasm_free", uint64(rp))
	vm.call("wasm_free", uint64(jp))
	return promise, Value(r), Value(j)
}

func (vm *VM) PromiseState(v Value) int    { return int(vm.call("qjs_promise_state", uint64(v))) }
func (vm *VM) PromiseResult(v Value) Value { return Value(vm.call("qjs_promise_result", uint64(v))) }

func (vm *VM) IsJobPending() bool { return vm.call("qjs_is_job_pending") != 0 }

func (vm *VM) ExecuteJob() error {
	if int32(vm.call("qjs_execute_pending_job")) < 0 {
		return vm.exception()
	}
	return nil
}

// DrainJobs pumps up to max pending microtasks, mirroring the TS worker's
// bounded job batch. QuickJS requires explicit pumping at each host boundary.
func (vm *VM) DrainJobs(max int) error {
	for i := 0; i < max && vm.IsJobPending(); i++ {
		if err := vm.ExecuteJob(); err != nil {
			return err
		}
	}
	return nil
}

// Interrupt forces the interrupt handler to fire once, unwinding running JS.
func (vm *VM) Interrupt() { vm.flag.Store(true) }

// SetInterruptHandler installs a polled cancellation predicate.
func (vm *VM) SetInterruptHandler(fn func() bool) { vm.handler = fn }

func (vm *VM) jsonFn() Value {
	jsonObj := vm.GetProp(vm.global, "JSON")
	return jsonObj
}

// JSONStringify serializes a guest value. ok is false for undefined.
func (vm *VM) JSONStringify(v Value) (string, bool, error) {
	jsonObj := vm.GetProp(vm.global, "JSON")
	defer vm.Free(jsonObj)
	fn := vm.GetProp(jsonObj, "stringify")
	defer vm.Free(fn)
	out, err := vm.Call(fn, jsonObj, v)
	if err != nil {
		return "", false, err
	}
	defer vm.Free(out)
	if vm.IsUndefined(out) {
		return "", false, nil
	}
	return vm.String(out), true, nil
}

// FromGo converts a Go value to a guest value via JSON (data-only boundary).
func (vm *VM) FromGo(value any) (Value, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return 0, err
	}
	jsonObj := vm.GetProp(vm.global, "JSON")
	defer vm.Free(jsonObj)
	fn := vm.GetProp(jsonObj, "parse")
	defer vm.Free(fn)
	s := vm.NewString(string(raw))
	defer vm.Free(s)
	return vm.Call(fn, jsonObj, s)
}

// ToGo converts a guest value to Go via JSON, matching the TS serialize/parse
// boundary. Integer-valued numbers become int64 (preserving the prior engine's
// export contract); fractional numbers stay float64.
func (vm *VM) ToGo(v Value) (any, error) {
	text, ok, err := vm.JSONStringify(v)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return normalizeNumbers(out), nil
}

func normalizeNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		f, _ := x.Float64()
		return f
	case map[string]any:
		for k, val := range x {
			x[k] = normalizeNumbers(val)
		}
		return x
	case []any:
		for i, val := range x {
			x[i] = normalizeNumbers(val)
		}
		return x
	}
	return v
}
