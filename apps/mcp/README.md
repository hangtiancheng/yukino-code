# Yukino MCP (Go)

`apps/mcp` provides the same 15 tools as `packages/mcp`, with stdio,
stateless Streamable HTTP at `/mcp`, and legacy SSE at `/sse` with
`POST /messages?sessionId=...`.

Build with Go 1.27.3 or newer. Kafka uses the pure Go
[franz-go client](https://github.com/twmb/franz-go). A C compiler and librdkafka
are no longer required, and `CGO_ENABLED=0` builds are supported.

```sh
cp -n apps/mcp/.example.jsonc apps/mcp/.config.jsonc
# Edit apps/mcp/.config.jsonc with local endpoints and credentials.
CGO_ENABLED=0 go build -o apps/mcp/dist/yukino-mcp ./apps/mcp/cmd/yukino-mcp
apps/mcp/dist/yukino-mcp --config apps/mcp/.config.jsonc
apps/mcp/dist/yukino-mcp --http --config apps/mcp/.config.jsonc
go test -race ./apps/mcp/...
go vet ./apps/mcp/...
```

Without `--config`, the server looks for `.config.jsonc` in the working directory and uses defaults if that file is absent. An explicit `--config` requires a readable JSON or JSONC file, even when the path is `.config.jsonc`. Invalid configuration stops startup.

Run these commands from the repository root. The server's JSONC file configures backends. The agent's [`.mcp.json`](../yukino/README.md#project-level-mcp-servers-mcpjson) declares how to connect to the server. See [Contributing](../../CONTRIBUTING.md) for cross-runtime checks.
