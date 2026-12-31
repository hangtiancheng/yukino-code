package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestResourcePageUsesSessionScopedCursors(t *testing.T) {
	ctx := t.Context()
	impl := &mcp.Implementation{Name: "test", Version: "1"}
	server := mcp.NewServer(impl, nil)
	handler := func(_ context.Context, request *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		uri := request.Params.URI
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, Text: "sample"}}}, nil
	}
	for _, name := range []string{"a", "b", "c"} {
		server.AddResource(&mcp.Resource{URI: "file:///" + name, Name: name}, handler)
	}
	server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "item", URITemplate: "file:///item/{id}"}, handler)
	a, b := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := NewClient(config.MCPServerConfig{Name: "test"}, false)
	client.session, err = mcp.NewClient(impl, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect()
	list := func(templates bool, cursor string, limit int) resourcePage {
		t.Helper()
		got, err := client.ListResourcePage(ctx, templates, cursor, limit)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := list(false, "", 1)
	if len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatal(first)
	}
	if _, err := client.ListResourcePage(ctx, true, first.NextCursor, 2); err == nil {
		t.Fatal("resource cursor accepted for templates")
	}
	rest := list(false, first.NextCursor, 2)
	if len(rest.Items) != 2 || rest.NextCursor != "" {
		t.Fatal(rest)
	}
	if _, err := client.ListResourcePage(ctx, false, first.NextCursor, 2); err == nil {
		t.Fatal("cursor reused")
	}
	if got := list(true, "", 10); len(got.Items) != 1 {
		t.Fatal(got)
	}
	if result, err := client.ReadBoundedResource(ctx, "file:///a"); err != nil || result.Contents[0].Text != "sample" {
		t.Fatal(result, err)
	}
	for _, mode := range []string{"hidden", "code-mode"} {
		client.config.Exposure = mode
		if _, err := client.ReadBoundedResource(ctx, "file:///a"); err == nil {
			t.Fatal(mode)
		}
		if _, err := client.ListResourcePage(ctx, false, "", 1); err == nil {
			t.Fatal(mode)
		}
	}
	client.config.Exposure = "direct"
	pending := list(false, "", 1)
	client.Disconnect()
	if len(client.pages) != 0 {
		t.Fatal("retained cursor on disconnect")
	}
	if _, err := client.ListResourcePage(ctx, false, pending.NextCursor, 2); err == nil {
		t.Fatal("cursor survived disconnect")
	}
}

func TestResourceBounds(t *testing.T) {
	client := NewClient(config.MCPServerConfig{}, false)
	if _, err := client.splitPage(resourcePage{Items: []any{1, 2}, bytes: maxResourceBytes + 1}, 1); err == nil {
		t.Fatal("retained oversized page")
	}
	for _, limit := range []int{0, maxListItems + 1} {
		if _, err := client.ListResourcePage(t.Context(), false, "", limit); err == nil || !strings.Contains(err.Error(), "pagination") {
			t.Fatal(err)
		}
	}
	if _, err := client.ReadBoundedResource(t.Context(), strings.Repeat("a", 8193)); err == nil || !strings.Contains(err.Error(), "URI") {
		t.Fatal(err)
	}
}

func TestResourceToolsAndArtifactPersistence(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	defer storage.CloseDatabase()
	ctx := tools.WithExecutionContext(t.Context(), tools.ExecutionContext{SessionID: "test-session"})
	impl := &mcp.Implementation{Name: "test", Version: "1"}
	server := mcp.NewServer(impl, nil)
	const uri = "file:///untrusted/server.txt"
	payload := strings.Repeat("雪", 7000)
	server.AddResource(&mcp.Resource{Name: "test", URI: uri}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, Text: payload}, {URI: "data://binary", Blob: []byte{1, 2, 3}}}}, nil
	})
	a, b := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	mgr := NewManager(false)
	client := NewClient(config.MCPServerConfig{Name: "test"}, false)
	client.session, err = mcp.NewClient(impl, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect()
	mgr.clients["test"] = client
	registry := tools.NewRegistry()
	RegisterResourceTools(registry, mgr)
	list, read := registry.Get(ResourceListTool), registry.Get(ResourceReadTool)
	if result := list.Execute(ctx, map[string]any{"server": "test"}); result.IsError || !strings.Contains(result.Output, uri) {
		t.Fatal(result)
	}
	for _, args := range []map[string]any{{"server": "none"}, {"server": "test", "uri": "ui://app"}, {"server": "test", "uri": uri, "other": true}} {
		if result := read.Execute(ctx, args); !result.IsError {
			t.Fatal(result)
		}
	}
	result := read.Execute(ctx, map[string]any{"server": "test", "uri": uri})
	if result.IsError || !strings.Contains(result.Output, "preview truncated") || !strings.Contains(result.Output, "binary/image content") || strings.Contains(result.Output, payload) {
		t.Fatalf("invalid preview %.300s", result.Output)
	}
	dir, _ := storage.SessionPath("test-session", "mcp-resources")
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	sizes := map[int]bool{}
	for _, file := range files {
		data, err := storage.ReadPrivateFileSync(filepath.Join(dir, file.Name()))
		if err != nil {
			t.Fatal(err)
		}
		sizes[len(data)] = true
	}
	if !sizes[len(payload)] || !sizes[3] {
		t.Fatal(sizes)
	}
	var batch session.PendingArtifacts
	preview, err := mgr.PreviewResource(ctx, "test", uri, batch.Add)
	if err != nil || len(preview.Artifacts) != 2 {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	raw, _ := json.Marshal(map[string]any{"source": map[string]any{"type": "artifact", "artifactId": preview.Artifacts[0].ID}})
	if err := batch.SaveMessage(cwd, "sdk", session.Message{Role: "system", Type: "mcp_resource", Content: string(raw), Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Open(cwd, "sdk"); err != nil {
		t.Fatal(err)
	}
	client.config.Exposure = "hidden"
	if !read.Execute(ctx, map[string]any{"server": "test", "uri": uri}).IsError {
		t.Fatal("hidden resource returned")
	}
}
