# @yukino.js/mcp

Connect an MCP client to 15 tools for knowledge search, interactive views, GitHub, databases and infrastructure. Run the server as a stdio child process or a local Streamable HTTP service. The [Go implementation](../../apps/mcp/README.md) shares the tool schemas, JSON settings, environment variables and default document index.

[Connect](#getting-started) · [Choose a tool](#tools) · [Configure backends](#configuration) · [Troubleshoot](#troubleshooting) · [Develop](#development)

[![npm](https://img.shields.io/npm/v/@yukino.js/mcp?label=npm&color=F05138)](https://www.npmjs.com/package/@yukino.js/mcp)
[![License: MIT](https://img.shields.io/badge/License-MIT-f5a623.svg)](../../LICENSE)

## Getting started

For an embedded client, start a session with [`createAgentSession`](../../packages/yukino/README.md#sdk-and-rpc-controls) in Node or [`yukino.NewAgentSession`](../../apps/yukino/README.md#go-sdk) in Go. Pass the server configuration through `mcpServers` in Node or `Config.MCPServers` in Go. Both harnesses expose lower-level client operations under `/mcp`.

Use **Node.js 24.6 or newer**. To connect from Yukino, install the server and add an entry to the existing `mcp_servers` list in `~/.yukino/config.yaml`.

```sh
npm install -g @yukino.js/mcp
yukino-mcp --help
```

Start with a private `config.json`. The [stdio example](config.example.json) includes all supported fields. The [Streamable HTTP example](config.http.example.json) enables a loopback listener. Both files are also included in the npm package. Use only the sections you need. To create a local copy from the repository root, run `cp -n packages/mcp/config.example.json packages/mcp/config.json`.

```json
{
  "transport": "stdio",
  "redis": { "url": "redis://127.0.0.1:6379" },
  "mysql": { "url": "mysql://reader@127.0.0.1:3306/demo" }
}
```

Pass a trusted absolute path in the **client** launch arguments. The server can use inherited credentials to contact the configured embedding endpoint during startup, before the first tool call.

```yaml
mcp_servers:
  - name: yukino
    command: yukino-mcp
    args: ["--config", "/private/yukino-mcp/config.json"]
    enabled: true
```

Run `/mcp reload` and then `/mcp status yukino`. Check that the server connects and publishes its tools. A successful connection verifies discovery. Each backend still needs its own working configuration.

**Review the account and endpoint before approving calls.** SQL, CLI commands and administrative requests run with the server's privileges. Prefer a read-only account for inspections. Some tools accept per-call targets, headers or local paths. Check those arguments as carefully as the operation itself.

### Choose a transport

| Transport       | Server process                                                                | Client configuration                                                           |
| --------------- | ----------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| stdio           | Yukino starts `yukino-mcp` from its PATH                                      | Use `command` and optional `args` as above. Keep stdout for protocol messages. |
| Streamable HTTP | Start `yukino-mcp --http --config /private/yukino-mcp/config.json` separately | Use the URL below in place of the command entry.                               |

```yaml
mcp_servers:
  - name: yukino
    url: http://127.0.0.1:3300/mcp
    enabled: true
```

The HTTP endpoint accepts MCP POST requests without authentication. Keep it on a trusted loopback interface. A browser GET returns 405. Set `HOST` and `PORT` to change the bind address, or `MCP_TRANSPORT=http` to select HTTP without the flag.

Send `POST /mcp` with `Content-Type: application/json` and `Accept: application/json, text/event-stream`. Both servers reject cross-site requests. A loopback connection requires a local `Host` header, for example `127.0.0.1:3300`. See [Verify a connection](#verify-a-connection) for a complete request.

### Select a configuration file

The Go and TypeScript executables use the same settings. They read **at most one file** at startup.

1. `--config PATH` selects an explicit file. Otherwise `DOTENV_CONFIG_PATH` selects one. Explicit files must exist and be readable.
2. Without either option, the server uses only process variables and defaults. It never searches the working directory for `config.json` or `.env`. Relative paths resolve from the server working directory, including paths inside the selected file.
3. A `.json` suffix selects strict JSON with nested objects. Unknown fields, invalid types, comments and trailing commas fail validation. Other names select [dotenv syntax](.env.example). Explicit dotenv files need at least one assignment. Neither format expands shell expressions.
4. JSON keys map to [environment names](src/shared/settings.json). Existing environment entries win over file entries of the same name, including empty strings. Blank values then use the normal fallback. `--http` takes priority over `MCP_TRANSPORT`. Restart the server to pick up changes.

For example, `{"docs_dir":"/srv/docs","index":{"db_path":"/srv/index.db"},"embedding":{"model":"example","base_url":"https://embeddings.example.com/v1"}}` sets the collection, storage and embedding endpoint. Provide `EMBEDDING_API_KEY` separately. The [configuration table](#configuration) covers credentials and aliases. To use a private dotenv file, pass `--config /private/yukino-mcp.env` instead.

### Tool access in Yukino

To restrict a server's tools to [Code Mode](../yukino/README.md#codemode), set `code_mode.mode` to `on` or `only` at the top level of `~/.yukino/config.yaml` and add `exposure: code-mode` to that server's `mcp_servers` entry. Use `tool_exposure` to override individual tools. The host still checks permissions on each call.

The host saves nested results, including structured content and raw content blocks, in the session. Recovery reuses those results without sending the requests again. If a call started but no result was saved, recovery stops. Verify the backend state before retrying a write.

When `enable_coordinator_mode` is on, the Yukino host hides MCP tools from the leader while a team exists. Deleting the last team restores access under the session's normal tool and permission rules. Remote MCP Apps opened by the user keep the session’s tool restrictions and permissions across team changes.

### Client environment and headers

Choose the file by who reads it.

| File                            | Reader                           | What goes there                                                                 |
| ------------------------------- | -------------------------------- | ------------------------------------------------------------------------------- |
| `config.json` or a dotenv file  | MCP server                       | Listener, backend URLs, credentials and document index                          |
| `~/.yukino/config.yaml`         | Yukino host                      | Named entries under `mcp_servers`. Use `transport` for the connection type.     |
| `.mcp.json` in the project root | Yukino host after trust approval | A `mcpServers` object keyed by server name. Use `type` for the connection type. |

**Stdio.** The host launches a child. Use an executable and an argument array. Add `env` to the client entry for child variables. This example uses the locally built Node entry. For [Go](../../apps/mcp/README.md#connect-a-client), use the absolute binary path as `command` and remove the first argument.

```yaml
mcp_servers:
  - name: local-docs
    transport: stdio
    command: node
    args:
      [
        "/absolute/path/to/packages/mcp/dist/main.js",
        "--config",
        "/private/yukino-mcp/config.json",
      ]
    env:
      MCP_TRANSPORT: stdio
      YUKINO_DOCS_DIR: "/absolute/path/to/docs"
      EMBEDDING_MODEL: "your-embedding-model"
      EMBEDDING_BASE_URL: "https://embeddings.example.com/v1"
      EMBEDDING_API_KEY: "$DOCS_PROVIDER_KEY"
```

**Streamable HTTP.** Start the service separately with the [HTTP settings](config.http.example.json) or `--http`. Set backend environment variables in the service process. For a trusted gateway that requires a bearer token and tenant header, set `MCP_GATEWAY_TOKEN` and `MCP_TENANT` in the client's environment. Replace the gateway URL with your own.

```yaml
mcp_servers:
  - name: private-gateway
    transport: http
    url: "https://mcp.example.com/mcp"
    headers:
      Authorization: "Bearer $MCP_GATEWAY_TOKEN"
      X-Tenant: "$MCP_TENANT"
```

For API-key authentication, replace `Authorization` with `X-API-Key: "$MCP_GATEWAY_KEY"` if the gateway expects that header. For [OAuth](../yukino/README.md#mcp-commands-and-resources), use the user configuration and omit credential headers. The bundled listener does not enforce these headers. Tool-level `headers` such as those on `grafana_tool` target the backend API. They are separate from the headers Yukino sends to the MCP endpoint.

**Project file.** Copy one entry into the project's `.mcp.json`. Replace paths and remove the unused entry when connecting to one instance. This example keeps secrets out of version control. Project permissions and server exposure still apply.

```json
{
  "mcpServers": {
    "local": {
      "type": "stdio",
      "command": "yukino-mcp",
      "args": ["--config", "/private/yukino-mcp/config.json"],
      "env": { "MCP_TRANSPORT": "stdio" }
    },
    "service": {
      "type": "http",
      "url": "http://127.0.0.1:3300/mcp",
      "headers": { "X-Client": "yukino" }
    }
  }
}
```

**Expansion rules.** Yukino expands `$VAR`, `${VAR}` and `${VAR:-default}` when connecting. An unset required variable fails the connection. A default applies when the variable is absent. Entries in `env` are resolved first against the parent environment. Their values are then available to `command`, `args`, `url` and `headers`. HTTP entries can use `env` for this substitution. They cannot change a running server's environment.

- User configuration supports `inherit_env: false` to limit environment inheritance and `expand_env: false` to pass literal dollar signs. Supply absolute executable paths and explicit values when isolating a child.
- [Project files](../yukino/README.md#project-level-mcp-servers-mcpjson) have a restricted environment. Use explicit project values or permitted host path and locale variables. Put credentials and OAuth clients in user configuration.
- Each enabled entry selects one of `command` or `url`. Use `stdio` for commands and `http` for URLs. Both implementations reject `sse`. The only server network route is `POST /mcp`.

### Verify a connection

Run `/mcp reload` and `/mcp status <name>` in Yukino. For a local HTTP listener, test tool discovery directly from another terminal.

```sh
curl -fsS http://127.0.0.1:3300/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  --data '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

Expect a JSON response with `result.tools`. The Accept header is part of Streamable HTTP negotiation. A successful discovery does not verify backend credentials. Follow it with a narrow read such as `SELECT 1` on a read-only connection.

## Image results and host responsibilities

For conversation replay, store the Yukino SDK session messages from `session.getMessages()` or RPC `get_messages`. They preserve MCP tool calls and results in order and omit the runtime-injected context prefix. Avoid filtering messages by text, since user input and tool results can contain literal reminder markup.

Both hosts pass through images up to 3.75 MiB. Larger animated WebP results become a JPEG of the first frame on the full canvas. Canceling the request also cancels queued or active image conversion and propagates the cancellation to the caller.

A tool can return a content list containing text and images. For each image, supply `type: "image"`, an accurate `mimeType` and base64 `data` without a data URL prefix. Yukino hosts accept PNG, JPEG, GIF and WebP. An MCP App view is delivered separately through its registered `ui://` resource.

The [Node host](../yukino/README.md#images-and-screenshots) uses sharp for image transforms and automatically falls back to WebAssembly if the native binding cannot load. The [Go host](../../apps/yukino/README.md#images-and-screenshots) uses Go codecs. The standalone MCP server does not need a separate sharp installation. The host keeps content order, reports the converted MIME type and substitutes a text note when a large image cannot be processed. If a result contains only text after conversion, the host uses its text output.

When diagnosing a missing image, check the response MIME type, decode the base64 locally with synthetic data and compare its byte length with the 3.75 MiB passthrough threshold. If only larger images fail on Node, run the [worker diagnostic](../yukino/README.md#verify-an-image-installation) in the host installation.

## Tools

The Node and Go servers publish the same 15 tools. Where supported, `timeout_ms` accepts integers from 1 to 2,147,483,647. Each tool has its own default.

| Use case                        | Tools                                                                                                                                  | First check                                                        |
| ------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| Search a local collection       | [`docs_sync`](#docs_sync), [`docs_tool`](#docs_tool)                                                                                   | Index one non-sensitive document and search for a phrase from it   |
| Show an interactive result      | [`create_app`](#create_app)                                                                                                            | Open a small HTML document in a client that supports MCP Apps      |
| Work with GitHub                | [`github_tool`](#github_tool)                                                                                                          | Confirm `gh` is installed and authenticated for the server account |
| Query databases                 | [`postgres_tool` and `mysql_tool`](#postgres_tool--mysql_tool), [`mongodb_tool`](#mongodb_tool), [`clickhouse_tool`](#clickhouse_tool) | Confirm the database and connection account                        |
| Inspect running services        | [`prometheus_tool`](#prometheus_tool), [`grafana_tool`](#grafana_tool)                                                                 | Query `up` or request `/api/health`                                |
| Access keys, vectors or objects | [`redis_tool`](#redis_tool), [`etcd_tool`](#etcd_tool), [`milvus_tool`](#milvus_tool), [`minio_tool`](#minio_tool)                     | Start with a bounded read                                          |
| Inspect a stream                | [`kafka_tool`](#kafka_tool)                                                                                                            | List topics before consuming or producing records                  |

For ClickHouse, Grafana, Prometheus, etcd, Milvus and MinIO, supply the final backend URL. Both servers return HTTP redirects as tool errors with the original status and body. They do not forward credentials or replay the request at the new location. Use each header name once, regardless of case. A single caller header overrides a configured header of the same name.

The JSON and JSONL examples below show individual `params` objects for MCP `tools/call`. Send one through your MCP client at a time. The client supplies the JSON-RPC envelope. Examples that write, merge, publish or delete data belong in disposable environments.

### `docs_sync`

Set `YUKINO_DOCS_DIR` to a directory of Markdown or text files. Configure an OpenAI-compatible embeddings base URL, model and key. Indexing sends document chunks to the embedding endpoint. Check that every file in the directory may be shared with that provider.

```jsonl
{"name":"docs_sync","arguments":{}}
{"name":"docs_tool","arguments":{"query":"How do I run the release checks?","top_k":3}}
```

`docs_sync` takes no arguments and waits for indexing to finish. Run it after editing the collection. Changes replace chunks and content hashes atomically. Embedding or file-read failures preserve the last indexed version. An initial search against an empty index may report that indexing is still in progress.

### `docs_tool`

Semantic (embedding-based) RAG search over the local Yukino knowledge base,
built from the Markdown/text documents in `YUKINO_DOCS_DIR` (default
`~/.yukino/docs`). Embeddings are stored in a local SQLite index
(`YUKINO_INDEX_DB`, default `~/.yukino/yukino.db`) and retrieved with cosine
similarity scoring. Indexing sends document chunks to the configured embedding
endpoint, and search sends the query. Set `EMBEDDING_MODEL`, `EMBEDDING_BASE_URL`
and `EMBEDDING_API_KEY` or `OPENAI_API_KEY`. Other tools can run without these settings.

- **Input** — `query` (natural language), `top_k` (1–10, default 3).
- **Output** — the most relevant document chunks with source file, section title,
  and similarity score, also returned as structured documents.
- **Errors** identify an unavailable index or embedding provider. A text search of the project uses the host's `Grep` tool separately.

### `create_app`

Supply a self-contained HTML document of 1–200,000 characters and an optional title of 1–120 characters (default `MCP App`). The [resource definition](./src/tools/create-app/tool.ts) lists permitted external asset domains. A compatible host loads `ui://create-app/create-app.html` in a sandboxed frame without storage or cookies. The frame adjusts to the content height within the host limit and clears on cancellation. Other hosts receive a text note.

```json
{
  "name": "create_app",
  "arguments": {
    "title": "Build report",
    "html": "<!doctype html><title>Build</title><details><summary>3 checks passed</summary>Types, lint, tests</details>"
  }
}
```

### `github_tool`

Run any GitHub CLI (`gh`) command through one tool: repositories, issues, PRs,
reviews/merges, Actions, releases/assets, projects, REST and GraphQL.

- **Input** — `args` (argument array without the leading `gh`), optional `cwd`,
  `stdin`, `timeout_ms` (default `60000`) and `response_format` (`text` or `base64`).
- **Execution** — arguments are passed directly to `gh` without shell parsing or
  a command allowlist. `cwd` selects a local repository; `stdin` supports JSON
  payloads with `gh api --input -`, issue/PR bodies with `--body-file -`, etc.
  Interactive prompts and pagers are disabled. Timeout or MCP cancellation
  terminates the process (and its child process group on POSIX).
- **Output** — `stdout`, `stderr`, `exit_code`, `signal`, `timed_out` and
  `cancelled`. Nonzero exits, signals, timeouts and cancellation set
  `isError: true` while retaining partial output. Use `response_format: "base64"`
  for binary stdout such as API archive downloads.
- **Setup** — install `gh` on PATH and authenticate with `gh auth login`, or set
  `GH_TOKEN`/`GITHUB_TOKEN`. Native gh environment settings are preserved,
  including `GH_HOST` and `GH_ENTERPRISE_TOKEN`/`GITHUB_ENTERPRISE_TOKEN`.
  Missing CLI/authentication is reported per call and never prevents startup.

Use `--help` to discover subcommands, `--json`/`--jq` to focus results, and
`gh api --paginate --slurp` or GraphQL cursors to control pagination.

```jsonl
{"name":"github_tool","arguments":{"args":["pr","list","--repo","owner/repo","--json","number,title,state"]}}
{"name":"github_tool","arguments":{"args":["pr","merge","3","--repo","owner/repo","--squash"]}}
{"name":"github_tool","arguments":{"args":["api","repos/owner/repo/issues/7","--method","PATCH","--input","-"],"stdin":"{\"state\":\"closed\",\"labels\":[]}"}}
{"name":"github_tool","arguments":{"args":["api","graphql","-f","query=query { viewer { login } }"]}}
{"name":"github_tool","arguments":{"args":["api","repos/owner/repo/issues","--paginate","--slurp"]}}
{"name":"github_tool","arguments":{"args":["api","repos/owner/repo/actions/artifacts/123/zip"],"response_format":"base64"}}
```

### `postgres_tool` / `mysql_tool`

Execute SQL verbatim with the connection account's full privileges, including
SELECT, INSERT, UPDATE, DELETE, DDL, administration and multiple statements.
There is no SQL allowlist, read-only mode or confirmation step.

- **Input** — `sql`, optional `params` (default `[]`), optional `connection_url`.
- **Connections** — PostgreSQL uses `POSTGRES_URL`, falling back to
  `POSTGRESQL_URL` then `DATABASE_URL`. MySQL uses `MYSQL_URL` or `mysql.url` in JSON.
  `connection_url` overrides the configured target for that call.
- **MySQL URLs** — Use `mysql://user:password@host:3306/database` and percent-encode credentials and database names. The default port is 3306. Both implementations accept `ssl=true` for verified TLS, `ssl=false`, `socketPath` and `timezone` (`local`, `Z` or a signed offset such as `%2B08:00`). Unknown or repeated options fail the call.
- **Parameters** — PostgreSQL uses `$1`, `$2`, etc.; MySQL uses `?`.
  PostgreSQL multi-statement calls require an empty `params` array.
- **Output** — PostgreSQL returns `results` with each statement's `command`,
  `row_count`, `rows` and `fields`. PostgreSQL retains the column names and type
  IDs even when a query returns zero rows. MySQL returns driver `results` and `fields`,
  including mutation headers (`affectedRows`, `insertId`) and multiple row sets.
  Large integer values remain strings rather than losing precision.

Cancelling a call closes its client connection. The Go PostgreSQL driver also sends
a cancellation request. With the Node driver, PostgreSQL can continue running a
statement after disconnection. Check the database state before retrying a write.

Each call uses a dedicated connection and closes it after success or failure.
Put a complete transaction or session-dependent statement sequence in one call;
session state does not persist between calls. Unconfigured backends report the
missing environment variable when called and do not prevent server startup.

```jsonl
{"name":"postgres_tool","arguments":{"sql":"SELECT $1::integer AS sample","params":[42]}}
{"name":"mysql_tool","arguments":{"sql":"SELECT ? AS sample","params":[42]}}
{"name":"postgres_tool","arguments":{"sql":"UPDATE jobs SET state = $1 WHERE id = $2 RETURNING *","params":["done",7]}}
{"name":"mysql_tool","arguments":{"connection_url":"mysql://user:password@localhost:3306/demo","sql":"START TRANSACTION; CREATE TABLE example(id INT); INSERT INTO example VALUES (1); SELECT * FROM example; COMMIT;"}}
```

### `redis_tool`

Execute arbitrary Redis commands, including writes, Lua scripts, configuration,
ACLs and destructive commands. Uses `REDIS_URL` (default
`redis://localhost:6379`) or a per-call `connection_url`. This tool uses its own
connection and is independent of the docs index, which is SQLite-backed and needs
no Redis at all.

Supply `commands` as an array of argument arrays. Arguments are sent verbatim;
there is no shell parsing, key prefix or command allowlist. Commands run in
order on one dedicated connection, so `SELECT` and `MULTI`/`EXEC` work within a
call. The connection is closed afterward. Responses appear in `results` in the
same order. A command failure stops the batch and returns `isError: true`,
completed replies and the zero-based `failed_command_index`; earlier commands
may already have executed.

```jsonl
{"name":"redis_tool","arguments":{"commands":[["SET","example","hello world"],["GET","example"],["DEL","example"]]}}
{"name":"redis_tool","arguments":{"commands":[["SELECT","2"],["MULTI"],["INCR","counter"],["EXPIRE","counter","60"],["EXEC"]]}}
```

### `mongodb_tool`

Run a raw MongoDB `command` document with full connection privileges. Supports
find, insert, update, delete, aggregate, indexes, collection/database deletion,
users and administrative commands without an operation allowlist. Set
`database: "admin"` for server-level operations.

Uses `MONGODB_URL` or `connection_url`. `database` overrides `MONGODB_DATABASE`;
otherwise the driver uses the database from the URL. Each call opens and closes
its own client. Inputs accept Extended JSON BSON values, such as
`{"$oid":"507f1f77bcf86cd799439011"}`. The complete command response is returned
under `data` as canonical Extended JSON, preserving ObjectIds, timestamps,
64-bit integers and cursor batches. Control find results with MongoDB command
fields such as `filter`, `projection`, `sort`, `skip`, `limit` and `batchSize`.

```jsonl
{"name":"mongodb_tool","arguments":{"database":"demo","command":{"find":"users","filter":{"active":true},"limit":10,"batchSize":10}}}
{"name":"mongodb_tool","arguments":{"database":"demo","command":{"update":"users","updates":[{"q":{"_id":{"$oid":"507f1f77bcf86cd799439011"}},"u":{"$set":{"active":false}},"multi":false}]}}}
```

### `prometheus_tool`

Call any Prometheus HTTP endpoint. `path` defaults to `/api/v1/alerts`, returning
every alert instance with its labels and annotations. Use `/api/v1/query` or
`/api/v1/query_range` for PromQL; targets, rules, labels, series and metadata
endpoints for inspection; and admin/TSDB or management endpoints for mutations.
There is no endpoint allowlist or read-only restriction; server-side feature
flags and account privileges still determine available operations.

- **Input** — optional `base_url`, `path`, `method` (default `GET`), `params`,
  `body`, `headers`, and `timeout_ms` (default `30000`). `path` may be an absolute URL.
- **Configuration** — `PROMETHEUS_BASE_URL` (`PROMETHEUS_URL` fallback), optional
  `PROMETHEUS_TOKEN`, or `PROMETHEUS_USERNAME`/`PROMETHEUS_PASSWORD` for basic auth.
  Custom `headers` override configured headers. Reverse-proxy path prefixes are preserved.
- **Encoding** — `params` values may be strings, numbers, booleans or arrays;
  arrays repeat the query key, supporting `match[]`. JSON bodies are serialized;
  string bodies are sent verbatim (set `content-type` for form-encoded requests).
- **Output** — `{status_code, data}` with the complete JSON response or text for
  non-JSON endpoints. HTTP errors and Prometheus `status: "error"` responses
  retain their response data and set `isError: true`.

```jsonl
{"name":"prometheus_tool","arguments":{"path":"/api/v1/query","params":{"query":"up"}}}
{"name":"prometheus_tool","arguments":{"path":"/api/v1/query_range","params":{"query":"rate(http_requests_total[5m])","start":1700000000,"end":1700000600,"step":"15s"}}}
{"name":"prometheus_tool","arguments":{"path":"/api/v1/series","params":{"match[]":["up","process_cpu_seconds_total"]}}}
{"name":"prometheus_tool","arguments":{"path":"/-/reload","method":"POST"}}
```

### `grafana_tool`

Call any Grafana HTTP API endpoint. `path` defaults to `/api/health`. Use
`/api/search` to list dashboards/folders, `/api/dashboards/uid/{uid}` to fetch
(GET) or save (POST) a dashboard, `/api/folders`, `/api/datasources` and
`/api/datasources/{id}` for provisioning, `/api/ds/query` for proxied datasource
queries, `/api/annotations`, `/api/ruler/...` and `/api/v1/provisioning/*` for
alerting, and `/api/admin`, `/api/org`, `/api/users`, `/api/serviceaccounts` for
administration. There is no endpoint allowlist; Grafana RBAC and the credential's
role still govern what succeeds.

This tool shares the same authenticated HTTP-passthrough plumbing as
`prometheus_tool` (`src/tools/operations/http.ts`).

- **Input** — optional `base_url`, `path`, `method` (default `GET`), `params`,
  `body`, `headers`, and `timeout_ms` (default `30000`). `path` may be an absolute
  URL. `body` is JSON (dashboard models, `/api/ds/query` payloads) or a raw string
  sent verbatim.
- **Configuration** — `GRAFANA_BASE_URL` (`GRAFANA_URL` fallback), with either a
  bearer token (`GRAFANA_TOKEN`, `GRAFANA_API_KEY` fallback — a service-account
  token or API key) or basic auth (`GRAFANA_USERNAME`/`GRAFANA_PASSWORD`). Custom
  `headers` override configured auth and can set `X-Grafana-Org-Id`.
- **Output** — `{status_code, data}` with the complete JSON response or text for
  non-JSON endpoints. Non-2xx responses retain their body and set `isError: true`.

```jsonl
{"name":"grafana_tool","arguments":{}}
{"name":"grafana_tool","arguments":{"path":"/api/search","params":{"query":"my-dashboard"}}}
{"name":"grafana_tool","arguments":{"path":"/api/dashboards/uid/abc123"}}
{"name":"grafana_tool","arguments":{"path":"/api/ds/query","method":"POST","body":{"queries":[{"refId":"A","datasource":{"uid":"prometheus"},"expr":"up"}]}}}
{"name":"grafana_tool","arguments":{"path":"/api/dashboards/db","method":"POST","body":{"dashboard":{"title":"Demo","panels":[]},"overwrite":true}}}
```

### `minio_tool`

Call any S3-compatible (MinIO) REST operation with full account privileges:
list buckets, list/create/delete buckets, get/put/head/delete objects, multipart
uploads, and bucket subresources such as versioning, policy and lifecycle. There
is no operation allowlist. Requests are signed with **AWS Signature V4**
(path-style) using a hand-rolled signer (`src/tools/minio/s3.ts`), so no AWS SDK
is required.

- **Input** — `method` (default `GET`), optional `bucket`, `key`, `query`
  (subresource parameters; use an empty string for valueless ones like
  `location`, `uploads`, `versioning`, `delete`), `headers`, and a body via
  `body` (UTF-8 XML/JSON), `body_base64` (binary) or `body_path` (local file).
  `response_format` (`auto`/`text`/`base64`/`none`), `max_bytes` and `save_path`
  control how the response body is returned; large or binary bodies can be
  written straight to `save_path`.
- **Configuration** — `MINIO_URL` (`S3_ENDPOINT` fallback),
  `MINIO_ACCESS_KEY`/`MINIO_SECRET_KEY` (`AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY`
  fallback), `MINIO_REGION` (`AWS_REGION`/`AWS_DEFAULT_REGION` fallback, default
  `us-east-1`) and optional `MINIO_SESSION_TOKEN`. Per-call `endpoint`/`region`
  override the environment.
- **Output** — `{status_code, headers, size, body?|body_base64?, truncated?,
saved_to?, saved_bytes?}`. Non-2xx responses keep their body and set `isError: true`.
  The server preserves the original response bytes, including gzip encoding.
  `size` and `saved_bytes` count these bytes before inline truncation. In `auto`
  mode, encoded bodies are returned as base64 or saved to `save_path` without
  an inline copy.

```jsonl
{"name":"minio_tool","arguments":{}}
{"name":"minio_tool","arguments":{"bucket":"data","query":{"list-type":2,"prefix":"logs/"}}}
{"name":"minio_tool","arguments":{"method":"PUT","bucket":"data","key":"hello.txt","body":"hello world","headers":{"content-type":"text/plain"}}}
{"name":"minio_tool","arguments":{"bucket":"data","key":"hello.txt","save_path":"/tmp/hello.txt"}}
{"name":"minio_tool","arguments":{"method":"DELETE","bucket":"data","key":"hello.txt"}}
```

### `clickhouse_tool`

Execute arbitrary ClickHouse SQL over the HTTP interface with the account's full
privileges: queries, inserts, DDL, mutations, `system` tables and administrative
statements. There is no SQL allowlist or read-only mode.

- **Input** — `sql`, optional `params` (parameterized-query values sent as
  `param_<name>` for `{name:Type}` placeholders), `settings` (engine settings as
  query parameters, e.g. `max_execution_time`, `readonly`), `database`, `format`
  (`default_format`, default `JSON`), and `data`/`data_base64` for
  `INSERT ... FORMAT <fmt>` (the SQL moves to the `query` parameter and the rows
  become the body). Optional `user`/`password`/`api_key` and `headers`.
- **Configuration** — `CLICKHOUSE_URL` (`CLICKHOUSE_HTTP_URL` fallback) or
  `connection_url`; `CLICKHOUSE_USER`/`CLICKHOUSE_PASSWORD` (basic auth) and
  `CLICKHOUSE_DATABASE`.
- **Output** — `{status_code, format, data}`. JSON-family formats are parsed into
  `data`; other formats return text. Non-2xx responses set `isError: true`.

```jsonl
{"name":"clickhouse_tool","arguments":{"sql":"SELECT number FROM system.numbers LIMIT 5"}}
{"name":"clickhouse_tool","arguments":{"sql":"SELECT {id:UInt64} AS id","params":{"id":42}}}
{"name":"clickhouse_tool","arguments":{"sql":"INSERT INTO t FORMAT JSONEachRow","data":"{\"a\":1}\n","format":"JSONEachRow"}}
```

### `etcd_tool`

Call any etcd **v3 JSON-gateway** endpoint with full privileges: kv
range/put/deleterange/txn/compaction, lease grant/revoke/keepalive/timetolive,
auth, cluster member management and maintenance (status/defragment/alarm/hash).
There is no endpoint allowlist.

Because the gateway maps proto3 `bytes` to base64 — where a plain string like
`"test"` would be silently mis-decoded — the tool accepts **plain UTF-8 strings**
for `key`, `range_end` and `value`, base64-encodes them on the way in, and decodes
response keys/values back to strings (binary values stay base64). Set
`raw_base64: true` to send and receive verbatim base64 instead.

- **Input** — `path` (default `/v3/kv/range`), `method` (default `POST`), `body`
  (JSON request document), `headers` (e.g. `{authorization: '<token>'}` after
  `/v3/auth/authenticate`), `raw_base64`, `base_url`, `timeout_ms`. Streaming
  endpoints (`/v3/watch`, `/v3/maintenance/snapshot`) are not supported.
- **Configuration** — `ETCD_URL` (`ETCD_ENDPOINTS` fallback; a compose-style
  `etcd:2379` is normalized to `http://etcd:2379`) or `base_url`. The reference
  compose service does not publish 2379 to the host, so point `ETCD_URL` at a
  reachable endpoint or publish the port.
- **Output** — `{status_code, data}` with decoded keys/values. Non-2xx responses
  set `isError: true`.

```jsonl
{"name":"etcd_tool","arguments":{"path":"/v3/kv/put","body":{"key":"app/name","value":"yukino"}}}
{"name":"etcd_tool","arguments":{"path":"/v3/kv/range","body":{"key":"app/name"}}}
{"name":"etcd_tool","arguments":{"path":"/v3/lease/grant","body":{"TTL":"60","ID":"0"}}}
{"name":"etcd_tool","arguments":{"path":"/v3/maintenance/status","body":{}}}
```

### `milvus_tool`

Call any Milvus **RESTful API v2** endpoint with full privileges: collections
(list/create/describe/drop/has/load/release/rename/alter), entities
(insert/upsert/delete/get/query/search/hybrid_search), indexes, partitions,
databases, aliases, users/roles/grants, import and jobs. There is no endpoint
allowlist.

- **Input** — `path` (default `/v2/vectordb/collections/list`), `method` (default
  `POST`), `body` (JSON request document), optional `database` (injected as
  `dbName`), `token` (Bearer override) and `headers`.
- **Configuration** — `MILVUS_URL` (`MILVUS_ADDRESS` fallback) or `base_url`;
  authentication from `MILVUS_TOKEN` or `MILVUS_USERNAME`/`MILVUS_PASSWORD`
  (combined as `username:password`); default database from `MILVUS_DATABASE`. The
  REST API shares the gRPC port (default `19530`); health/metrics on `9091` are
  reachable with an absolute `base_url`.
- **Output** — `{status_code, data}`. A non-zero Milvus `code` or non-2xx status
  sets `isError: true`.

```jsonl
{"name":"milvus_tool","arguments":{}}
{"name":"milvus_tool","arguments":{"path":"/v2/vectordb/collections/describe","body":{"collectionName":"docs"}}}
{"name":"milvus_tool","arguments":{"path":"/v2/vectordb/entities/query","body":{"collectionName":"docs","filter":"id > 0","outputFields":["id","vector"],"limit":10}}}
```

### `kafka_tool`

Operate an Apache Kafka cluster through **@platformatic/kafka** with full
client privileges. Choose an `operation`: `produce`, `consume`, `list_topics`,
`describe_topics`, `describe_cluster`, `create_topic`, `delete_topic`,
`create_partitions`, `watermark_offsets` and `committed_offsets`. Client options are passed through `config`, including nested `tls` and `sasl`
objects, `requestTimeout`, `retries`, `acks` (-1, 0 or 1) and `compression`.
Use nested objects for client options. Dotted keys are rejected.

- **Input** — `operation` plus operation-specific fields: `topic`/`topics`,
  `messages` (`{key?, value, partition?, timestamp?, headers?}`; a `null` value
  writes a tombstone), `assignments` (explicit partitions for `consume`, bypassing
  group subscription), `partitions`, `group_id`, `from_beginning`, `auto_commit`,
  `max_messages`, `num_partitions`, `replication_factor`, `topic_config`,
  `encoding` (`utf8` default or `base64` for binary keys/values) and `timeout_ms`
  (the consume window and per-request timeout). `consume` collects at most
  `max_messages` within `timeout_ms` and then disconnects. Partition IDs and
  counts fit signed 32-bit integers. The replication factor is 1 to 32767.
  Omit `topic` from `describe_topics` to retrieve metadata for all visible topics.
  Both servers check every explicit partition before sending a batch.
  This check does not make the write transactional.
- **Configuration** — `KAFKA_BROKERS` (default `localhost:9092`) or `brokers`,
  `KAFKA_CLIENT_ID` (default `yukino-mcp`), and optional
  `KAFKA_SECURITY_PROTOCOL`/`KAFKA_SASL_MECHANISM`/`KAFKA_USERNAME`/`KAFKA_PASSWORD`.
  Each call opens and closes its own client(s).
- **Output** — `{operation, data}`. `data` shape depends on the operation, e.g.
  `{produced}` for produce and `{count, group_id, messages}` for consume.
- **Runtime** — the Kafka client runs in JavaScript; no librdkafka build is required.
  Node.js 24.6 or newer is required.
- **Offsets** — subscriptions resume committed positions, falling back to earliest
  with `from_beginning`, otherwise latest. Explicit assignments bypass group
  subscription. An out-of-range assignment fails the read and leaves committed
  offsets unchanged. `auto_commit` commits only returned records. Uncommitted offsets use -1001. Offsets and timestamps
  outside the JavaScript safe integer range are returned as decimal strings.
  `describe_cluster` returns `brokers`,
  `controller_id` and `cluster_id`.

```jsonl
{"name":"kafka_tool","arguments":{"operation":"list_topics"}}
{"name":"kafka_tool","arguments":{"operation":"list_topics","config":{"tls":{},"sasl":{"mechanism":"SCRAM-SHA-512","username":"user","password":"replace-me"}}}}
{"name":"kafka_tool","arguments":{"operation":"produce","topic":"events","messages":[{"key":"k1","value":"v1"}]}}
{"name":"kafka_tool","arguments":{"operation":"consume","topics":["events"],"group_id":"demo","from_beginning":true,"max_messages":10,"timeout_ms":5000}}
{"name":"kafka_tool","arguments":{"operation":"consume","assignments":[{"topic":"events","partition":0,"offset":0}],"max_messages":10}}
{"name":"kafka_tool","arguments":{"operation":"create_topic","topic":"new-topic","num_partitions":3,"replication_factor":1}}
{"name":"kafka_tool","arguments":{"operation":"watermark_offsets","topic":"events"}}
```

## Configuration

The Yukino client reads `shell_path`, `shell_command_prefix` and `sandbox.enable_network` from its YAML configuration. They apply to the client’s Bash tool. Configure the MCP server separately in its JSON file.

See the [full JSON template](config.example.json) and [field mapping](src/shared/settings.json). Use the same document collection and embedding model when sharing the default SQLite database between servers. For different collections, use separate index paths. A dimension change rebuilds the document index. To keep using an existing database at a different location, specify `index.db_path` or `YUKINO_INDEX_DB`.

| Environment variable      | Description                                                        | Default                  |
| ------------------------- | ------------------------------------------------------------------ | ------------------------ |
| `MCP_TRANSPORT`           | `stdio` or `http`                                                  | `stdio`                  |
| `DOTENV_CONFIG_PATH`      | Explicit JSON or dotenv file when `--config` is absent             | —                        |
| `EMBEDDING_PROTOCOL`      | Embedding provider protocol (`openai` is the only supported value) | `openai`                 |
| `EMBEDDING_MODEL`         | Embedding model id (e.g. `text-embedding-v4`)                      | —                        |
| `EMBEDDING_BASE_URL`      | OpenAI-compatible `embeddings` endpoint base URL                   | —                        |
| `EMBEDDING_API_KEY`       | API key (falls back to `OPENAI_API_KEY`)                           | —                        |
| `REDIS_URL`               | Redis connection string (used only by `redis_tool`)                | `redis://localhost:6379` |
| `YUKINO_DOCS_DIR`         | Local docs directory to index                                      | `~/.yukino/docs`         |
| `YUKINO_INDEX_DB`         | SQLite file holding the docs vector index                          | `~/.yukino/yukino.db`    |
| `GITHUB_TOKEN`            | Optional GitHub CLI token (gh also supports stored login)          | —                        |
| `GH_TOKEN`                | Native GitHub CLI token; takes precedence over `GITHUB_TOKEN`      | —                        |
| `POSTGRES_URL`            | PostgreSQL connection URL for `postgres_tool`                      | —                        |
| `POSTGRESQL_URL`          | Fallback for `POSTGRES_URL`                                        | —                        |
| `DATABASE_URL`            | Final PostgreSQL connection URL fallback                           | —                        |
| `MYSQL_URL`               | MySQL connection URL for `mysql_tool`                              | —                        |
| `MONGODB_URL`             | MongoDB connection URL for `mongodb_tool`                          | —                        |
| `MONGODB_DATABASE`        | Default MongoDB database (otherwise uses the URL database)         | —                        |
| `PROMETHEUS_BASE_URL`     | Prometheus HTTP base URL                                           | —                        |
| `PROMETHEUS_URL`          | Fallback for `PROMETHEUS_BASE_URL`                                 | —                        |
| `PROMETHEUS_TOKEN`        | Optional Prometheus bearer token                                   | —                        |
| `PROMETHEUS_USERNAME`     | Optional Prometheus basic-auth username                            | —                        |
| `PROMETHEUS_PASSWORD`     | Optional Prometheus basic-auth password                            | —                        |
| `GRAFANA_BASE_URL`        | Grafana HTTP base URL for `grafana_tool` (`GRAFANA_URL` fallback)  | —                        |
| `GRAFANA_TOKEN`           | Grafana bearer token (service-account token or API key)            | —                        |
| `GRAFANA_API_KEY`         | Fallback for `GRAFANA_TOKEN`                                       | —                        |
| `GRAFANA_USERNAME`        | Grafana basic-auth username                                        | —                        |
| `GRAFANA_PASSWORD`        | Grafana basic-auth password                                        | —                        |
| `MINIO_URL`               | MinIO/S3 endpoint for `minio_tool` (`S3_ENDPOINT` fallback)        | —                        |
| `MINIO_ACCESS_KEY`        | S3 access key (`AWS_ACCESS_KEY_ID` fallback)                       | —                        |
| `MINIO_SECRET_KEY`        | S3 secret key (`AWS_SECRET_ACCESS_KEY` fallback)                   | —                        |
| `MINIO_REGION`            | S3 signing region (`AWS_REGION`/`AWS_DEFAULT_REGION` fallback)     | `us-east-1`              |
| `MINIO_SESSION_TOKEN`     | Optional S3 session token (`AWS_SESSION_TOKEN` fallback)           | —                        |
| `CLICKHOUSE_URL`          | ClickHouse HTTP URL for `clickhouse_tool` (`CLICKHOUSE_HTTP_URL`)  | —                        |
| `CLICKHOUSE_USER`         | ClickHouse user                                                    | —                        |
| `CLICKHOUSE_PASSWORD`     | ClickHouse password                                                | —                        |
| `CLICKHOUSE_DATABASE`     | Default ClickHouse database                                        | —                        |
| `ETCD_URL`                | etcd v3 gateway URL for `etcd_tool` (`ETCD_ENDPOINTS` fallback)    | —                        |
| `MILVUS_URL`              | Milvus REST URL for `milvus_tool` (`MILVUS_ADDRESS` fallback)      | —                        |
| `MILVUS_TOKEN`            | Milvus bearer token (or `MILVUS_USERNAME`/`MILVUS_PASSWORD`)       | —                        |
| `MILVUS_DATABASE`         | Default Milvus database                                            | —                        |
| `KAFKA_BROKERS`           | Kafka broker CSV for `kafka_tool`                                  | `localhost:9092`         |
| `KAFKA_CLIENT_ID`         | Kafka client id                                                    | `yukino-mcp`             |
| `KAFKA_SECURITY_PROTOCOL` | Kafka `security.protocol` (e.g. `SASL_SSL`)                        | —                        |
| `KAFKA_SASL_MECHANISM`    | Kafka `sasl.mechanisms` (e.g. `SCRAM-SHA-512`)                     | —                        |
| `KAFKA_USERNAME`          | Kafka SASL username                                                | —                        |
| `KAFKA_PASSWORD`          | Kafka SASL password                                                | —                        |
| `GH_HOST`                 | Optional GitHub CLI Enterprise hostname                            | —                        |
| `GH_ENTERPRISE_TOKEN`     | Optional GitHub CLI Enterprise token                               | —                        |
| `HOST`                    | HTTP transport bind address                                        | `127.0.0.1`              |
| `PORT`                    | HTTP transport port                                                | `3300`                   |

## Troubleshooting

| Symptom                                | Next step                                                                                                                                 |
| -------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| Server never connects                  | Check the executable on the host's PATH, absolute paths in `args` and the selected configuration file. Look for startup errors on stderr. |
| A tool is absent after connecting      | Inspect `/mcp status yukino` and [exposure rules](../yukino/README.md#mcp-commands-and-resources). Deferred tools require discovery.      |
| Search returns no relevant chunks      | Confirm the directory and database path, run `docs_sync`, then check the embedding model and endpoint.                                    |
| HTTP returns 405                       | Connect an MCP client to `/mcp` using Streamable HTTP. A browser address bar sends GET.                                                   |
| HTTP returns 403, 406 or 415           | Check the request origin, `Host`, `Accept` and `Content-Type` against the [transport requirements](#choose-a-transport).                  |
| A view displays only text              | Verify client support for MCP Apps and that `dist/create-app.html` is installed alongside the server.                                     |
| A write failed halfway through a batch | Read the returned partial results and inspect backend state before retrying.                                                              |

## Development

Run from the repository root with the [workspace prerequisites](../../CONTRIBUTING.md#set-up-a-checkout).

```sh
pnpm install --frozen-lockfile
cp -n packages/mcp/.env.example packages/mcp/.env  # edit before using document search
pnpm dev:mcp --config .env  # the dev script runs in packages/mcp
```

| Command                                  | Description                                                |
| ---------------------------------------- | ---------------------------------------------------------- |
| `pnpm dev:mcp`                           | Build the app UI and start stdio with build logs on stderr |
| `pnpm build:mcp`                         | Bundle the server and build the app UI                     |
| `pnpm --filter @yukino.js/mcp test`      | Build the app UI and run Vitest                            |
| `pnpm --filter @yukino.js/mcp check:fix` | Typecheck, lint, format, build and tests                   |
| `pnpm --filter @yukino.js/mcp check`     | Type-check, lint, build once and test the built UI         |

After changing tool titles, descriptions, schemas, annotations or MCP App metadata, run `pnpm sync:go` and review the [Go contracts](../../apps/mcp/internal/tools/contracts.json). Run `pnpm check:generated` to verify the generated files.

The Kafka integration test runs only when `KAFKA_TEST_BROKERS` is set. Use a disposable cluster because the test creates and deletes a topic.

## Layout

```text
mcp/
├── src/
│   ├── main.ts         # startup, transport and shutdown
│   ├── server.ts       # tool registration
│   ├── http.ts         # stateless POST /mcp
│   ├── shared/         # validated configuration and logging
│   └── tools/
│       ├── index.ts    # module registry
│       ├── names.ts    # public names
│       ├── docs/       # chunking, embeddings, indexing and search
│       ├── create-app/ # tool and HTML shell
│       └── operations/ # shared backend request and result helpers
└── tests/
```

Each backend has a directory under [src/tools](src/tools). Follow the [server instructions](AGENTS.md) and refresh the [Go contracts](../../apps/mcp/README.md#tool-contracts) when changing schemas or annotations.
