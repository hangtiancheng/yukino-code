# Yukino CLI and Node SDK

Follow the [workspace instructions](../../AGENTS.md). Run package commands from the repository root.

## Runtime boundaries

- Check CLI arguments in `src/cli.ts`, configuration in `src/config/` and SDK exports in `src/index.ts`. Update the [reference](README.md) and relevant tests when these contracts change.
- Keep the SDK independent of the terminal UI. The build checks library imports and export collisions. Build the Remote browser with `pnpm --filter @yukino.js/yukino build:browser` or run the full package build.
- Run focused tests with `pnpm --filter @yukino.js/yukino exec vitest run tests/<file>.test.ts`. For installer changes, run `tests/install-config-template.test.ts` with Bash and PowerShell (`pwsh`) on PATH on macOS or Linux.

## Select focused coverage

| Change                          | Tests under [tests](tests)                                                          | Also verify                                                                                                 |
| ------------------------------- | ----------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| Project discovery or trust      | `project.test.ts`, `sdk-project-trust.test.ts`                                      | Fresh approval after changed executable declarations                                                        |
| Session and queue behavior      | `sdk-session.test.ts`, `sdk-stream.test.ts`, `rpc.test.ts`                          | Event ordering, cancellation, resume and disposal                                                           |
| Remote protocol or file editing | `remote-parity.test.ts`, `remote-workspace.test.ts`, `remote-browser-types.test.ts` | Go host, [mobile client](../mobile/AGENTS.md) and embedded browser                                          |
| Installer defaults              | `install-config-template.test.ts`                                                   | Both scripts, the three [configuration examples](README.md#configuration) and [homepage](../docs/README.md) |
| Bundle boundaries               | `build-guards.test.ts`, `sdk-entry.test.ts`                                         | Run `node packages/yukino/examples/sdk.ts` after building the package                                       |

Follow the [Go regeneration guide](../../apps/yukino/AGENTS.md#scripts-and-generated-assets) for changes to shared assets. Run the [terminal rendering tests](README.md#terminal-rendering-tests) for input, layout or resize changes. Check clipboard and selection in a real terminal.

## Image processing and packaging

- Keep sharp in the Node image worker. The CLI and SDK builds must resolve it externally so the native loader can find the target-specific packages. Browser and mobile modules may import shared image constants and types.
- Preserve the [image contract](README.md#images-and-screenshots) across file reads, MCP results and ComputerUse. Test the passthrough boundary, the pixel limit, format detection, first-frame conversion, alpha, scaled crops, cancellation and byte budgets. Compare dimensions and media types with the Go tests.
- Run `pnpm --filter @yukino.js/yukino exec vitest run tests/images.test.ts tests/computer-use.test.ts tests/mcp-content.test.ts tests/build-guards.test.ts`. Build the package and run the [installed worker check](README.md#verify-an-image-installation) after changing dependencies, worker entry points or deployment settings.

## Module constants and prompts (src/<module>/)

Every module under `src/` centralizes its module-level constants in `constants.ts` and its model-facing prompt text in `prompts.ts` (create `prompts.ts` only when the module has prompt text; skip `constants.ts` when there is nothing to centralize).

- `prompts.ts` holds text sent to the LLM: system prompts, instructions, reminders, tool `description` strings, guidance rules, agent-card descriptions, and pure text-assembly functions (e.g. `buildSummaryPrompt`, `buildTeammatePrompt`).
- `constants.ts` holds everything else: numeric limits, timeouts, ratios, protocol string keys, markers, filenames, ports, sets/maps, validation regexes, config data (e.g. `THINKING_LEVELS`), and human-facing error/status messages.
- Keep in their original files: zod schemas (with their `z.infer` types), types, classes, executable payloads such as clipboard scripts, function-local literals, and file-local implementation constants that serve one file's internals (e.g. per-dialog `FIELD_KEYS`/`FIELD_LABELS`).
- `constants.ts` and `prompts.ts` are leaf modules: import sibling types with `import type` and never create runtime import cycles.
- Move symbols unchanged (name, value, JSDoc travels with the symbol); extract previously unnamed literals into new SCREAMING_CASE names.
- Never add compatibility re-exports. When a symbol moves, update every importer — including `tests/` — to the new path.
- Follow the flat module barrel pattern. Export shared constants and prompts by name via `export * from "@/module/constants.js";` and `export * from "@/module/prompts.js";` where applicable. Check for name collisions in the library entry.
- The [Remote browser tsconfig](src/remote/browser/tsconfig.json) maps `#/` to browser-local sources and `@/` to the CLI source tree. Import shared theme data from `@/theme/constants.js`. Keep shared code usable in the browser.
