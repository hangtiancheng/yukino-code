// Package clickhouse exposes the clickhouse_tool: arbitrary ClickHouse SQL
// over the HTTP interface.
package clickhouse

import (
	"context"
	"encoding/base64"
	"net/url"
	"regexp"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

const defaultTimeout = 30_000

var jsonFormatRE = regexp.MustCompile(`(?i)^JSON`)

// Input is the clickhouse_tool argument schema.
type Input struct {
	ConnectionURL string            `json:"connection_url,omitempty"`
	SQL           string            `json:"sql"`
	Params        map[string]any    `json:"params,omitempty"`
	Settings      map[string]any    `json:"settings,omitempty"`
	Database      string            `json:"database,omitempty"`
	Format        string            `json:"format,omitempty"`
	Data          *string           `json:"data,omitempty"`
	DataBase64    *string           `json:"data_base64,omitempty"`
	User          string            `json:"user,omitempty"`
	Password      *string           `json:"password,omitempty"`
	APIKey        string            `json:"api_key,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	Stacktrace    bool              `json:"stacktrace,omitempty"`
	TimeoutMS     int               `json:"timeout_ms,omitempty"`
}

// Module returns the clickhouse tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "clickhouse",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.Clickhouse, handle)
		},
	}
}

func handle(ctx context.Context, _ *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	cfg := config.Load().Clickhouse
	base, err := operations.RequireConnection(in.ConnectionURL, cfg.URL, "CLICKHOUSE_URL")
	if err != nil {
		return operations.ResultErr(tools.Clickhouse, err), nil, nil
	}
	base = strings.TrimRight(base, "/")

	user := firstNonEmpty(in.User, cfg.Username)
	password := cfg.Password
	if in.Password != nil {
		password = *in.Password
	}
	database := firstNonEmpty(in.Database, cfg.Database)
	format := in.Format
	if format == "" {
		format = "JSON"
	}
	timeout := in.TimeoutMS
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	parsed, err := url.Parse(base)
	if err != nil {
		return operations.ResultErr(tools.Clickhouse, err), nil, nil
	}
	query := parsed.Query()
	if database != "" {
		query.Set("database", database)
	}
	for _, k := range operations.SortedKeys(in.Params) {
		query.Set("param_"+k, operations.JSONValueToString(in.Params[k]))
	}
	for _, k := range operations.SortedKeys(in.Settings) {
		query.Set(k, operations.JSONValueToString(in.Settings[k]))
	}
	query.Set("default_format", format)
	if in.Stacktrace {
		query.Set("stacktrace", "1")
	}

	headers := map[string]string{}
	// Send credentials through exactly one channel: ClickHouse rejects requests
	// carrying them in both the query string and the Authorization header.
	if in.APIKey != "" {
		headers["X-ClickHouse-Key"] = in.APIKey
		if user != "" {
			headers["X-ClickHouse-User"] = user
		}
	} else if user != "" || password != "" {
		headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
	}
	headers = operations.MergeHeaders(headers, in.Headers)

	var body []byte
	if in.Data != nil || in.DataBase64 != nil {
		// INSERT-style: query in the URL, data in the body.
		query.Set("query", in.SQL)
		if in.DataBase64 != nil {
			body = operations.DecodeBase64(*in.DataBase64)
		} else {
			body = []byte(*in.Data)
			headers["Content-Type"] = "text/plain; charset=utf-8"
		}
	} else {
		body = []byte(in.SQL)
		headers["Content-Type"] = "text/plain; charset=utf-8"
	}
	parsed.RawQuery = query.Encode()

	res, err := operations.HTTPRequest{
		Method: "POST", URL: parsed.String(), Headers: headers, Body: body, TimeoutMS: timeout,
	}.Do(ctx)
	if err != nil {
		return operations.ResultErr(tools.Clickhouse, err), nil, nil
	}

	text := strings.TrimPrefix(operations.DecodeUTF8(res.Body), "\ufeff")
	var data any = text
	if jsonFormatRE.MatchString(format) && strings.TrimSpace(text) != "" {
		data = operations.ParseJSONOrText(res.Body)
	}
	out := operations.Result(map[string]any{"status_code": res.StatusCode, "format": format, "data": data})
	if res.StatusCode < 200 || res.StatusCode >= 300 {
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
