# Yukino MCP server

Follow the [workspace instructions](../../AGENTS.md). Use Node.js 24.6+.

- Keep stdout reserved for MCP messages in stdio mode. Use the shared logger for diagnostics.
- Define public names in `src/tools/names.ts` and register modules in `src/tools/index.ts`. Keep the input schema, tool description, tests and README examples in sync.
- Read backend settings through `src/shared/config.ts`. Document new variables in the README and use placeholders in `.env.example`.
- Run `pnpm --filter @yukino.js/mcp test` from the repository root. It builds the MCP App UI before Vitest. Use temporary data and mock services for tests.

## Image content

Follow the [tool result contract](README.md#image-results-and-host-responsibilities). Keep the declared MIME type consistent with the bytes and send raw base64 in the protocol field. Leave model-specific compression to the host. Keep HTML app resources separate from image results.

For changes affecting image responses, run `pnpm --filter @yukino.js/yukino exec vitest run tests/mcp-content.test.ts` and `go test ./apps/yukino/mcp`. Check ordering, conversion, unsupported formats and the text retained when a conversion fails.
