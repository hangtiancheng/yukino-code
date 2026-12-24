package tools

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
)

type orderPlainTool struct{ n string }

func (t *orderPlainTool) Name() string           { return t.n }
func (t *orderPlainTool) Description() string    { return t.n }
func (t *orderPlainTool) Category() ToolCategory { return CategoryRead }
func (t *orderPlainTool) Schema() map[string]any {
	return map[string]any{"name": t.n, "input_schema": map[string]any{"type": "object"}}
}
func (t *orderPlainTool) Execute(context.Context, map[string]any) ToolResult {
	return ToolResult{Output: "ok"}
}

type orderDeferTool struct{ n string }

func (t *orderDeferTool) Name() string           { return t.n }
func (t *orderDeferTool) Description() string    { return t.n }
func (t *orderDeferTool) Category() ToolCategory { return CategoryRead }
func (t *orderDeferTool) ShouldDefer() bool      { return true }
func (t *orderDeferTool) Schema() map[string]any {
	return map[string]any{"name": t.n, "input_schema": map[string]any{"type": "object"}}
}
func (t *orderDeferTool) Execute(context.Context, map[string]any) ToolResult {
	return ToolResult{Output: "ok"}
}

func schemaNames(schemas []map[string]any) string {
	var out []string
	for _, s := range schemas {
		out = append(out, s["name"].(string))
	}
	return strings.Join(out, ",")
}

func TestGetAllSchemasOrderIsStable(t *testing.T) {
	reg := NewRegistry()
	for i := 0; i < 20; i++ {
		reg.Register(&orderPlainTool{n: fmt.Sprintf("Tool%02d", i)})
	}
	for i := 0; i < 10; i++ {
		reg.Register(&orderDeferTool{n: fmt.Sprintf("mcp__srv__t%02d", i)})
	}
	reg.SetLoadingMode(McpLoadingNative)

	want := schemaNames(reg.GetAllSchemas("anthropic"))
	for i := 0; i < 100; i++ {
		if got := schemaNames(reg.GetAllSchemas("anthropic")); got != want {
			t.Fatalf("call %d changed the order\nfirst: %s\nthis: %s", i, want, got)
		}
	}

	wantOpenAI := schemaNames(reg.GetAllSchemas("openai"))
	for i := 0; i < 20; i++ {
		if got := schemaNames(reg.GetAllSchemas("openai")); got != wantOpenAI {
			t.Fatalf("openai protocol: call %d changed the order", i)
		}
	}
}

func TestNonDeferredToolExistsForCacheMarker(t *testing.T) {
	reg := NewRegistry()
	for _, n := range []string{"ReadFile", "WriteFile", "Bash", "ToolSearch"} {
		reg.Register(&orderPlainTool{n: n})
	}
	for i := 0; i < 5; i++ {
		reg.Register(&orderDeferTool{n: fmt.Sprintf("mcp__srv__z%02d", i)})
	}
	reg.SetLoadingMode(McpLoadingNative)

	schemas := reg.GetAllSchemas("anthropic")
	lastDeferred, _ := schemas[len(schemas)-1]["defer_loading"].(bool)
	if !lastDeferred {
		t.Fatal("the last sorted tool should be deferred; the test premise no longer holds")
	}

	found := -1
	for i := len(schemas) - 1; i >= 0; i-- {
		if dl, _ := schemas[i]["defer_loading"].(bool); !dl {
			found = i
			break
		}
	}
	if found < 0 {
		t.Fatal("no non-deferred tool found; the cache breakpoint has nowhere to go")
	}
	if name := schemas[found]["name"].(string); strings.HasPrefix(name, MCPToolPrefix) {
		t.Errorf("landing spot %s is an MCP tool and must not be selected", name)
	}
}

func TestRegistryConcurrentDiscoveryAndMode(t *testing.T) {
	reg := NewRegistry()
	const name = "mcp__test__read"
	reg.Register(&orderDeferTool{n: name})
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for range 100 {
				switch i {
				case 0:
					reg.SetLoadingMode(McpLoadingNative)
				case 1:
					reg.SetLoadingMode(McpLoadingDispatch)
				case 2:
					reg.MarkDiscovered(name)
				default:
					reg.GetAllSchemas("anthropic")
					reg.GetDeferredTools()
				}
			}
		})
	}
	wg.Wait()
	reg.SetLoadingMode(McpLoadingNative)
	if rows := reg.GetAllSchemas("anthropic"); len(rows) != 1 || rows[0]["defer_loading"] != true {
		t.Fatal(rows)
	}
	reg.SetLoadingMode(McpLoadingDispatch)
	if rows := reg.GetAllSchemas("anthropic"); len(rows) != 0 {
		t.Fatal(rows)
	}
}

func TestSwitchToDispatchMakesNativeDiscoveriesSearchable(t *testing.T) {
	reg := NewRegistry()
	reg.SetLoadingMode(McpLoadingNative)
	remote := &orderDeferTool{n: "mcp__test__read"}
	local := &orderDeferTool{n: "local"}
	for _, tool := range []Tool{remote, local} {
		reg.Register(tool)
		reg.MarkDiscovered(tool.Name())
		if !reg.CanInvokeDirect(tool) {
			t.Fatal(tool.Name())
		}
	}
	reg.SetLoadingMode(McpLoadingDispatch)
	reg.MarkDiscovered(remote.Name())
	names := reg.GetDeferredToolNames()
	if len(names) != 1 || names[0] != remote.Name() || reg.CanInvokeDirect(remote) || !reg.CanInvokeDirect(local) {
		t.Fatalf("incorrect dispatch visibility: %v", names)
	}
}
