package code_mode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tool_result"
)

const maxOutput = 16 << 20

type run struct {
	operations []conversation.Message
	host       Host
	journal
	store             map[string]json.RawMessage
	blocks            []map[string]any
	size              int
	issued, delivered int
	calls             []Call
	resolves          []js_vm.Value
	rejects           []js_vm.Value
	exited            bool
}

func (r *run) execute(ctx context.Context, code, declarations string, now int64, seed uint32) (err error) {
	vm, err := js_vm.New()
	if err != nil {
		return err
	}
	defer vm.Close()
	stop := js_vm.InterruptOnCancel(ctx, vm)
	defer stop()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("Code Mode: %v", p)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		} else if r.exited {
			err = nil
		}
	}()
	r.bind(vm)
	api, err := js_vm.Setup(vm, now, seed, declarations)
	if err != nil {
		return err
	}
	defer vm.Free(api)
	advance := vm.GetProp(api, "advanceClock")
	defer vm.Free(advance)
	serialize := vm.GetProp(api, "serialize")
	defer vm.Free(serialize)
	bytecode, err := js_vm.CompileBody(vm, "code-mode.js", code)
	if err != nil {
		return err
	}
	fn, err := vm.EvalBytecode(bytecode)
	if err != nil {
		return err
	}
	defer vm.Free(fn)
	promise, err := vm.Call(fn, vm.Undefined())
	if err != nil {
		return err
	}
	defer vm.Free(promise)
	if !vm.IsPromise(promise) {
		return errors.New("expected an async script body")
	}
	if err := vm.DrainJobs(js_vm.JobsPerBatch); err != nil {
		return err
	}
	for len(r.calls) > 0 && !r.exited {
		if err := ctx.Err(); err != nil {
			return err
		}
		if vm.PromiseState(promise) == 2 {
			break
		}
		if err := r.dispatch(ctx, vm, advance); err != nil {
			return err
		}
	}
	switch vm.PromiseState(promise) {
	case 2:
		reason := vm.PromiseResult(promise)
		defer vm.Free(reason)
		return errors.New(vm.String(reason))
	case 1:
		result := vm.PromiseResult(promise)
		defer vm.Free(result)
		if vm.IsUndefined(result) {
			return nil
		}
		encoded, err := vm.Call(serialize, vm.Undefined(), result)
		if err != nil {
			return err
		}
		defer vm.Free(encoded)
		text := vm.String(encoded)
		if strings.HasPrefix(text, "\"") {
			if err := json.Unmarshal([]byte(text), &text); err != nil {
				return err
			}
		}
		return r.emit(map[string]any{"type": "text", "text": text}, len(text))
	default:
		return errors.New("script is waiting on an unresolved promise")
	}
}

func (r *run) emit(block map[string]any, size int) error {
	r.size += size
	if r.size > maxOutput || len(r.blocks) >= 100000 {
		return errors.New("Code Mode output limit exceeded")
	}
	r.blocks = append(r.blocks, block)
	return nil
}

func (r *run) bind(vm *js_vm.VM) {
	vm.SetHostFunction("__codeModeCall", func(this js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		name, raw := vm.String(args[0]), vm.String(args[1])
		var decoded map[string]any
		if !Callable(name) || len(raw) > 1<<20 || json.Unmarshal([]byte(raw), &decoded) != nil || decoded == nil {
			return 0, errors.New("invalid tool call")
		}
		if r.issued-r.delivered >= js_vm.MaxPending || r.issued >= js_vm.MaxCalls {
			return 0, errors.New("Code Mode call limit exceeded")
		}
		r.issued++
		promise, resolve, reject := vm.NewPromise()
		r.calls = append(r.calls, Call{ID: r.issued, Name: name, Args: decoded})
		r.resolves = append(r.resolves, resolve)
		r.rejects = append(r.rejects, reject)
		return promise, nil
	})
	vm.SetHostFunction("__codeModeOutput", func(this js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		raw := vm.String(args[0])
		var block map[string]any
		if len(raw) > maxOutput || json.Unmarshal([]byte(raw), &block) != nil || r.emit(block, len(raw)) != nil {
			return 0, errors.New("Code Mode output limit exceeded")
		}
		return vm.Undefined(), nil
	})
	vm.SetHostFunction("__codeModeLoad", func(this js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		key := vm.String(args[0])
		if value, ok := r.store[key]; ok {
			return vm.NewString(string(value)), nil
		}
		return vm.Undefined(), nil
	})
	vm.SetHostFunction("__codeModeStore", func(this js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		key := vm.String(args[0])
		if vm.IsUndefined(args[1]) {
			delete(r.store, key)
			return vm.Undefined(), nil
		}
		raw := json.RawMessage(vm.String(args[1]))
		if len(key) > 1<<20 || js_vm.ValidateJSON(raw, 256<<10, false) != nil {
			return 0, errors.New("Code Mode store value limit exceeded")
		}
		old := r.store[key]
		r.store[key] = raw
		encoded, err := json.Marshal(r.store)
		if err != nil || js_vm.ValidateJSON(encoded, 1<<20, false) != nil {
			if old == nil {
				delete(r.store, key)
			} else {
				r.store[key] = old
			}
			return 0, errors.New("Code Mode store limit exceeded")
		}
		return vm.Undefined(), nil
	})
	vm.SetHostFunction("__codeModeExit", func(this js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		r.exited = true
		vm.Interrupt()
		return vm.Undefined(), nil
	})
}

