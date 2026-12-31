package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestServerNameCollisionBeforeConnection(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	manager := NewManager(false)
	defer manager.DisconnectAll()
	first := config.MCPServerConfig{Name: "my-server", URL: server.URL}
	alias := config.MCPServerConfig{Name: "my.server", URL: server.URL}
	check := func(result ConnectResult) {
		t.Helper()
		if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Error, "collision") || len(result.Tools) != 0 || attempts.Load() != 0 {
			t.Fatalf("expected collision before connection, got %+v, attempts %d", result, attempts.Load())
		}
	}
	check(manager.ConnectAll(t.Context(), []config.MCPServerConfig{first, alias}))
	check(manager.ConnectAll(t.Context(), []config.MCPServerConfig{first, first}))
	if len(manager.States()) != 0 {
		t.Fatal("partially registered ambiguous batch")
	}
	disabled := false
	first.Enabled = &disabled
	manager.ConnectAll(t.Context(), []config.MCPServerConfig{first})
	check(manager.ConnectAll(t.Context(), []config.MCPServerConfig{alias}))
	check(manager.ReconnectAll(t.Context(), []config.MCPServerConfig{first, alias}))
	if states := manager.States(); len(states) != 1 || states[0].Name != first.Name {
		t.Fatal(states)
	}
}

func BenchmarkRejectServerNameCollision(b *testing.B) {
	manager := NewManager(false)
	configs := []config.MCPServerConfig{{Name: "my-server"}, {Name: "my.server"}}
	for b.Loop() {
		manager.ConnectAll(b.Context(), configs)
	}
}

func serveTools(t *testing.T, names ...string) string {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, &mcp.ServerOptions{PageSize: 1})
	for _, name := range names {
		server.AddTool(&mcp.Tool{Name: name, InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{}, nil
		})
	}
	ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestRejectToolNameCollisionAcrossPages(t *testing.T) {
	url := serveTools(t, "read.data", "read-data")

	manager := NewManager(false)
	defer manager.DisconnectAll()
	result := manager.ConnectAll(t.Context(), []config.MCPServerConfig{{Name: "test", URL: url}})
	if len(result.Errors) != 1 || len(result.Tools) != 0 || manager.GetClient("test") != nil {
		t.Fatalf("published ambiguous tools: %+v", result)
	}
}

func TestRejectToolCollisionBetweenServers(t *testing.T) {
	first := config.MCPServerConfig{Name: "a", URL: serveTools(t, "b__c")}
	second := config.MCPServerConfig{Name: "a__b", URL: serveTools(t, "unrelated", "c")}
	manager := NewManager(false)
	defer manager.DisconnectAll()
	result := manager.ConnectAll(t.Context(), []config.MCPServerConfig{first, second})
	if len(result.Errors) != 1 || result.Errors[0].ServerName != second.Name || len(result.Tools) != 1 || result.Tools[0].ServerName != first.Name {
		t.Fatalf("unexpected publication: %+v", result)
	}
	original := manager.GetClient(first.Name)
	retry := manager.ConnectAll(t.Context(), []config.MCPServerConfig{second})
	if len(retry.Errors) != 1 || len(retry.Tools) != 0 || manager.GetClient(second.Name) != nil || original == nil || manager.GetClient(first.Name) != original {
		t.Fatalf("retry replaced the original route: %+v", retry)
	}
}
