// Package create_app exposes create_app. The host renders a self-contained HTML
// document inside the MCP App shell.
package create_app

import (
	"context"
	_ "embed"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/logger"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
)

// ResourceURI is the UI shell resource fetched by the host.
const ResourceURI = "ui://create-app/create-app.html"

const (
	resourceMIME = "text/html;profile=mcp-app"
	noUIFallback = "Agentic app delivered via the create_app UI; hosts without MCP Apps support cannot display it."
)

//go:embed shell.html
var shellHTML string

var resourceDomains = []string{
	"https://unpkg.com",
	"https://cdn.jsdelivr.net",
	"https://cdn.tailwindcss.com",
	"https://cdnjs.cloudflare.com",
	"https://esm.sh",
	"https://fonts.googleapis.com",
	"https://fonts.gstatic.com",
}

// Input is the create_app argument schema.
type Input struct {
	HTML  string `json:"html"`
	Title string `json:"title,omitempty"`
}

// Module returns the create_app tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "create_app",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.CreateApp, handle)
			server.AddResource(&mcp.Resource{
				URI:         ResourceURI,
				Name:        "Create App UI",
				Description: "Sandboxed shell that displays the create_app tool result as an interactive app.",
				MIMEType:    resourceMIME,
			}, readShell)
		},
	}
}

func handle(_ context.Context, _ *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	title := in.Title
	logger.Debug("create_app invoked", "bytes", len(in.HTML), "title", title)
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{
			Text: "Rendered interactive app \"" + title + "\". " + noUIFallback,
		}},
		StructuredContent: map[string]any{"title": title},
		Meta:              mcp.Meta{"html": in.HTML, "title": title},
	}, nil, nil
}

func readShell(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	return &mcp.ReadResourceResult{
		Contents: []*mcp.ResourceContents{{
			URI:      ResourceURI,
			MIMEType: resourceMIME,
			Text:     shellHTML,
			Meta: mcp.Meta{"ui": map[string]any{"csp": map[string]any{
				"resourceDomains": resourceDomains,
			}}},
		}},
	}, nil
}
