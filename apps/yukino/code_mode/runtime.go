package code_mode

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tool_result"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type deferred struct {
	call            Call
	resolve, reject js_vm.Value
}

type run struct {
	host Host
	journal
	state                  *savedRun
	store                  values
	returnValue            map[string]any
	blocks                 []map[string]any
	size, bridge, recorded int
	storeChars             int
	issued, seq            int
	pending                map[int]deferred
	fresh                  []Call
	exited                 bool
	fatal                  error
}

func (r *run) validateStart() ([]byte, error) {
	tools := r.state.start.Tools
	declarations, err := utils.StableJSON(tools)
	if err != nil || len(tools) > js_vm.MaxDeclarations || utils.UTF16Len(string(declarations)) > js_vm.MaxDeclarationChars {
		return nil, errors.New("CodeMode declaration budget exceeded")
	}
	seen := map[string]bool{}
	for _, d := range tools {
		input, _ := d.Schema["input_schema"].(map[string]any)
		if d.Name == "" || !js_vm.Callable(d.Name) || seen[d.Name] || input["type"] != "object" || d.Namespace == "__proto__" || d.Namespace == "constructor" || d.Namespace == "prototype" {
			return nil, errors.New("Invalid or duplicate CodeMode tool declaration")
		}
		seen[d.Name] = true
	}
	data, err := jsonv2.Marshal(r.store)
	if err != nil || js_vm.ValidateJSON(data, js_vm.MaxStore, false) != nil {
		return nil, errors.New("CodeMode store limit exceeded")
	}
	// Count each entry with a trailing comma and one shared brace.
	r.storeChars = 1
	if len(r.store) > 0 {
		r.storeChars = utils.UTF16Len(string(data))
	}
	for _, value := range r.store {
		if utils.UTF16Len(string(value)) > js_vm.MaxStoreValue {
			return nil, errors.New("CodeMode store value limit exceeded")
		}
	}
	return declarations, nil
}

func (r *run) execute(ctx context.Context) (err error) {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	declarations, err := r.validateStart()
	if err != nil {
		return err
	}
	vm, err := js_vm.New()
	if err != nil {
		return err
	}
	defer vm.Close()
	vm.SetInterruptHandler(func() bool { return ctx.Err() != nil || r.exited || r.fatal != nil })
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("Code Mode: %v", p)
		}
		switch {
		case ctx.Err() != nil:
			err = ctx.Err()
		case r.fatal != nil:
			err = r.fatal
		}
	}()
	r.pending = map[int]deferred{}
	r.bind(ctx, vm)
	snapshot := r.state.start
	api, err := js_vm.Setup(vm, snapshot.StartedAt, snapshot.Seed, string(declarations))
	if err != nil {
		return err
	}
	defer vm.Free(api)
	advance := vm.GetProp(api, "advanceClock")
	defer vm.Free(advance)
	promise, err := vm.Eval(js_vm.ScriptPrefix+snapshot.Code+js_vm.ScriptSuffix, "code-mode.js")
	if err != nil {
		return err
	}
	defer vm.Free(promise)
	if !vm.IsPromise(promise) {
		return errors.New("expected an async script body")
	}
	drain := func() error {
		for vm.IsJobPending() && !r.exited && r.fatal == nil {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := vm.DrainJobs(js_vm.JobsPerBatch); err != nil {
				return err
			}
		}
		if r.fatal != nil {
			return r.fatal
		}
		return r.checkpoint()
	}
	if err := drain(); err != nil {
		return err
	}
	deliver := func(item entry) error {
		d, ok := r.pending[item.ID]
		if !ok {
			return errors.New("Code Mode replay did not issue its recorded call.")
		}
		delete(r.pending, item.ID)
		defer vm.Free(d.resolve)
		defer vm.Free(d.reject)
		now := vm.NewNumber(float64(item.Now))
		defer vm.Free(now)
		value, err := vm.Call(advance, vm.Undefined(), now)
		if err != nil {
			return err
		}
		vm.Free(value)
		serialized, err := jsonv2.Marshal(item.Outcome)
		if err != nil {
			return err
		}
		chars := utils.UTF16Len(string(serialized))
		r.recorded += chars
		r.bridge += chars
		if r.bridge > js_vm.MaxOutput {
			return errors.New("CodeMode tool bridge limit exceeded")
		}
		var fn, arg js_vm.Value
		if item.Outcome.OK {
			raw, err := utils.StableJSON(item.Outcome.Value)
			if err != nil {
				return err
			}
			fn, arg = d.resolve, vm.NewString(string(raw))
		} else {
			fn, arg = d.reject, vm.NewError(item.Outcome.Error)
		}
		defer vm.Free(arg)
		ret, err := vm.Call(fn, vm.Undefined(), arg)
		if err != nil {
			return err
		}
		vm.Free(ret)
		r.seq++
		return drain()
	}
	done := func() bool { return r.exited || vm.PromiseState(promise) != 0 }
	for _, item := range r.state.entries {
		if done() {
			return errors.New("Code Mode replay ended before its historical prefix was verified.")
		}
		if err := deliver(item); err != nil {
			return err
		}
	}
	if r.issued < len(r.state.calls) {
		return errors.New("Code Mode replay ended before its recorded calls.")
	}
	for !done() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(r.pending) == 0 {
			return errors.New("CodeMode stalled: unresolved promise with no pending tool calls")
		}
		if err := r.dispatch(ctx, deliver, done); err != nil {
			return err
		}
	}
	if r.exited {
		return nil
	}
	result := vm.PromiseResult(promise)
	defer vm.Free(result)
	if vm.PromiseState(promise) == 2 {
		return errors.New(vm.String(result))
	}
	if vm.IsUndefined(result) {
		return nil
	}
	serialize := vm.GetProp(api, "serialize")
	defer vm.Free(serialize)
	encoded, err := vm.Call(serialize, vm.Undefined(), result)
	if err != nil {
		return err
	}
	defer vm.Free(encoded)
	text := vm.String(encoded)
	var returned any
	if err := json.Unmarshal([]byte(text), &returned); err != nil {
		return err
	}
	size := utils.UTF16Len(text)
	if str, ok := returned.(string); ok {
		text = str
	}
	if err := r.emit(map[string]any{"type": "text", "text": text}, size); err != nil {
		return err
	}
	r.returnValue = map[string]any{"value": returned}
	return nil
}

