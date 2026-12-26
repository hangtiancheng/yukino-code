# Yukino MCP (Go)

`apps/mcp` provides the same 15 tools as `packages/mcp`, with stdio,
stateless Streamable HTTP at `/mcp`, and legacy SSE at `/sse` with
`POST /messages?sessionId=...`.

## Build and run

Use Go 1.27.3 or newer from the repository root. The build inherits your Go toolchain settings, including cgo and compiler selections. Kafka uses the [franz-go client](https://github.com/twmb/franz-go). For native builds, inspect `go env GOOS GOARCH CGO_ENABLED CC CXX`. For other targets, follow the [cross-compilation guide](../../CONTRIBUTING.md#native-dependencies-and-cross-compilation).

```sh
cp -n apps/mcp/.example.jsonc apps/mcp/.config.jsonc
# Edit apps/mcp/.config.jsonc with local endpoints and credentials.
go build -o apps/mcp/dist/yukino-mcp ./apps/mcp/cmd/yukino-mcp
apps/mcp/dist/yukino-mcp --config apps/mcp/.config.jsonc
apps/mcp/dist/yukino-mcp --http --config apps/mcp/.config.jsonc
go test -race ./apps/mcp/...
go vet ./apps/mcp/...
```

## Tool contracts

Run `pnpm sync:go` at the repository root after changing TypeScript tool schemas, annotations or MCP App metadata. The [generator](../../packages/mcp/scripts/go-contracts.ts) lists tools over an in-memory transport without initializing backends. It preserves the Go server's JSONC configuration descriptions, MySQL URL restriction and franz-go options. Review `internal/tools/contracts.json` alongside the Go handlers. `pnpm check:generated` checks for drift.

## Configuration and transports

Without `--config`, the server looks for `.config.jsonc` in the working directory and uses defaults if that file is absent. An explicit `--config` requires a readable JSON or JSONC file, even when the path is `.config.jsonc`. Invalid configuration stops startup.

The server's JSONC file configures backends. The agent's [`.mcp.json`](../yukino/README.md#project-level-mcp-servers-mcpjson) declares how to connect to the server. See [Contributing](../../CONTRIBUTING.md) for cross-runtime checks.

Keep stdout available for protocol messages when running over stdio. Use the HTTP option for network clients. Protect the endpoint and the configuration file with the same care as the backend credentials. See the [tool catalog](../../packages/mcp/README.md#tools) for operations and arguments.

The harness handles local file searches with `Grep`. The MCP server and its semantic `docs_tool` search run independently of ripgrep. The Node harness shell fallback applies to Bash commands only. Configured MCP executables must still be installed.

Both Yukino hosts accept `yukino --yolo` to use `bypassPermissions` for one invocation, including calls to MCP tools. Explicit restrictions, project trust, tool exposure and server-side authorization still apply. This flag belongs to the host CLI and leaves the MCP server configuration unchanged.

## Images in tool results

Both hosts pass through images up to 3.75 MiB. Larger animated WebP results become a JPEG of the first frame on the full canvas. Canceling the request also cancels queued or active image conversion and propagates the cancellation to the caller.

The receiving harness prepares image content for the model. The Node host uses the included WebAssembly binding if native sharp cannot load. The Go host uses Go codecs. Neither MCP server needs an image runtime for forwarding tool results. If a client reports a dropped image, check the original MIME type and decoded size and consult the [Go host limits](../yukino/README.md#images-and-screenshots). Tool images and `ui://` HTML resources use different parts of the protocol. A missing app view calls for checking the resource URI and host permissions.
