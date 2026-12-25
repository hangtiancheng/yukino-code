# Workspace instructions

Run commands from the repository root. Use Node.js 24.6+ for the full workspace and the pnpm version pinned in `package.json`. Install with `pnpm install --frozen-lockfile`.

## Harness parity

Every harness change MUST update both the [TypeScript harness](packages/yukino/AGENTS.md), [TypeScript MCP](packages/mcp/README.md) and the [Go harness](apps/yukino/AGENTS.md), [Go MCP](apps/mcp/README.md) in the same change. Keep behavior, defaults, configuration, tool schemas, permission decisions, Remote protocols and stored data in sync. Add or update regression coverage and validate both implementations before marking a harness change complete.

## Package boundaries

- [CLI and SDK](packages/yukino/AGENTS.md) share the agent runtime. Keep terminal code out of the library entry. The published CLI also supports Node.js 22.19+ on the 22.x line and Node.js 24.0+.
- [MCP server](packages/mcp/AGENTS.md) exposes tools over stdio and HTTP.
- [Desktop](packages/app/README.md) consumes the built SDK. Run `pnpm --filter @yukino.js/app build:workspace` before standalone desktop checks.
- [Documentation](packages/docs/README.md) renders the CLI README. Update that reference and the homepage together for user-facing changes. Keep installer options, runtime checks and starter YAML aligned across Bash, PowerShell and the installation guides.

## Changes and validation

- Use English for UI copy, logs, comments and documentation.
- Fix all ESLint errors. Ignore all ESLint warnings.
- Use `pnpm lint:fix` to automatically correct lint errors.
- ZERO backward compatibility. Breaking changes are expected, acceptable, and preferred over legacy support.
- NEVER maintain conditional logic for older versions, dead code, deprecated APIs, or shim layers. Remove them aggressively.
- If fixing a bug or updating/implementing a valuable feature causes old tests to fail, follow ZERO backward compatibility: implement the correct behavior, update or remove obsolete tests, and update all outdated comments. NEVER preserve defective behavior or add compatibility logic merely to satisfy old tests.
- Use `pnpm check:fix` as the final validation pipeline.
- Only add comments where the code is not self-explanatory. Usage of these comments should be rare.
- Do not introduce dependencies that provide or require C++ native capabilities, including transitive or optional dependencies, native addons, C++ build toolchains, and prebuilt C++ binaries. `sharp` is explicitly prohibited. Check the dependency tree before adding or upgrading packages; choose alternatives without C++ native capabilities.
