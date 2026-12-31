package remote

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAppResourceAccess(t *testing.T) {
	const ui = "ui://test/app.html"
	const data = "data://reports/latest"
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	server.AddTool(&sdk.Tool{
		Name: "create_app", InputSchema: map[string]any{"type": "object"},
		Meta: sdk.Meta{"ui": map[string]any{"resourceUri": ui, "visibility": []string{"model"}}},
	}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		t.Error("app invoked a model-only tool")
		return &sdk.CallToolResult{}, nil
	})
	var reads atomic.Int32
	for _, uri := range []string{ui, data, "ui://test/other.html"} {
		server.AddResource(&sdk.Resource{Name: uri, URI: uri}, func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
			reads.Add(1)
			return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: uri, Text: "sample"}}}, nil
		})
	}
	ts := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil))
	defer ts.Close()
	manager := mcp.NewManager(true)
	defer manager.DisconnectAll()
	connected := manager.ConnectAll(t.Context(), []config.MCPServerConfig{{Name: "test", URL: ts.URL}})
	if len(connected.Tools) != 1 {
		t.Fatal(connected)
	}
	registry := tools.NewRegistry()
	registry.Register(connected.Tools[0].Tool)
	mcp.RegisterResourceTools(registry, manager)
	handle := mcpAppHandle{
		Registry: registry, SessionID: "session", MCPManager: manager,
		Checker: permissions.NewChecker(permissions.NewPathSandbox(mustGetwd(), true), permissions.NewRuleEngine(mustGetwd()), permissions.ModeDefault),
	}
	host := newRemoteMcpApps()
	host.Register(mcp.McpAppToolResult{ToolID: "app", McpApp: &mcp.McpApp{
		ServerName: "test", ToolName: "create_app", ResourceURI: ui,
	}}, handle)
	read := func(uri string, permission tools.PermissionHandler) (any, error) {
		return host.Request(t.Context(), mcp.McpAppRequest{
			AppID: "app", Method: "read_resource", Params: map[string]any{"uri": uri},
		}, handle, permission)
	}
	for _, uri := range []string{ui, data} {
		got, err := read(uri, nil)
		if err != nil || got.(*sdk.ReadResourceResult).Contents[0].URI != uri {
			t.Fatalf("read %s: %v %v", uri, got, err)
		}
	}
	if _, err := read("ui://test/other.html", nil); err == nil {
		t.Fatal("unregistered UI was accessible")
	}
	if _, err := manager.GetClient("test").ReadResource(t.Context(), ui); err == nil {
		t.Fatal("ordinary reader accessed UI")
	}
	if _, err := host.Request(t.Context(), mcp.McpAppRequest{
		AppID: "app", Method: "call_tool", Params: map[string]any{"name": "create_app"},
	}, handle, nil); err == nil || err.Error() != MCPAppToolUnavailable {
		t.Fatal(err)
	}
	handle.Checker.Policy = func(tool tools.Tool, args map[string]any) permissions.Decision {
		if tool.Name() != mcp.ResourceReadTool || tool.Category() != tools.CategoryRead || args["server"] != "test" || args["uri"] != data {
			t.Fatalf("unexpected resource policy check: %s %v", tool.Name(), args)
		}
		return permissions.Decision{Effect: permissions.Ask}
	}
	if _, err := read(data, func(context.Context, tools.PermissionRequest) int {
		registry.SetPolicy(tools.ToolPolicy{Exclude: map[string]bool{mcp.ResourceReadTool: true}})
		return int(permissionsResponseAllow)
	}); err == nil || err.Error() != MCPAppToolUnavailable {
		t.Fatal(err)
	}
	if _, err := read(ui, nil); err == nil || reads.Load() != 2 {
		t.Fatal(err, reads.Load())
	}
}
