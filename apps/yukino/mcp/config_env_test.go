package mcp

import (
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"testing"
)

func TestHTTPHeadersUseExpandedServerEnvironment(t *testing.T) {
	env := map[string]string{"HOST_TOKEN": "example", "TENANT": "host"}
	cfg, err := ExpandMCPServerConfigEnvironment(config.MCPServerConfig{
		Name: "demo", URL: "https://example.com/$TENANT/mcp", Env: map[string]string{"TENANT": "server", "API_KEY": "$HOST_TOKEN"}, Headers: map[string]string{"Authorization": "Bearer $API_KEY"},
	}, env)
	if err != nil || cfg.URL != "https://example.com/server/mcp" || cfg.Headers["Authorization"] != "Bearer example" || env["TENANT"] != "host" {
		t.Fatal("unexpected MCP expansion", err)
	}
}

func TestRejectSSETransport(t *testing.T) {
	if err := config.ValidateMCPServers([]config.MCPServerConfig{{Name: "demo", Transport: "sse", URL: "https://example.com/sse"}}); err == nil {
		t.Fatal("accepted unsupported transport")
	}
}