func (r *run) checkpoint() error {
	var events []map[string]any
	if len(r.fresh) > 0 {
		events = append(events, map[string]any{"kind": "calls", "calls": r.fresh})
		r.state.calls = append(r.state.calls, r.fresh...)
		r.fresh = nil
	}
	if n, ok := r.state.checkpoints[r.seq]; ok {
		if n != r.issued {
			return errors.New("Code Mode replay diverged at a checkpoint.")
		}
	} else {
		events = append(events, map[string]any{"kind": "idle", "seq": r.seq, "issued": r.issued})
		r.state.checkpoints[r.seq] = r.issued
	}
	return r.batch(events...)
}

func (r *run) dispatch(ctx context.Context, deliver func(entry) error, done func() bool) error {
	batch := make([]Call, 0, len(r.pending))
	for _, id := range slices.Sorted(maps.Keys(r.pending)) {
		batch = append(batch, r.pending[id].call)
	}
	if r.host.Execute == nil {
		return errors.New("Code Mode host cannot execute tools")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	before := func(id int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		d, ok := r.pending[id]
		if !ok || r.state.started[id] {
			return invalidJournal
		}
		if err := r.write("started", map[string]any{"callId": id}); err != nil {
			return err
		}
		r.state.started[id] = true
		if r.host.Progress != nil {
			r.host.Progress(d.call.Name + " started")
		}
		return nil
	}
	count := 0
	receive := func(id int, result tools.ToolResult) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		d, ok := r.pending[id]
		if !ok || !r.state.started[id] || r.state.completed[id] {
			return invalidJournal
		}
		for _, block := range result.ContentBlocks {
			if conversation.NormalizeToolResultContentBlock(block) == nil {
				return errors.New("Invalid tool result content block")
			}
		}
		raw, err := jsonv2.Marshal(result)
		if err != nil {
			return err
		}
		files := conversation.DeclaredFileOperations(result.StructuredContent)
		o := outcome{OK: true, Value: raw}
		if r.recorded+utils.UTF16Len(string(raw))+len(`{"ok":true,"value":}`) > js_vm.MaxOutput {
			o = outcome{Error: d.call.Name + " output exceeds the Code Mode tool bridge limit.", FileOperations: files}
		}
		item := entry{id, time.Now().UnixMilli(), o, files}
		if err := r.write("result", map[string]any{"callId": id, "now": item.Now, "outcome": o}); err != nil {
			return err
		}
		r.state.entries = append(r.state.entries, item)
		r.state.completed[id] = true
		if r.host.Progress != nil {
			status := " completed"
			if result.IsError {
				status = " failed"
			}
			r.host.Progress(d.call.Name + status)
		}
		count++
		if err := deliver(item); err != nil {
			return err
		}
		if done() {
			cancel()
		}
		return nil
	}
	err := r.host.Execute(ctx, batch, before, receive)
	if done() && errors.Is(err, context.Canceled) {
		return nil
	}
	if err != nil {
		return err
	}
	if !done() && count != len(batch) {
		return errors.New("incomplete Code Mode tool results")
	}
	return nil
}

func (r *run) limit(message string) error {
	r.fatal = errors.New(message)
	return r.fatal
}

func (r *run) emit(block map[string]any, size int) error {
	r.size += size
	if r.size > js_vm.MaxOutput || len(r.blocks) >= js_vm.MaxOutputItems {
		return r.limit("CodeMode output limit exceeded")
	}
	r.blocks = append(r.blocks, block)
	return nil
}

func storeKeySize(key string) int {
	raw, _ := jsonv2.Marshal(key)
	return utils.UTF16Len(string(raw)) + 2
}

