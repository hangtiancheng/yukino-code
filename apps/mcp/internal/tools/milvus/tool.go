// Package milvus exposes the milvus_tool: an unrestricted passthrough to any
// Milvus RESTful API v2 endpoint.
package milvus

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

const (
	defaultPath    = "/v2/vectordb/collections/list"
	defaultTimeout = 30_000
)

// Input is the milvus_tool argument schema.
type Input struct {
	BaseURL   string            `json:"base_url,omitempty"`
	Path      string            `json:"path,omitempty"`
	Method    string            `json:"method,omitempty"`
	Body      map[string]any    `json:"body,omitempty"`
	Database  string            `json:"database,omitempty"`
	Token     string            `json:"token,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	TimeoutMS int               `json:"timeout_ms,omitempty"`
}

// Module returns the milvus tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "milvus",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.MilvusTool, handle)
		},
	}
}

func handle(ctx context.Context, _ *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	cfg := config.Load().Milvus
	base := strings.TrimRight(firstNonEmpty(in.BaseURL, cfg.URL), "/")
	path := in.Path
	if path == "" {
		path = defaultPath
	}
	method := in.Method
	if method == "" {
		method = "POST"
	}
	timeout := in.TimeoutMS
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if base == "" && !operations.IsAbsoluteHTTP(path) {
		return operations.ResultErr(tools.MilvusTool,
			errors.New("Connection is not configured. Set MILVUS_URL (or MILVUS_ADDRESS) or supply base_url.")), nil, nil
	}
	urlStr := operations.JoinURL(base, path)

	payload := map[string]any{}
	for k, v := range in.Body {
		payload[k] = v
	}
	dbName := firstNonEmpty(in.Database, cfg.Database)
	if dbName != "" {
		if _, exists := payload["dbName"]; !exists {
			payload["dbName"] = dbName
		}
	}

	headers := map[string]string{"Content-Type": "application/json", "Accept": "application/json"}
	bearer := firstNonEmpty(in.Token, cfg.Token)
	if bearer != "" {
		headers["Authorization"] = "Bearer " + bearer
	}
	headers = operations.MergeHeaders(headers, in.Headers)

	var bodyBytes []byte
	if method != "GET" {
		b, err := json.Marshal(payload)
		if err != nil {
			return operations.ResultErr(tools.MilvusTool, err), nil, nil
		}
		bodyBytes = b
	}

	res, err := operations.HTTPRequest{
		Method: method, URL: urlStr, Headers: headers, Body: bodyBytes, TimeoutMS: timeout,
	}.Do(ctx)
	if err != nil {
		return operations.ResultErr(tools.MilvusTool, err), nil, nil
	}
	data := operations.ParseJSONOrText(res.Body)
	milvusError := false
	if m, ok := data.(map[string]any); ok {
		if code, ok := m["code"].(float64); ok && code != 0 {
			milvusError = true
		}
	}
	out := operations.Result(map[string]any{"status_code": res.StatusCode, "data": data})
	if res.StatusCode < 200 || res.StatusCode >= 300 || milvusError {
		operations.WithError(out)
	}
	return out, nil, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
