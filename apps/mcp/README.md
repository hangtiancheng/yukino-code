# Yukino MCP server for Go

Run the [15-tool catalog](../../packages/mcp/README.md#tools) as a Go executable. Use it from either Yukino agent or another MCP client for document search, interactive apps, GitHub, databases and infrastructure operations.

[Build](#build-and-run) · [Connect](#connect-a-client) · [Backend settings](#configuration-and-transports) · [Verify](#verification) · [Contracts](#tool-contracts)

## Build and run

For an embedded client, start a session with [`createAgentSession`](../../packages/yukino/README.md#sdk-and-rpc-controls) in Node or [`yukino.NewAgentSession`](../../apps/yukino/README.md#go-sdk) in Go. Pass the server configuration through `mcpServers` in Node or `Config.MCPServers` in Go. Both harnesses expose lower-level client operations under `/mcp`.

Use Go 1.27.3+ from the repository root. The build inherits `CGO_ENABLED`, `CC` and `CXX`. See the [native build guide](../../CONTRIBUTING.md#native-dependencies-and-cross-compilation) for other targets.

```sh
go env GOOS GOARCH CGO_ENABLED CC CXX
go build -o apps/mcp/dist/yukino-mcp ./apps/mcp/cmd/yukino-mcp
apps/mcp/dist/yukino-mcp --help
```

With the pnpm workspace installed, `pnpm build:go:mcp` builds the same executable. Use `pnpm build:mcp` for the [Node server](../../packages/mcp/README.md#development).

Choose the [stdio template](config.example.json) for a child process or the [HTTP template](config.http.example.json) for a separately managed service. Both work with the [TypeScript server](../../packages/mcp/README.md). Keep the file private and omit unused backends. From the repository root, create a local copy without overwriting an existing configuration.

```sh
cp -n apps/mcp/config.example.json apps/mcp/config.json
```

A minimal `config.json` for a local process can contain just `{"transport":"stdio"}`. The longer template shows all JSON fields. Empty strings use the normal fallbacks. For example, this starts with a local MySQL target and a separate document collection.

```json
{
  "transport": "stdio",
  "mysql": { "url": "mysql://reader@127.0.0.1:3306/demo" },
  "docs_dir": "/absolute/path/to/docs",
  "embedding": {
    "model": "your-embedding-model",
    "base_url": "https://embeddings.example.com/v1"
  }
}
```

Supply `EMBEDDING_API_KEY` through the environment before enabling document search. Document text is sent to that endpoint. Use the plain template for tool discovery without an embedding service.

## Connect a client

For **stdio**, let the agent launch the executable. Add an entry to `mcp_servers` in `~/.yukino/config.yaml`, replacing both paths with absolute paths on the agent host.

```yaml
mcp_servers:
  - name: yukino-go
    command: /absolute/path/to/apps/mcp/dist/yukino-mcp
    args: ["--config", "/absolute/path/to/apps/mcp/config.json"]
    env:
      MCP_TRANSPORT: stdio
      REDIS_URL: "redis://127.0.0.1:6379"
    enabled: true
```

For **Streamable HTTP**, start the server separately. The flag overrides the configured transport.

```sh
apps/mcp/dist/yukino-mcp --http --config apps/mcp/config.json
```

Use this entry in place of the stdio entry.

```yaml
mcp_servers:
  - name: yukino-go
    url: http://127.0.0.1:3300/mcp
    enabled: true
```

Send `POST /mcp` with `Content-Type: application/json` and `Accept: application/json, text/event-stream`. Both servers reject cross-site requests. A loopback connection requires a local `Host` header, for example `127.0.0.1:3300`. See the [tool discovery request](../../packages/mcp/README.md#verify-a-connection) for an example.

Run `/mcp reload` followed by `/mcp status yukino-go`. Check the connection and discovered tool count. To verify a backend, try a small read using a restricted account. Tool discovery alone does not check credentials.

### Tool access in Yukino

To restrict a server's tools to [Code Mode](../yukino/README.md#code-mode), set `code_mode.mode` to `on` or `only` at the top level of `~/.yukino/config.yaml` and add `exposure: code-mode` to that server's `mcp_servers` entry. Use `tool_exposure` to override individual tools. The host still checks permissions on each call.

The host saves nested results, including structured content and raw content blocks, in the session. Recovery reuses those results without sending the requests again. If a call started but no result was saved, recovery stops. Verify the backend state before retrying a write.

When `enable_coordinator_mode` is on, the Yukino host hides MCP tools from the leader while a team exists. Deleting the last team restores access under the session's normal tool and permission rules. Remote MCP Apps opened by the user keep the session’s tool restrictions and permissions across team changes.

## Configuration and transports

The Yukino client reads `shell_path`, `shell_command_prefix` and `sandbox.enable_network` from its YAML configuration. They apply to the client’s Bash tool. Configure the MCP server separately in its JSON file.

The **server** reads `config.json`, a dotenv file or process variables. The **client** reads `~/.yukino/config.yaml` or the project's [`.mcp.json`](../yukino/README.md#project-level-mcp-servers-mcpjson). Keep connection credentials in the user environment or a private server file.

1. Select one file with `--config PATH` or `DOTENV_CONFIG_PATH`, in that order. Without either option, the server uses only process variables and defaults. It never searches the working directory for `config.json` or `.env`. A missing selected file stops startup. Use a trusted absolute path. Document indexing can send inherited credentials to the configured embedding endpoint before the first tool call.
2. Files ending in `.json` use strict JSON. Other file names use dotenv. Unknown JSON keys, invalid types, comments and trailing commas cause startup errors. Relative paths resolve from the process working directory. Restart after changing the file.
3. An existing environment variable wins over the same key in the selected file. `--http` forces HTTP. The only network endpoint is stateless Streamable HTTP at `POST /mcp`. For a permanent HTTP listener use `"transport": "http"` with `"host": "127.0.0.1"` and `"port": 3300`. The server has no built-in authentication. Keep it on loopback or use a trusted authenticated gateway.

### Configure backends

| Task                | JSON fields                                                  | Equivalent environment variables                             |
| ------------------- | ------------------------------------------------------------ | ------------------------------------------------------------ |
| Listen for HTTP     | `transport`, `host`, `port`                                  | `MCP_TRANSPORT`, `HOST`, `PORT`                              |
| Index documents     | `docs_dir`, `index.db_path`                                  | `YUKINO_DOCS_DIR`, `YUKINO_INDEX_DB`                         |
| Embed documents     | `embedding.model`, `embedding.base_url`, `embedding.api_key` | `EMBEDDING_MODEL`, `EMBEDDING_BASE_URL`, `EMBEDDING_API_KEY` |
| Run SQL             | `mysql.url`, `postgres.url`                                  | `MYSQL_URL`, `POSTGRES_URL`                                  |
| Connect to GitHub   | `github.hostname`, `github.token`                            | `GH_HOST`, `GITHUB_TOKEN`                                    |
| Use monitoring APIs | `grafana.base_url`, `grafana.token`, `prometheus.base_url`   | `GRAFANA_BASE_URL`, `GRAFANA_TOKEN`, `PROMETHEUS_BASE_URL`   |

Both servers default to `~/.yukino/docs` and `~/.yukino/yukino.db`. When switching implementations, use the same collection, model and index file. Run `docs_sync` with `{}`, then `docs_tool` with `{"query":"release checks","top_k":3}`. To keep an existing index at a different path, set `index.db_path` explicitly. Do not replace a harness database with an old index.

For MySQL, pass `{"sql":"SELECT ? AS sample","params":[42]}` to `mysql_tool`. A per-call `connection_url` overrides the configured URL. See the [SQL URL options](../../packages/mcp/README.md#postgres_tool--mysql_tool), [complete backend reference](../../packages/mcp/README.md#configuration) and [JSON field mapping](internal/config/settings.json). Kafka uses franz-go. Keep driver-specific TLS file paths in the tool's `config.tls` and use the shared Kafka settings for brokers and authentication.

### Environment and headers

For stdio, add `env` next to `command`. To set credentials from the parent process, add `MYSQL_URL: "$YUKINO_MYSQL_URL"` to that map after setting `YUKINO_MYSQL_URL` in the launching shell. Leave it out when `mysql.url` is already configured. For HTTP, set backend credentials on the **server process**. Client `headers` travel to the HTTP endpoint. Here is a user configuration for an authenticated gateway.

```yaml
mcp_servers:
  - name: yukino-gateway
    transport: http
    url: "https://mcp.example.com/mcp"
    headers:
      Authorization: "Bearer $MCP_GATEWAY_TOKEN"
      X-Tenant: "$MCP_TENANT"
```

The gateway must validate these headers. For a direct connection to the local server, omit them. See [client examples and expansion rules](../../packages/mcp/README.md#client-environment-and-headers) for API keys, project files, OAuth and restricted environments.

## Images in tool results

Both hosts pass through images up to 3.75 MiB. Larger animated WebP results become a JPEG of the first frame on the full canvas. Canceling the request also cancels queued or active image conversion and propagates the cancellation to the caller.

The receiving harness prepares image content for the model. The Node host uses the included WebAssembly binding if native sharp cannot load. The Go host uses Go codecs. Neither MCP server needs an image runtime for forwarding tool results. If a client reports a dropped image, check the original MIME type and decoded size and consult the [Go host limits](../yukino/README.md#images-and-screenshots). Tool images and `ui://` HTML resources use different parts of the protocol. A missing app view calls for checking the resource URI and host permissions.

## Verification

```sh
go vet ./apps/mcp/...
go test -race ./apps/mcp/...
pnpm check:generated
```

Use a host with race detector support and install the [workspace dependencies](../../CONTRIBUTING.md#set-up-a-checkout) before checking generated files. For connection errors, verify the working directory and explicit config path. For a missing tool, check server logs and the [agent's exposure settings](../../packages/yukino/README.md#mcp-commands-and-resources).

## Tool contracts

The [tool catalog](../../packages/mcp/README.md#tools) covers all 15 tools and their per-tool defaults. Where supported, `timeout_ms` accepts integers from 1 to 2,147,483,647.

- **Kafka.** Go uses franz-go. Driver-specific options can differ. Both servers validate every explicit partition before producing a batch. Omit `topic` from `describe_topics` to describe all visible topics. An out-of-range assignment fails the read without committing offsets. Offsets and timestamps outside the JavaScript safe integer range are returned as decimal strings.
- **HTTP tools.** ClickHouse, Grafana, Prometheus, etcd, Milvus and MinIO return redirects as tool errors without following them. Use each header name once, ignoring case. MinIO preserves content-encoded object bytes in downloads and size counts.
- **PostgreSQL.** Empty query results retain column metadata. Go requests server-side cancellation. The Node driver closes the connection, and the statement may continue running. Check the database state before retrying a write.
- **MCP Apps.** The embedded frame adjusts to the content height within the host limit and clears on cancellation.

When embedding the server in a Yukino host, store the SDK session snapshot for replay. It preserves MCP tool calls and results in order and leaves runtime instructions to the host. The Go SDK exposes this history through the prompt result and RPC `get_messages`.

Run `pnpm sync:go` at the repository root after changing the [JSON field mapping](../../packages/mcp/src/shared/settings.json), tool titles, descriptions, schemas, annotations or MCP App metadata. The [generator](../../packages/mcp/scripts/go-contracts.ts) lists tools over an in-memory transport without initializing backends. Review [the generated schemas](internal/tools/contracts.json) alongside the Go handlers. `pnpm check:generated` checks for drift.