func (r *run) bind(ctx context.Context, vm *js_vm.VM) {
	bind := func(name string, fn js_vm.HostFunc) {
		vm.SetHostFunction(name, func(this js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
			switch {
			case r.exited:
				return 0, errors.New("CodeMode exited")
			case r.fatal != nil:
				return 0, r.fatal
			case ctx.Err() != nil:
				return 0, ctx.Err()
			}
			return fn(this, args)
		})
	}
	bind("__codeModeCall", func(_ js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		name, raw := vm.String(args[0]), vm.String(args[1])
		r.bridge += utils.UTF16Len(raw)
		if r.bridge > js_vm.MaxOutput {
			return 0, r.limit("CodeMode tool bridge limit exceeded")
		}
		if r.issued >= js_vm.MaxCalls {
			return 0, r.limit("CodeMode call limit exceeded")
		}
		if len(r.pending) >= js_vm.MaxPending {
			return 0, r.limit("VM pending call limit exceeded")
		}
		var decoded map[string]any
		if js_vm.ValidateJSON([]byte(raw), js_vm.MaxOutput, false) != nil || json.Unmarshal([]byte(raw), &decoded) != nil || decoded == nil {
			return 0, r.limit("Invalid CodeMode tool call")
		}
		r.issued++
		call := Call{r.issued, name, decoded}
		if call.ID <= len(r.state.calls) {
			if !sameJSON(call, r.state.calls[call.ID-1]) {
				return 0, r.limit("Code Mode replay changed a tool call or its arguments.")
			}
		} else {
			r.fresh = append(r.fresh, call)
		}
		promise, resolve, reject := vm.NewPromise()
		r.pending[call.ID] = deferred{call, resolve, reject}
		return promise, nil
	})
	bind("__codeModeOutput", func(_ js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		raw := vm.String(args[0])
		var block map[string]any
		if json.Unmarshal([]byte(raw), &block) != nil || conversation.NormalizeToolResultContentBlock(block) == nil {
			return 0, r.limit("Invalid CodeMode output")
		}
		return vm.Undefined(), r.emit(block, utils.UTF16Len(raw))
	})
	bind("__codeModeLoad", func(_ js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		if value, ok := r.store[vm.String(args[0])]; ok {
			return vm.NewString(string(value)), nil
		}
		return vm.Undefined(), nil
	})
	bind("__codeModeStore", func(_ js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		key := vm.String(args[0])
		previous := r.store[key]
		size := r.storeChars - utils.UTF16Len(string(previous))
		if vm.IsUndefined(args[1]) {
			if previous != nil {
				r.storeChars = size - storeKeySize(key)
				delete(r.store, key)
			}
			return vm.Undefined(), nil
		}
		raw := vm.String(args[1])
		chars := utils.UTF16Len(raw)
		if chars > js_vm.MaxStoreValue {
			return 0, r.limit("CodeMode store value limit exceeded")
		}
		size += chars
		if previous == nil {
			size += storeKeySize(key)
		}
		if size > js_vm.MaxStore {
			return 0, r.limit("CodeMode store limit exceeded")
		}
		r.storeChars = size
		r.store[key] = json.RawMessage(raw)
		return vm.Undefined(), nil
	})
	bind("__codeModeExit", func(_ js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		r.exited = true
		vm.Interrupt()
		return vm.Undefined(), nil
	})
}

func (r *run) addOperations(result *tools.ToolResult) {
	var ops []conversation.Message
	for _, item := range r.state.entries {
		files := item.Files
		if files != nil {
			ops = append(ops, conversation.Message{FileOperations: files})
		}
	}
	if len(ops) > 0 {
		combined := conversation.CollectFileOperations(ops)
		if len(combined.ReadFiles)+len(combined.ModifiedFiles) == 0 {
			return
		}
		if result.StructuredContent == nil {
			result.StructuredContent = map[string]any{}
		}
		result.StructuredContent["fileOperations"] = combined
	}
}
func (r *run) output(err error, tokens int, sessionID string) tools.ToolResult {
	if r.blocks == nil {
		r.blocks = []map[string]any{}
	}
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
	payload := map[string]any{"output": text, "contentBlocks": r.blocks}
	if r.returnValue != nil {
		payload["structuredContent"] = r.returnValue
	}
	full, _ := jsonv2.Marshal(payload)
	var artifact *conversation.ToolArtifact
	if js_vm.ValidateJSON(full, tokens*4, false) != nil {
		head := utils.TruncateUTF16(text, tokens*2)
		tail := utils.TailUTF16(text, tokens*2)
		text = head + "\n… output truncated …\n" + tail
		if path, e := tool_result.WriteSpill(sessionID, r.id, string(full)); e == nil {
			artifact = &conversation.ToolArtifact{ID: r.id, Path: path, MimeType: "application/json", Size: new(len(full))}
			text += "\nFull output: " + path
		} else {
			text += "\nCould not save full output: " + e.Error()
		}
		r.blocks = []map[string]any{{"type": "text", "text": text}}
		r.returnValue = nil
	}
	return tools.ToolResult{Output: status + text, IsError: err != nil, ContentBlocks: r.blocks, RawContent: utils.AnySlice(r.blocks), Artifact: artifact, StructuredContent: r.returnValue}
}
