# Yukino MCP server

Follow the [workspace instructions](../../AGENTS.md). Use Node.js 24.6+ and run commands from the repository root.

## Server boundaries

- Keep stdout reserved for MCP messages in stdio mode. Use the shared logger for diagnostics.
- Define public names in `src/tools/names.ts` and register modules in `src/tools/index.ts`. Keep the input schema, tool description, tests and README examples in sync.
- Read backend settings through `src/shared/config.ts`. Document new variables in the README and use placeholders in `.env.example`. Update [JSON mappings](src/shared/settings.json) and the example files in both MCP directories.
- Run `pnpm --filter @yukino.js/mcp test` from the repository root. It builds the MCP App UI before Vitest. Use temporary data and mock services for tests.

## Change a tool contract

1. Update the [public names](src/tools/names.ts), [module registry](src/tools/index.ts), handler and tests. Cover validation, successful replies, errors, cancellation and any partial results. Keep startup independent of optional backends.
2. Update the [tool catalog](README.md#tools) with a small `tools/call` example. Document credentials, side effects, output limits and backend-specific settings. Keep secrets out of fixtures.
3. Update the [Go implementation](../../apps/mcp/README.md#tool-contracts). Keep the [generator](scripts/go-contracts.ts) faithful to the published tool schemas. Regenerate and inspect `apps/mcp/internal/tools/contracts.json` with `pnpm sync:go`.
4. Verify stdio discovery and HTTP behavior. Check both hosts when the result affects tool routing, permissions, images or MCP Apps.

```sh
pnpm --filter @yukino.js/mcp check
go vet ./apps/mcp/...
go test -race ./apps/mcp/...
pnpm check:generated
```

The Kafka integration test mutates a cluster. Only set `KAFKA_TEST_BROKERS` for a disposable test environment.

## Image content

Follow the [tool result contract](README.md#image-results-and-host-responsibilities). Keep the declared MIME type consistent with the bytes and send raw base64 in the protocol field. Leave model-specific compression to the host. Keep HTML app resources separate from image results.

For changes affecting image responses, run `pnpm --filter @yukino.js/yukino exec vitest run tests/mcp-content.test.ts` and `go test ./apps/yukino/mcp`. Check ordering, conversion, unsupported formats and the text retained when a conversion fails.
