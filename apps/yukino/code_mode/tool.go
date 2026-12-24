package code_mode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

const Name = "CodeMode"
const description = `Run JavaScript in an isolated QuickJS WASM sandbox to compose tools, await parallel reads, filter large results, and return only relevant output. Input code is an async function body, not a markdown fence. Top-level await and return work. No Node.js, filesystem, network, timers, or imports are available except through tools.
Call tools.<exactName>(args); calls resolve to {output, isError, structuredContent?, contentBlocks?, rawContent?, artifact?}. Inspect isError for tool failures; transport failures reject with Error. Use Promise.allSettled to keep successful calls when another fails. Tools still obey the agent's permissions, hooks, and concurrency rules. Changes made by tools are real and are not rolled back on script failure.
ALL_TOOLS lists callable tools with name, description, namespace and source; namespaces.<namespace>[exactName](args) groups calls. searchTools(query, {limit?, namespace?, source?}) finds tools; describeTool(name) returns their full input schema, namespace and source. text(value), console.log(value), and return emit selected output. image(block) emits an existing base64 image block. store(key, value) and load(key) preserve small JSON values only after a successful script; store(key, undefined) deletes a key.
CodeMode, Agent, Workflow, TaskOutput, LoadSkill and plan/worktree transitions cannot be called from scripts; use those tools directly. Execution has a hard deadline and memory/output limits. On restart, recorded results can be replayed, but started calls whose results were not recorded will never be retried automatically.`

var workers = make(js_vm.Lane, 2)

func Callable(name string) bool {
	switch name {
	case Name, "Agent", "Workflow", "TaskOutput", "LoadSkill", "EnterPlanMode", "ExitPlanMode", "EnterWorktree", "ExitWorktree":
		return false
	}
	return true
}

type Declaration struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Schema      map[string]any    `json:"schema"`
	Namespace   string            `json:"namespace,omitempty"`
	Source      map[string]string `json:"source,omitempty"`
}
type Call struct {
	ID   int            `json:"id"`
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}
type Delivery struct {
	ID     int
	Result tools.ToolResult
}
type Host struct {
	Path    string
	Tools   []Declaration
	Execute func(context.Context, []Call) []Delivery
}
type hostKey struct{}

func WithHost(ctx context.Context, h Host) context.Context {
	return context.WithValue(ctx, hostKey{}, h)
}

type Tool struct {
	Config config.CodeModeConfig
	mu     sync.Mutex
	memory map[string]json.RawMessage
}

func Configure(registry *tools.Registry, cfg config.CodeModeConfig) {
	if cfg.Mode == "off" {
		registry.Unregister(Name)
		return
	}
	Register(registry, cfg)
}
func Register(registry *tools.Registry, cfg config.CodeModeConfig) {
	if cfg.Mode == "on" || cfg.Mode == "only" {
		registry.Register(&Tool{Config: cfg})
	}
}
func (t *Tool) AllowsDirect(name string) bool       { return t.Config.Mode != "only" || !Callable(name) }
func (t *Tool) ForSubagent() tools.Tool             { return &Tool{Config: t.Config} }
func (*Tool) Name() string                          { return Name }
func (*Tool) Description() string                   { return description }
func (*Tool) Category() tools.ToolCategory          { return tools.CategoryRead }
func (*Tool) IsConcurrencySafe(map[string]any) bool { return false }
func (*Tool) Schema() map[string]any {
	return map[string]any{"name": Name, "description": description, "input_schema": map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"code"}, "properties": map[string]any{
			"code":              map[string]any{"type": "string", "description": "JavaScript async function body. Use tools, await, text, image, and return; no imports or markdown fences.", "minLength": 1, "maxLength": js_vm.MaxSource},
			"timeout_ms":        map[string]any{"type": "integer", "exclusiveMinimum": 0, "description": "Overall execution deadline in milliseconds, including tool calls and worker waiting; it does not reset on recovery.", "maximum": 3600000, "default": js_vm.Timeout.Milliseconds()},
			"max_output_tokens": map[string]any{"type": "integer", "exclusiveMinimum": 0, "description": "Approximate token budget for selected script output; larger text is saved to a file.", "maximum": 100000, "default": 10000},
		}}}
}

func integer(value any, limit int) (int, error) {
	switch n := value.(type) {
	case int:
		if n >= 1 && n <= limit {
			return n, nil
		}
	case float64:
		if n >= 1 && n <= float64(limit) && float64(int(n)) == n {
			return int(n), nil
		}
	}
	return 0, fmt.Errorf("expected an integer from 1 to %d", limit)
}

func fail(err error) tools.ToolResult { return tools.ToolResult{Output: err.Error(), IsError: true} }

func (t *Tool) Execute(ctx context.Context, args map[string]any) tools.ToolResult {
	host, ok := ctx.Value(hostKey{}).(Host)
	runtime, _ := tools.RuntimeContext(ctx)
	if !ok || runtime.ToolCallID == "" {
		return fail(errors.New("Code Mode requires an agent tool execution context"))
	}
	code, _ := args["code"].(string)
	if len(code) == 0 || len(code) > js_vm.MaxSource {
		return fail(errors.New("invalid Code Mode source length"))
	}
	timeout, tokens := int(js_vm.Timeout.Milliseconds()), 10000
	for key, value := range args {
		var err error
		switch key {
		case "code":
		case "timeout_ms":
			timeout, err = integer(value, 3600000)
		case "max_output_tokens":
			tokens, err = integer(value, 100000)
		default:
			err = errors.New("unexpected option")
		}
		if err != nil {
			return fail(fmt.Errorf("%s: %w", key, err))
		}
	}
	now := time.Now()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	if err := workers.Acquire(ctx); err != nil {
		return fail(err)
	}
	defer workers.Release()
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if len(host.Tools) > 2000 {
		return fail(errors.New("too many Code Mode tool declarations"))
	}
	declarations, err := json.Marshal(host.Tools)
	if err != nil || len(declarations) > 2<<20 {
		return fail(errors.New("invalid or oversized Code Mode tool declarations"))
	}
	j := journal{path: host.Path, id: runtime.ToolCallID}
	var store map[string]json.RawMessage
	if host.Path != "" {
		release, err := j.acquire()
		if err != nil {
			return fail(err)
		}
		defer release()
		var saved *value
		store, saved, err = j.read()
		if err != nil {
			return fail(err)
		}
		if saved != nil {
			return saved.result()
		}
	} else {
		t.mu.Lock()
		store = maps.Clone(t.memory)
		t.mu.Unlock()
	}
	if store == nil {
		store = map[string]json.RawMessage{}
	}
	seed := rand.Uint32()
	start := map[string]any{"code": code, "tools": host.Tools, "store": store, "seed": seed, "startedAt": now.UnixMilli(), "deadline": now.UnixMilli() + int64(timeout), "maxOutputTokens": tokens}
	if err := j.write("start", map[string]any{"start": start, "fingerprint": "yukino-quickjs/1"}); err != nil {
		return fail(err)
	}
	r := run{host: host, journal: j, store: store}
	err = r.execute(ctx, code, string(declarations), now.UnixMilli(), seed)
	result := r.output(err, tokens, runtime.SessionID)
	finished := map[string]any{"result": result}
	if !result.IsError {
		finished["store"] = store
	}
	if err := j.write("finished", finished); err != nil {
		return fail(err)
	}
	if host.Path == "" && !result.IsError {
		t.mu.Lock()
		t.memory = store
		t.mu.Unlock()
	}
	return result.result()
}
