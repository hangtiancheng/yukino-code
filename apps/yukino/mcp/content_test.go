package mcp

import (
	"encoding/base64"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestContentToToolOutput(t *testing.T) {
	text := func(s string) *mcp.TextContent { return &mcp.TextContent{Text: s} }
	data := []byte("\x89PNG\r\n\x1a\nmcp-image")
	png := &mcp.ImageContent{MIMEType: "image/png", Data: data}
	block := map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": base64.StdEncoding.EncodeToString(data)}}
	for _, tc := range []struct {
		name   string
		items  []mcp.Content
		output string
		blocks []map[string]any
	}{
		{"plain", []mcp.Content{text("hello"), text("world")}, "hello\nworld", nil},
		{"mixed", []mcp.Content{text("screenshot below"), png}, "screenshot below\n[Image: image/png]", []map[string]any{{"type": "text", "text": "screenshot below"}, block}},
		{"image", []mcp.Content{png}, "[Image: image/png]", []map[string]any{block}},
		{"unsupported", []mcp.Content{&mcp.ImageContent{MIMEType: "image/tiff", Data: data}}, "[Unsupported image: image/tiff]", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, blocks := mcpContentToToolOutput(t.Context(), tc.items)
			if output != tc.output || !reflect.DeepEqual(blocks, tc.blocks) {
				t.Fatal(output, blocks)
			}
		})
	}
}

func TestExpandMCPServerEnvironment(t *testing.T) {
	env := map[string]string{"BIN": "/opt/mcp", "TOKEN": "secret"}
	before := maps.Clone(env)
	cfg := config.MCPServerConfig{Command: "${BIN}/server", Args: []string{"--token", "$TOKEN", "${MODE:-safe}"}, Env: map[string]string{"AUTH": "Bearer ${TOKEN}"}}
	out, err := ExpandMCPServerConfigEnvironment(cfg, env)
	if err != nil || out.Command != "/opt/mcp/server" || !slices.Equal(out.Args, []string{"--token", "secret", "safe"}) || out.Env["AUTH"] != "Bearer secret" || cfg.Args[1] != "$TOKEN" || cfg.Env["AUTH"] != "Bearer ${TOKEN}" {
		t.Fatal(out, err)
	}
	out, err = ExpandMCPServerConfigEnvironment(config.MCPServerConfig{URL: "https://${HOST:-example.com}/mcp", Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"}}, env)
	if err != nil || out.URL != "https://example.com/mcp" || out.Headers["Authorization"] != "Bearer secret" || !maps.Equal(env, before) {
		t.Fatal(out, err)
	}
	if _, err = ExpandMCPServerConfigEnvironment(config.MCPServerConfig{Command: "${MISSING}"}, env); err == nil || !strings.Contains(err.Error(), "MISSING") {
		t.Fatal(err)
	}
}
