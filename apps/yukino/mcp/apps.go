package mcp

import "encoding/json"

// MCP Apps payloads exchanged with browser hosts. The reference validates
// these with zod; the Go wire format keeps the same field names and nesting.

type McpApp struct {
	ServerName  string         `json:"serverName"`
	ToolName    string         `json:"toolName"`
	ResourceURI string         `json:"resourceUri"`
	Arguments   map[string]any `json:"arguments"`
	Result      any            `json:"result"`
}

type McpAppToolResult struct {
	ToolID   string  `json:"toolId"`
	ToolName string  `json:"toolName"`
	Output   string  `json:"output"`
	IsError  bool    `json:"isError"`
	Elapsed  float64 `json:"elapsed"`
	McpApp   *McpApp `json:"mcpApp"`
}

type McpAppRequest struct {
	RequestID string         `json:"requestId"`
	AppID     string         `json:"appId"`
	Method    string         `json:"method"`
	Params    map[string]any `json:"params"`
}

func ParseAppRequest(raw []byte) (McpAppRequest, bool) {
	var input map[string]any
	if json.Unmarshal(raw, &input) != nil {
		return McpAppRequest{}, false
	}
	id, hasID := input["requestId"].(string)
	app, hasApp := input["appId"].(string)
	method, _ := input["method"].(string)
	params, _ := input["params"].(map[string]any)
	if !hasID || !hasApp || params == nil {
		return McpAppRequest{}, false
	}
	request := McpAppRequest{RequestID: id, AppID: app, Method: method}
	switch method {
	case "read_resource":
		uri, ok := params["uri"].(string)
		if !ok {
			return McpAppRequest{}, false
		}
		request.Params = map[string]any{"uri": uri}
	case "call_tool":
		name, ok := params["name"].(string)
		if !ok {
			return McpAppRequest{}, false
		}
		request.Params = map[string]any{"name": name}
		if arguments, exists := params["arguments"]; exists {
			if _, ok := arguments.(map[string]any); !ok {
				return McpAppRequest{}, false
			}
			request.Params["arguments"] = arguments
		}
	default:
		return McpAppRequest{}, false
	}
	return request, true
}
