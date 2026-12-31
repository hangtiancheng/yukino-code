package mcp

import (
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestCodeModeExposure(t *testing.T) {
	c := NewClient(config.MCPServerConfig{Name: "test", Exposure: "hidden", ToolExposure: []config.MCPExposureRule{
		{Tool: "read.*", Exposure: "code-mode"}, {Tool: "read.public", Exposure: "direct"}, {Tool: "read*", Exposure: "hidden"},
	}}, false)
	registry := tools.NewRegistry()
	for _, name := range []string{"read.public", "read.private", "readAll", "other"} {
		registry.Register(NewMCPToolWrapper(c, "test", MCPTool{Name: name}))
	}
	DecideAndApply(registry, "", "anthropic")
	visible := registry.ListVisibleToolNames("anthropic", nil)
	if len(visible) != 1 || visible[0] != BuildMCPToolName("test", "read.public") || len(registry.GetDeferredToolNames()) != 0 {
		t.Fatal(visible)
	}
	router := tools.McpCallTool{Registry: registry}
	for _, name := range []string{"read.private", "readAll", "other"} {
		if target := router.ResolveTarget(map[string]any{"server": "test", "tool": name}); target != nil {
			t.Fatal("unavailable target routed", name)
		}
		if _, err := c.CallToolResult(t.Context(), name, nil); err == nil || !strings.Contains(err.Error(), "unavailable") {
			t.Fatal(name, err)
		}
		tool := registry.Get(BuildMCPToolName("test", name))
		if tools.CanExpose(tool, true) != (name == "read.private") {
			t.Fatal(name)
		}
	}
}
