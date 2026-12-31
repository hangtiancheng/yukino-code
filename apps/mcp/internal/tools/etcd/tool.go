// Package etcd exposes the etcd_tool: an unrestricted passthrough to any etcd
// v3 JSON-gateway endpoint with automatic base64 key/value handling.
package etcd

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
	defaultPath    = "/v3/kv/range"
	defaultTimeout = 30_000
)

// Input is the etcd_tool argument schema.
type Input struct {
	BaseURL   string            `json:"base_url,omitempty"`
	Path      string            `json:"path,omitempty"`
	Method    string            `json:"method,omitempty"`
	Body      map[string]any    `json:"body,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	RawBase64 bool              `json:"raw_base64,omitempty"`
	TimeoutMS int               `json:"timeout_ms,omitempty"`
}

// Module returns the etcd tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "etcd",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.EtcdTool, handle)
		},
	}
}

func handle(ctx context.Context, _ *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	base := strings.TrimRight(coalesce(in.BaseURL, config.Load().Etcd.URL), "/")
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
		return operations.ResultErr(tools.EtcdTool,
			errors.New("Connection is not configured. Set ETCD_URL (or ETCD_ENDPOINTS) or supply base_url.")), nil, nil
	}

	urlStr := operations.JoinURL(base, path)
	payload := any(in.Body)
	if in.Body == nil {
		payload = map[string]any{}
	}
	if !in.RawBase64 {
		payload = encodeRequestBytes(payload)
	}

	headers := operations.MergeHeaders(map[string]string{"Content-Type": "application/json"}, in.Headers)

	var bodyBytes []byte
	if method != "GET" {
		b, err := json.Marshal(payload)
		if err != nil {
			return operations.ResultErr(tools.EtcdTool, err), nil, nil
		}
		bodyBytes = b
	}

	res, err := operations.HTTPRequest{
		Method: method, URL: urlStr, Headers: headers, Body: bodyBytes, TimeoutMS: timeout,
	}.Do(ctx)
	if err != nil {
		return operations.ResultErr(tools.EtcdTool, err), nil, nil
	}
	data := operations.ParseJSONOrText(res.Body)
	if !in.RawBase64 {
		data = decodeResponseBytes(data)
	}
	out := operations.Result(map[string]any{"status_code": res.StatusCode, "data": data})
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		operations.WithError(out)
	}
	return out, nil, nil
}

func coalesce(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
