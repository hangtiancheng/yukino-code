// Package postgres exposes the postgres_tool: arbitrary PostgreSQL SQL with
// full connection privileges, including multi-statement batches.
package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

const connectTimeout = 10 * time.Second

// Module returns the postgres tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "postgres",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.PostgresTool, handle)
		},
	}
}

func handle(ctx context.Context, _ *mcp.CallToolRequest, in operations.SQLInput) (*mcp.CallToolResult, any, error) {
	rawURL, err := operations.RequireConnection(in.ConnectionURL, config.Load().Postgres.URL, "POSTGRES_URL")
	if err != nil {
		return operations.ResultErr(tools.PostgresTool, err), nil, nil
	}

	connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, err := pgconn.Connect(connectCtx, rawURL)
	if err != nil {
		return operations.ResultErr(tools.PostgresTool, err), nil, nil
	}
	defer conn.Close(context.Background())

	results, err := execute(ctx, conn, in.SQL, in.Params)
	if err != nil {
		return operations.ResultErr(tools.PostgresTool, err), nil, nil
	}
	return operations.Result(map[string]any{"results": results}), nil, nil
}

func execute(ctx context.Context, pg *pgconn.PgConn, sql string, params []any) ([]any, error) {
	types := pgtype.NewMap()
	if len(params) == 0 {
		batch := pg.Exec(ctx, sql)
		results := make([]any, 0, 1)
		for batch.NextResult() {
			result, err := readResult(batch.ResultReader(), types)
			if err != nil {
				_ = batch.Close()
				return nil, err
			}
			results = append(results, result)
		}
		return results, batch.Close()
	}

	// Text parameters with unspecified OIDs let PostgreSQL infer their types.
	values := make([][]byte, len(params))
	for i, param := range params {
		if param == nil {
			continue
		}
		text, err := prepareParameter(param)
		if err != nil {
			return nil, err
		}
		values[i] = []byte(text)
	}
	result, err := readResult(pg.ExecParams(ctx, sql, values, nil, nil, nil), types)
	if err != nil {
		return nil, err
	}
	return []any{result}, nil
}

func readResult(reader *pgconn.ResultReader, types *pgtype.Map) (map[string]any, error) {
	// ResultReader.Read copies the field descriptions only when it sees a row.
	columns := reader.FieldDescriptions()
	fields := make([]any, len(columns))
	for i, column := range columns {
		fields[i] = map[string]any{"name": column.Name, "data_type_id": column.DataTypeOID}
	}
	rows := make([]map[string]any, 0)
	for reader.NextRow() {
		row := make(map[string]any, len(columns))
		for i, raw := range reader.Values() {
			column := columns[i]
			value, err := decodeText(types, column.DataTypeOID, raw)
			if err != nil {
				_, _ = reader.Close()
				return nil, err
			}
			row[column.Name] = value
		}
		rows = append(rows, row)
	}
	tag, err := reader.Close()
	if err != nil {
		return nil, err
	}
	var command any
	if word, _, _ := strings.Cut(tag.String(), " "); word != "" {
		command = word
	}
	return map[string]any{"command": command, "row_count": rowCount(tag), "rows": rows, "fields": fields}, nil
}

func prepareParameter(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil
	case []any:
		entries := make([]string, len(v))
		for i, entry := range v {
			if entry == nil {
				entries[i] = "NULL"
				continue
			}
			text, err := prepareParameter(entry)
			if err != nil {
				return "", err
			}
			if _, nested := entry.([]any); nested {
				entries[i] = text
			} else {
				entries[i] = "\"" + strings.ReplaceAll(strings.ReplaceAll(text, "\\", "\\\\"), "\"", "\\\"") + "\""
			}
		}
		return "{" + strings.Join(entries, ",") + "}", nil
	case map[string]any:
		raw, err := json.Marshal(v)
		return string(raw), err
	default:
		return operations.JSONValueToString(v), nil
	}
}
