package mcp

import (
	"context"
	"encoding/base64"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/images"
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
			output, blocks, err := mcpContentToToolOutput(t.Context(), tc.items)
			if err != nil {
				t.Fatal(err)
			}
			if output != tc.output || !reflect.DeepEqual(blocks, tc.blocks) {
				t.Fatal(output, blocks)
			}
		})
	}
}

func TestContentImageConversionAndFailure(t *testing.T) {
	gif, err := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==")
	if err != nil {
		t.Fatal(err)
	}
	padding := make([]byte, images.MaxImageBytesPassthrough+1)
	output, blocks, err := mcpContentToToolOutput(t.Context(), []mcp.Content{
		&mcp.ImageContent{MIMEType: "image/gif", Data: append(gif, padding...)},
		&mcp.TextContent{Text: "caption"},
		&mcp.ImageContent{MIMEType: "image/png", Data: padding},
	})
	if err != nil {
		t.Fatal(err)
	}
	const note = "[note: an image returned by the tool was too large and was dropped]"
	if output != "[Image: image/png]\ncaption\n"+note || len(blocks) != 3 || blocks[1]["text"] != "caption" || blocks[2]["text"] != note {
		t.Fatalf("unexpected output %q with %d blocks", output, len(blocks))
	}
	if source, ok := blocks[0]["source"].(map[string]any); !ok || source["media_type"] != "image/png" {
		t.Fatal("missing converted PNG")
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

func TestAnimatedWebPContentAndCancellation(t *testing.T) {
	data, err := os.ReadFile("../images/testdata/animated.webp")
	if err != nil {
		t.Fatal(err)
	}
	items := []mcp.Content{&mcp.ImageContent{MIMEType: "image/webp", Data: append(data, make([]byte, images.MaxImageBytesPassthrough)...)}}
	output, blocks, err := mcpContentToToolOutput(t.Context(), items)
	if err != nil || output != "[Image: image/jpeg]" || len(blocks) != 1 {
		t.Fatal(output, err)
	}
	if source, ok := blocks[0]["source"].(map[string]any); !ok || source["media_type"] != "image/jpeg" {
		t.Fatal("missing converted JPEG")
	}

	ctx, cancel := context.WithCancelCause(t.Context())
	reason := errors.New("tool canceled")
	cancel(reason)
	output, blocks, err = mcpContentToToolOutput(ctx, items)
	if !errors.Is(err, reason) || output != "" || blocks != nil {
		t.Fatal(output, err)
	}
}
