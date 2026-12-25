package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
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