func (r *run) dispatch(ctx context.Context, vm *js_vm.VM, advance js_vm.Value) error {
	calls, resolves, rejects := r.calls, r.resolves, r.rejects
	r.calls, r.resolves, r.rejects = nil, nil, nil
	if r.path != "" {
		events := []map[string]any{{"kind": "calls", "calls": calls}}
		for _, c := range calls {
			events = append(events, map[string]any{"kind": "started", "callId": c.ID})
		}
		if err := r.batch(events); err != nil {
			return err
		}
	}
	results := r.host.Execute(ctx, calls)
	if len(results) != len(calls) {
		return errors.New("incomplete Code Mode tool results")
	}
	now := time.Now().UnixMilli()
	encoded := make([][]byte, len(results))
	var events []map[string]any
	for _, delivery := range results {
		i := delivery.ID - calls[0].ID
		if i < 0 || i >= len(calls) || encoded[i] != nil {
			return errors.New("invalid Code Mode tool result ID")
		}
		result := delivery.Result
		if ops := conversation.DeclaredFileOperations(result.StructuredContent); ops != nil {
			r.operations = append(r.operations, conversation.Message{FileOperations: ops})
		}
		v := value{Output: result.Output, IsError: result.IsError, Blocks: result.ContentBlocks, StructuredContent: result.StructuredContent}
		raw, err := json.Marshal(v)
		if err != nil || len(raw) > maxOutput {
			return errors.New("Code Mode tool result limit exceeded")
		}
		encoded[i] = raw
		if r.path != "" {
			events = append(events, map[string]any{"kind": "result", "callId": delivery.ID, "now": now, "outcome": map[string]any{"ok": true, "value": json.RawMessage(raw)}})
		}
	}
	if err := r.batch(events); err != nil {
		return err
	}
	nowVal := vm.NewNumber(float64(now))
	if _, err := vm.Call(advance, vm.Undefined(), nowVal); err != nil {
		vm.Free(nowVal)
		return err
	}
	vm.Free(nowVal)
	for _, delivery := range results {
		if err := ctx.Err(); err != nil {
			return err
		}
		i := delivery.ID - calls[0].ID
		r.delivered++
		val := vm.NewString(string(encoded[i]))
		if _, err := vm.Call(resolves[i], vm.Undefined(), val); err != nil {
			vm.Free(val)
			return err
		}
		vm.Free(val)
		vm.Free(resolves[i])
		vm.Free(rejects[i])
		if err := vm.DrainJobs(js_vm.JobsPerBatch); err != nil {
			return err
		}
	}
	return nil
}

func (r *run) output(err error, tokens int, sessionID string) value {
	status := "Script completed\n"
	if err != nil {
		status = "Script failed\n"
		r.blocks = append(r.blocks, map[string]any{"type": "text", "text": "Script error: " + err.Error()})
	}
	var parts []string
	for _, block := range r.blocks {
		if s, ok := block["text"].(string); ok {
			parts = append(parts, s)
		}
	}
	text := strings.Join(parts, "\n")
	full, _ := json.Marshal(map[string]any{"output": text, "contentBlocks": r.blocks})
	if len(full) > tokens*4 {
		chars := []rune(text)
		if len(chars) > tokens*4 {
			text = string(chars[:tokens*2]) + "\n… output truncated …\n" + string(chars[len(chars)-tokens*2:])
		}
		if path, e := tool_result.WriteSpill(sessionID, r.id, string(full)); e == nil {
			text += "\nFull output: " + path
		} else {
			text += "\nCould not save full output: " + e.Error()
		}
		r.blocks = []map[string]any{{"type": "text", "text": text}}
	}
	v := value{Output: status + text, IsError: err != nil, Blocks: r.blocks}
	if len(r.operations) > 0 {
		v.StructuredContent = map[string]any{"fileOperations": conversation.CollectFileOperations(r.operations)}
	}
	return v
}
