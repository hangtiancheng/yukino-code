package mcp

import (
	"reflect"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestIsOfficialAnthropicEndpoint(t *testing.T) {
	if !IsOfficialAnthropicEndpoint("") {
		t.Error("empty base_url should count as official")
	}
	if !IsOfficialAnthropicEndpoint("https://api.anthropic.com") {
		t.Error("official domains should count as official")
	}
	if IsOfficialAnthropicEndpoint("https://api.minimaxi.com/anthropic") {
		t.Error("third-party endpoints must not count as official")
	}
}

func TestModeFollowsExposureAndProtocol(t *testing.T) {
	reg := tools.CreateDefaultRegistry()
	client := NewClient(config.MCPServerConfig{Exposure: "direct", ToolExposure: []config.MCPExposureRule{{Tool: "search", Exposure: "deferred"}}}, false)
	direct := NewMCPToolWrapper(client, "docs", MCPTool{Name: "read"})
	reg.Register(direct)
	if DecideAndApply(reg, "", "anthropic") != tools.McpLoadingEager {
		t.Fatal("unexpected deferral")
	}
	search := NewMCPToolWrapper(client, "docs", MCPTool{Name: "search"})
	reg.Register(search)
	for _, tc := range []struct {
		url, protocol string
		mode          tools.McpLoadingMode
	}{
		{"", "openai", tools.McpLoadingDispatch}, {"", "openai-compat", tools.McpLoadingDispatch},
		{"https://proxy.example.com", "anthropic", tools.McpLoadingDispatch}, {"", "anthropic", tools.McpLoadingNative},
	} {
		if got := DecideAndApply(reg, tc.url, tc.protocol); got != tc.mode {
			t.Fatal(tc, got)
		}
		if !reg.CanInvokeDirect(direct) || reg.CanInvokeDirect(search) {
			t.Fatal("exposure changed with provider")
		}
	}
	before := reg.GetAllSchemas("anthropic")
	result := (&tools.ToolSearchTool{Registry: reg}).Execute(t.Context(), map[string]any{"query": "select:" + search.Name()})
	if result.IsError || !reg.CanInvokeDirect(search) || !reflect.DeepEqual(before, reg.GetAllSchemas("anthropic")) {
		t.Fatal("native discovery changed schema or failed", result)
	}
	DecideAndApply(reg, "", "openai")
	if reg.CanInvokeDirect(search) || !reg.CanInvokeDirect(direct) {
		t.Fatal("native discovery leaked into dispatch")
	}
	router := tools.McpCallTool{Registry: reg}
	if router.ResolveTarget(map[string]any{"server": "docs", "tool": "read"}) != nil || router.ResolveTarget(map[string]any{"server": "docs", "tool": "search"}) != search {
		t.Fatal("invalid dispatch routing")
	}
}

func TestMCPToolNamePrefixSanitizes(t *testing.T) {
	if got := MCPToolNamePrefix("chrome-devtools"); got != "mcp__chrome_devtools__" {
		t.Errorf("got %q", got)
	}
}
