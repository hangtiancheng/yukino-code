// Package operations provides shared backend result and connection helpers.
package operations

import (
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Result builds the unified success envelope: a JSON text block plus the same
// payload as structuredContent. It mirrors operationResult in the TypeScript
// build, round-tripping through JSON so the text and structured forms agree.
func Result(data any) *mcp.CallToolResult {
	text, err := json.Marshal(data)
	if err != nil {
		return ResultErr("operation", fmt.Errorf("failed to serialize result: %w", err))
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: string(text)}},
		StructuredContent: json.RawMessage(text),
	}
}

// ResultErr builds the unified error envelope: a single text block prefixed
// with the tool name and IsError set. It mirrors operationError.
func ResultErr(name string, err error) *mcp.CallToolResult {
	msg := fmt.Sprintf("%s failed: %s", name, errMessage(err))
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
		IsError: true,
	}
}

// WithError returns res with IsError set, mirroring `{...result, isError:true}`.
func WithError(res *mcp.CallToolResult) *mcp.CallToolResult {
	res.IsError = true
	return res
}

// RequireConnection resolves a connection URL from a per-call override or the
// configured value, erroring when neither is set. It mirrors
// requireConnection.
func RequireConnection(override, configured, configField string) (string, error) {
	url := override
	if url == "" {
		url = configured
	}
	if url == "" {
		return "", fmt.Errorf("Connection is not configured. Set %s or supply connection_url.", configField)
	}
	return url, nil
}

func errMessage(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// SQLInput is the shared MySQL and PostgreSQL argument schema, including a connection URL override.
type SQLInput struct {
	ConnectionURL string `json:"connection_url,omitempty"`
	SQL           string `json:"sql"`
	Params        []any  `json:"params,omitempty"`
}
