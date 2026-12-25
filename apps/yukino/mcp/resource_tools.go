package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	ResourceListTool     = "McpResources"
	ResourceReadTool     = "McpReadResource"
	resourcePreviewBytes = 16 << 10
)

type ResourceArtifact struct {
	ID         string `json:"id"`
	ServerName string `json:"serverName"`
	URI        string `json:"uri"`
	MIMEType   string `json:"mimeType"`
	Bytes      int    `json:"bytes"`
	SHA256     string `json:"sha256"`
}

type ResourcePreview struct {
	Output        string             `json:"output"`
	IsError       bool               `json:"isError"`
	ContentBlocks []map[string]any   `json:"contentBlocks,omitempty"`
	Artifacts     []ResourceArtifact `json:"resourceArtifacts"`
}

type resourceTool struct {
	manager *Manager
	name    string
}

func RegisterResourceTools(registry *tools.Registry, manager *Manager) {
	for _, name := range []string{ResourceListTool, ResourceReadTool} {
		registry.RegisterBorrowed(&resourceTool{manager, name})
	}
}
func (t *resourceTool) Name() string                 { return t.name }
func (t *resourceTool) Category() tools.ToolCategory { return tools.CategoryRead }
func (t *resourceTool) Description() string {
	if t.name == ResourceListTool {
		return "List a connected MCP server's resources or URI templates. Resource URIs are provenance, never local filesystem destinations. Apps resources use the dedicated Apps host."
	}
	return "Read an MCP resource by server and URI, returning a bounded safe preview and host-owned full-content artifact. Does not execute resource content or fetch linked URLs. ui:// resources require the dedicated Apps host."
}
func (t *resourceTool) Schema() map[string]any {
	required := []string{"server"}
	props := map[string]any{"server": map[string]any{"type": "string"}}
	if t.name == ResourceListTool {
		props["templates"] = map[string]any{"type": "boolean"}
	} else {
		props["uri"] = map[string]any{"type": "string"}
		required = append(required, "uri")
	}
	return map[string]any{"name": t.name, "description": t.Description(), "input_schema": map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}}
}

func (t *resourceTool) Execute(ctx context.Context, args map[string]any) tools.ToolResult {
	fail := func(msg string) tools.ToolResult { return tools.ToolResult{IsError: true, Output: msg} }
	name, ok := args["server"].(string)
	if !ok || len(args) > 2 {
		return fail("Invalid MCP resource arguments")
	}
	client := t.manager.GetClient(name)
	if client == nil {
		return fail("MCP resources unavailable")
	}
	if t.name == ResourceListTool {
		templates, valid := args["templates"].(bool)
		if len(args) == 2 && !valid {
			return fail("Invalid MCP resource arguments")
		}
		output, err := client.listResources(ctx, templates)
		if err != nil {
			return fail(err.Error())
		}
		if client != t.manager.GetClient(name) {
			return fail("MCP resource access revoked")
		}
		return tools.ToolResult{Output: output}
	}
	uri, ok := args["uri"].(string)
	if !ok {
		return fail("Invalid MCP resource arguments")
	}
	execution, _ := tools.RuntimeContext(ctx)
	preview, err := t.manager.PreviewResource(ctx, name, uri, func(data []byte, mime string) (string, error) {
		return writeResource(execution.SessionID, data)
	})
	if err != nil {
		return fail(err.Error())
	}
	return tools.ToolResult{Output: preview.Output, ContentBlocks: preview.ContentBlocks}
}

func (c *Client) listResources(ctx context.Context, templates bool) (string, error) {
	items := []any{}
	cursor := ""
	size := 0
	seen := make(map[string]bool)
	for range maxResourcePages {
		if seen[cursor] {
			return "", errors.New("repeated MCP resource cursor")
		}
		seen[cursor] = true
		page, err := c.ListResourcePage(ctx, templates, cursor, maxListItems)
		if err != nil {
			return "", err
		}
		size += page.bytes
		if size > maxResourceBytes || len(items)+len(page.Items) > maxListItems {
			return "", errors.New("MCP resource listing exceeds limit")
		}
		items = append(items, page.Items...)
		cursor = page.NextCursor
		if cursor == "" {
			raw, err := json.Marshal(items)
			return string(raw), err
		}
	}
	return "", errors.New("Too many MCP resource pages")
}

func writeResource(sessionID string, data []byte) (string, error) {
	dir, err := storage.SessionPath(sessionID, "mcp-resources")
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	file, err := storage.OpenPrivateFile(filepath.Join(dir, id), os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return "", err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return id, nil
}

func (m *Manager) PreviewResource(ctx context.Context, server, uri string, save func([]byte, string) (string, error)) (*ResourcePreview, error) {
	client := m.GetClient(server)
	if client == nil {
		return nil, errors.New("MCP resources unavailable")
	}
	result, err := client.ReadBoundedResource(ctx, uri)
	if err != nil {
		return nil, err
	}
	if m.GetClient(server) != client {
		return nil, errors.New("MCP resource access revoked")
	}
	preview := &ResourcePreview{Artifacts: make([]ResourceArtifact, 0, len(result.Contents))}
	content := make([]mcp.Content, 0, len(result.Contents)*2)
	text := func(value string) { content = append(content, &mcp.TextContent{Text: value}) }
	budget := resourcePreviewBytes
	for _, item := range result.Contents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, mime := item.Blob, item.MIMEType
		if data == nil {
			data = []byte(item.Text)
			if mime == "" {
				mime = "text/plain"
			}
		} else if mime == "" {
			mime = "application/octet-stream"
		}
		id, err := save(data, mime)
		if err != nil {
			return nil, err
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(data))
		preview.Artifacts = append(preview.Artifacts, ResourceArtifact{id, server, item.URI, mime, len(data), hash})
		text(fmt.Sprintf("Resource %s; artifact %s; %s; %d bytes; sha256 %s", item.URI, id, mime, len(data), hash))
		switch {
		case item.Blob == nil:
			fragment := strings.ToValidUTF8(item.Text[:min(len(data), budget)], "�")
			if len(data) > budget {
				fragment += "\n[preview truncated; full content in host artifact]"
			}
			budget = max(0, budget-len(data))
			text(fragment)
		case strings.HasPrefix(mime, "image/") && len(data) <= resourcePreviewBytes:
			content = append(content, &mcp.ImageContent{Data: data, MIMEType: mime})
		default:
			text("[binary/image content stored in host artifact; not executed]")
		}
	}
	preview.Output, preview.ContentBlocks, err = mcpContentToToolOutput(ctx, content)
	if err != nil {
		return nil, err
	}
	if m.GetClient(server) != client {
		return nil, errors.New("MCP resource access revoked")
	}
	return preview, ctx.Err()
}
