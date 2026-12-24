package mcp

import (
	"context"
	"regexp"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

// MCPToolNamePrefix is the common prefix for all tool names under a given
// server. Use this anywhere you filter tools by server; assembling the string
// by hand would skip sanitization.
func MCPToolNamePrefix(serverName string) string {
	return MCPToolPrefix + utils.MCPNameSegment(serverName) + MCPNameSep
}

func BuildMCPToolName(serverName, toolName string) string {
	return MCPToolNamePrefix(serverName) + utils.MCPNameSegment(toolName)
}

func compileExposure(cfg config.MCPServerConfig) func(string) string {
	type wildcard struct {
		pattern  *regexp.Regexp
		exposure string
	}
	var patterns []wildcard
	exact := make(map[string]string)
	for _, rule := range cfg.ToolExposure {
		if _, ok := exact[rule.Tool]; ok {
			continue
		}
		exact[rule.Tool] = rule.Exposure
		if strings.Contains(rule.Tool, "*") {
			pattern := strings.ReplaceAll(regexp.QuoteMeta(rule.Tool), "\\*", ".*")
			patterns = append(patterns, wildcard{regexp.MustCompile("^" + pattern + "$"), rule.Exposure})
		}
	}
	return func(name string) string {
		if e, ok := exact[name]; ok {
			return e
		}
		for _, p := range patterns {
			if p.pattern.MatchString(name) {
				return p.exposure
			}
		}
		return cfg.Exposure
	}
}

type MCPToolWrapper struct {
	exposure     string
	serverName   string
	originalName string
	description  string
	inputSchema  map[string]any
	client       *Client
}

func NewMCPToolWrapper(client *Client, serverName string, tool MCPTool) *MCPToolWrapper {
	var exposure string
	if client != nil && client.exposure != nil {
		exposure = client.exposure(tool.Name)
	}
	if exposure == "" {
		exposure = "deferred"
	}
	return &MCPToolWrapper{exposure: exposure,
		serverName:   serverName,
		originalName: tool.Name,
		description:  tool.Description,
		inputSchema:  tool.InputSchema,
		client:       client,
	}
}

func (w *MCPToolWrapper) Name() string {
	return BuildMCPToolName(w.serverName, w.originalName)
}

func (w *MCPToolWrapper) Description() string          { return w.description }
func (w *MCPToolWrapper) Category() tools.ToolCategory { return tools.CategoryCommand }
func (w *MCPToolWrapper) ShouldDefer() bool            { return w.exposure == "deferred" }

func (w *MCPToolWrapper) MCPExposure() string   { return w.exposure }
func (w *MCPToolWrapper) MCPServerName() string { return w.serverName }

// MCPInputSchema returns the original JSON schema. McpCall's argument coercion
// walks it layer by layer.
func (w *MCPToolWrapper) MCPInputSchema() map[string]any {
	if w.inputSchema == nil {
		return map[string]any{}
	}
	return w.inputSchema
}

func (w *MCPToolWrapper) Schema() map[string]any {
	return map[string]any{
		"name":         w.Name(),
		"description":  w.description,
		"input_schema": w.MCPInputSchema(),
	}
}

func (w *MCPToolWrapper) Execute(ctx context.Context, args map[string]any) tools.ToolResult {
	result, err := w.client.CallTool(ctx, w.originalName, args)
	if err != nil {
		log.Error(map[string]any{"err": err}, "mcp operation failed")
		return tools.ToolResult{Output: "MCP tool error: " + utils.AsErrorString(err), IsError: true}
	}
	return result
}

var _ tools.MCPTool = (*MCPToolWrapper)(nil)
