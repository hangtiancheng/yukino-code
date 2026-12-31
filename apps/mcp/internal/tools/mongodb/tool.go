// Package mongodb exposes the mongodb_tool: arbitrary MongoDB database
// commands with full connection privileges.
package mongodb

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

const serverSelectionTimeout = 10 * time.Second

// Input holds the connection settings. The ordered command is decoded from the request.
type Input struct {
	ConnectionURL string `json:"connection_url,omitempty"`
	Database      string `json:"database,omitempty"`
}

// Module returns the mongodb tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "mongodb",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.MongoDBTool, handle)
		},
	}
}

func handle(ctx context.Context, req *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	cfg := config.Load().MongoDB
	rawURL, err := operations.RequireConnection(in.ConnectionURL, cfg.URL, "MONGODB_URL")
	if err != nil {
		return operations.ResultErr(tools.MongoDBTool, err), nil, nil
	}
	clientOpts := options.Client().ApplyURI(rawURL).SetServerSelectionTimeout(serverSelectionTimeout)
	client, err := mongo.Connect(clientOpts)
	if err != nil {
		return operations.ResultErr(tools.MongoDBTool, err), nil, nil
	}
	defer func() { _ = client.Disconnect(context.Background()) }()

	dbName := in.Database
	if dbName == "" {
		dbName = cfg.Database
	}
	if dbName == "" {
		dbName = databaseFromURL(rawURL)
	}

	command, err := parseCommand(req)
	if err != nil {
		return operations.ResultErr(tools.MongoDBTool, err), nil, nil
	}

	result := client.Database(dbName).RunCommand(ctx, command)
	if err := result.Err(); err != nil {
		return operations.ResultErr(tools.MongoDBTool, err), nil, nil
	}
	var response bson.D
	if err := result.Decode(&response); err != nil {
		return operations.ResultErr(tools.MongoDBTool, err), nil, nil
	}
	extJSON, err := bson.MarshalExtJSON(response, true, false)
	if err != nil {
		return operations.ResultErr(tools.MongoDBTool, err), nil, nil
	}
	var data any
	if err := json.Unmarshal(extJSON, &data); err != nil {
		return operations.ResultErr(tools.MongoDBTool, err), nil, nil
	}
	return operations.Result(map[string]any{"data": data}), nil, nil
}

func parseCommand(req *mcp.CallToolRequest) (bson.D, error) {
	// Re-encoding a map would sort the fields, but MongoDB requires the command name first.
	var original map[string]json.RawMessage
	if err := json.Unmarshal(req.Params.Arguments, &original); err != nil {
		return nil, err
	}
	var command bson.D
	err := bson.UnmarshalExtJSON(original["command"], false, &command)
	return command, err
}

// databaseFromURL extracts the database name from a mongodb:// connection
// string path, defaulting to "test" (the MongoDB driver default) when absent.
func databaseFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "test"
	}
	name := strings.TrimPrefix(u.Path, "/")
	if idx := strings.IndexByte(name, '?'); idx >= 0 {
		name = name[:idx]
	}
	if name == "" {
		return "test"
	}
	return name
}
