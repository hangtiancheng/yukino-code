// Package redis exposes the redis_tool: arbitrary Redis command batches on one
// dedicated connection.
package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

const connectTimeout = 10 * time.Second

// Input is the redis_tool argument schema.
type Input struct {
	ConnectionURL string     `json:"connection_url,omitempty"`
	Commands      [][]string `json:"commands"`
}

// Module returns the redis tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "redis",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.RedisTool, handle)
		},
	}
}

func handle(ctx context.Context, _ *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	results := make([]any, 0, len(in.Commands))
	fail := func(err error) (*mcp.CallToolResult, any, error) {
		data := map[string]any{
			"error":                fmt.Sprintf("%s failed: %s", tools.RedisTool, err.Error()),
			"results":              results,
			"failed_command_index": len(results),
		}
		return operations.WithError(operations.Result(data)), nil, nil
	}

	rawURL, err := operations.RequireConnection(in.ConnectionURL, config.Load().Redis.URL, "REDIS_URL")
	if err != nil {
		return fail(err)
	}
	opts, err := goredis.ParseURL(rawURL)
	if err != nil {
		return fail(err)
	}
	opts.DialTimeout = connectTimeout
	opts.ReadTimeout = -1
	opts.WriteTimeout = -1
	// In go-redis, zero selects the default retries. Retrying arbitrary writes
	// after a connection failure can execute them twice.
	opts.MaxRetries = -1

	client := goredis.NewClient(opts)
	defer client.Close()
	conn := client.Conn()
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()

	for _, command := range in.Commands {
		args := make([]any, len(command))
		for i, arg := range command {
			args[i] = arg
		}
		cmd := conn.Do(ctx, args...)
		// A nil bulk reply (e.g. GET of a missing key) is a successful Redis
		// result, represented as null in the TypeScript tool.
		if cmd.Err() != nil && cmd.Err() != goredis.Nil {
			return fail(cmd.Err())
		}
		value, hasError := normalizeReply(cmd.Val())
		results = append(results, value)
		if hasError {
			return operations.WithError(operations.Result(map[string]any{
				"results": results, "failed_command_index": len(results) - 1,
			})), nil, nil
		}
	}
	return operations.Result(map[string]any{"results": results}), nil, nil
}

func normalizeReply(value any) (any, bool) {
	switch reply := value.(type) {
	case error:
		return map[string]any{"name": "Error", "message": reply.Error()}, true
	case []any:
		out := make([]any, len(reply))
		hasError := false
		for i, entry := range reply {
			var failed bool
			out[i], failed = normalizeReply(entry)
			hasError = hasError || failed
		}
		return out, hasError
	case map[any]any:
		out := make(map[string]any, len(reply))
		hasError := false
		for key, entry := range reply {
			normalized, failed := normalizeReply(entry)
			out[fmt.Sprint(key)] = normalized
			hasError = hasError || failed
		}
		return out, hasError
	default:
		return value, false
	}
}
