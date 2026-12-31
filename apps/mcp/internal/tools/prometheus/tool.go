// Package prometheus exposes the prometheus_tool: an unrestricted HTTP
// passthrough to any Prometheus endpoint.
package prometheus

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

const (
	defaultPath    = "/api/v1/alerts"
	defaultTimeout = 30_000
)

// Input is the prometheus_tool argument schema.
type Input struct {
	BaseURL   string            `json:"base_url,omitempty"`
	Path      string            `json:"path,omitempty"`
	Method    string            `json:"method,omitempty"`
	Params    map[string]any    `json:"params,omitempty"`
	Body      json.RawMessage   `json:"body,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	TimeoutMS int               `json:"timeout_ms,omitempty"`
}

// Module returns the prometheus tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "prometheus",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.Prometheus, handle)
		},
	}
}

func handle(ctx context.Context, _ *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	cfg := config.Load().Prometheus
	path := in.Path
	if path == "" {
		path = defaultPath
	}
	method := in.Method
	if method == "" {
		method = "GET"
	}
	timeout := in.TimeoutMS
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	outcome, err := operations.RunHTTPPassthrough(ctx, cfg.BaseURL, "PROMETHEUS_BASE_URL",
		operations.HTTPPassthroughAuth{Token: cfg.Token, Username: cfg.Username, Password: cfg.Password},
		operations.HTTPPassthroughRequest{
			BaseURL:   in.BaseURL,
			Path:      path,
			Method:    method,
			Params:    in.Params,
			Body:      in.Body,
			Headers:   in.Headers,
			TimeoutMS: timeout,
		},
		func(payload any) bool {
			m, ok := payload.(map[string]any)
			if !ok {
				return false
			}
			s, _ := m["status"].(string)
			return s == "error"
		})
	if err != nil {
		return operations.ResultErr(tools.Prometheus, err), nil, nil
	}
	res := operations.Result(map[string]any{"status_code": outcome.StatusCode, "data": outcome.Data})
	if outcome.IsError {
		operations.WithError(res)
	}
	return res, nil, nil
}
