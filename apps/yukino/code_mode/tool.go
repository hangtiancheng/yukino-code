package code_mode

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

const Name = "CodeMode"

var workers = make(js_vm.Lane, js_vm.MaxWorkers)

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

type Host struct {
	Path     string
	Tools    []Declaration
	Execute  func(context.Context, []Call, func(int) error, func(int, tools.ToolResult) error) error
	Progress func(string)
}

type hostKey struct{}

func WithHost(ctx context.Context, h Host) context.Context {
	return context.WithValue(ctx, hostKey{}, h)
}

type Tool struct {
	Config   config.CodeModeConfig
	mu       sync.Mutex
	memory   values
	runs     map[string]*tools.ToolResult
	shutdown context.Context
	close    context.CancelFunc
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

func (t *Tool) AllowsDirect(name string) bool {
	return t.Config.Mode != "only" || !js_vm.Callable(name)
}

func (t *Tool) ForSubagent() tools.Tool { return &Tool{Config: t.Config} }

func (*Tool) Name() string { return Name }

func (*Tool) Description() string { return js_vm.Description }

func (*Tool) Category() tools.ToolCategory { return tools.CategoryRead }

func (*Tool) IsConcurrencySafe(map[string]any) bool { return false }

func (*Tool) Schema() map[string]any {
	return map[string]any{"name": Name, "description": js_vm.Description, "input_schema": map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"code"}, "properties": map[string]any{
			"code":              map[string]any{"type": "string", "description": js_vm.CodeDescription, "minLength": 1, "maxLength": js_vm.MaxSource},
			"timeout_ms":        map[string]any{"type": "integer", "exclusiveMinimum": 0, "description": js_vm.TimeoutDescription, "maximum": 3600000, "default": js_vm.Timeout.Milliseconds()},
			"max_output_tokens": map[string]any{"type": "integer", "exclusiveMinimum": 0, "description": js_vm.OutputDescription, "maximum": 100000, "default": js_vm.MaxOutputTokens},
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
	if len(code) == 0 || utils.UTF16Len(code) > js_vm.MaxSource {
		return fail(errors.New("invalid Code Mode source length"))
	}
	timeout, tokens := int(js_vm.Timeout.Milliseconds()), js_vm.MaxOutputTokens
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
	t.mu.Lock()
	if t.shutdown == nil {
		t.shutdown, t.close = context.WithCancel(context.Background())
	}
	shutdown := t.shutdown
	t.mu.Unlock()
	if shutdown.Err() != nil {
		return suspended()
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	detach := context.AfterFunc(shutdown, stop)
	defer detach()
	if ctx.Err() != nil {
		return fail(ctx.Err())
	}
	if host.Tools == nil {
		host.Tools = []Declaration{}
	}
	j := journal{host.Path, runtime.ToolCallID}
	var store values
	var state *savedRun
	if host.Path != "" {
		locks, _ := ctx.Value(recoveryLocks{}).(map[journal]func() error)
		if locks[j] == nil {
			release, err := j.acquire()
			if err != nil {
				return fail(err)
			}
			defer release()
		}
		var err error
		store, state, err = j.read()
		if err != nil {
			return fail(err)
		}
	} else {
		t.mu.Lock()
		if saved, ok := t.runs[j.id]; ok {
			t.mu.Unlock()
			if saved == nil {
				return fail(errors.New("Code Mode is already executing in another process."))
			}
			result, err := utils.CloneJSON(*saved)
			if err != nil {
				return fail(err)
			}
			return result
		}
		if t.runs == nil {
			t.runs = map[string]*tools.ToolResult{}
		}
		t.runs[j.id] = nil
		defer func() {
			t.mu.Lock()
			if t.runs[j.id] == nil {
				delete(t.runs, j.id)
			}
			t.mu.Unlock()
		}()
		store = t.memory
		t.mu.Unlock()
	}
	now := time.Now().UnixMilli()
	var err error
	if state != nil {
		if state.result != nil {
			return *state.result
		}
		err = state.verify(code, host.Tools, now)
	} else {
		if store == nil {
			store = values{}
		}
		state = newRun(start{code, host.Tools, store, rand.Uint32(), now, now + int64(timeout), tokens}, js_vm.Fingerprint)
		if err = j.write("start", map[string]any{"start": state.start, "fingerprint": state.fingerprint}); err != nil {
			return fail(err)
		}
	}
	r := run{host: host, journal: j, state: state, store: maps.Clone(state.start.Store)}
	var result tools.ToolResult
	if err != nil {
		result = fail(err)
	} else {
		ctx, cancel := context.WithDeadline(ctx, time.UnixMilli(state.start.Deadline))
		defer cancel()
		if err = workers.Acquire(ctx); err == nil {
			defer workers.Release()
			err = r.execute(ctx)
		}
		if shutdown.Err() != nil {
			return suspended()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.New("CodeMode deadline exceeded")
		}
		if errors.Is(err, context.Canceled) {
			err = errors.New("CodeMode cancelled")
		}
		if err == nil && len(r.store) > 0 {
			if data, e := jsonv2.Marshal(r.store); e != nil || js_vm.ValidateJSON(data, js_vm.MaxStore, false) != nil {
				err = errors.New("CodeMode store limit exceeded")
			}
		}
		result = r.output(err, state.start.MaxOutputTokens, runtime.SessionID)
	}
	r.addOperations(&result)
	finished := map[string]any{"result": result}
	if !result.IsError {
		finished["store"] = r.store
	}
	if err := j.write("finished", finished); err != nil {
		return fail(err)
	}
	if host.Path == "" {
		copy, err := utils.CloneJSON(result)
		if err != nil {
			return fail(err)
		}
		t.mu.Lock()
		if !result.IsError {
			t.memory = r.store
		}
		t.runs[j.id] = &copy
		t.mu.Unlock()
	}
	return result
}

func suspended() tools.ToolResult {
	return tools.ToolResult{Output: "Code Mode suspended for host shutdown.", IsError: true, Suspended: true}
}

func (t *Tool) Dispose() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.shutdown == nil {
		t.shutdown, t.close = context.WithCancel(context.Background())
	}
	t.close()
	return nil
}

func Shutdown(registry *tools.Registry) {
	if registry != nil {
		if tool, ok := registry.Get(Name).(*Tool); ok && registry.Owns(tool) {
			_ = tool.Dispose()
		}
	}
}
