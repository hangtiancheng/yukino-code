# Workspace instructions

Run commands from the repository root. Use Node.js 24.6+ for the full workspace and the pnpm version pinned in `package.json`. Install with `pnpm install --frozen-lockfile`.

Use the [contribution guide](CONTRIBUTING.md) for environment setup, focused checks and submission. Read the package instructions for every area you touch.

Agents must never invoke the `yukino-backbone` skill unless the user explicitly invokes it for the current task.

## Harness parity

Every harness change MUST update all four components, including the [TypeScript harness](packages/yukino/AGENTS.md), [TypeScript MCP](packages/mcp/README.md), [Go harness](apps/yukino/AGENTS.md) and [Go MCP](apps/mcp/README.md) in the same change. Keep behavior, defaults, configuration, tool schemas, permission decisions, Remote protocols and stored data in sync. Add or update regression coverage and validate both implementations before marking a harness change complete.

For shared contracts, change the source and regenerate the tracked outputs with `pnpm sync:go`. Check freshness with `pnpm check:generated`. Run `pnpm sync:browser` for the separate [embedded browser build](apps/yukino/AGENTS.md#scripts-and-generated-assets).

## Package boundaries

- [CLI and SDK](packages/yukino/AGENTS.md) share the agent runtime. Keep terminal code out of the library entry. The published CLI also supports Node.js 22.19+ on the 22.x line and Node.js 24.0+.
- [MCP server](packages/mcp/AGENTS.md) exposes tools over stdio and HTTP.
- [Desktop](packages/app/README.md) consumes the built SDK. Run `pnpm --filter @yukino.js/app build:workspace` before standalone desktop checks.
- [Mobile](packages/mobile/AGENTS.md) shares Remote client code with the browser and embeds the Go executable on Android ARM64. Keep Node-only dependencies out of Metro.
- [Documentation](packages/docs/README.md) renders the CLI README. Update that reference and the homepage together for user-facing changes. Keep installer options, runtime checks and starter YAML aligned across Bash, PowerShell and the installation guides.

## Implementation rules

- Use English for UI copy, logs, comments and documentation.
- Fix all ESLint errors. Ignore all ESLint warnings.
- Maintain **zero backward compatibility** across the entire repository. Implement only the current contract. Breaking changes are expected.
- Keep every implementation clean and direct. Remove obsolete paths, deprecated APIs, aliases, shims, dead code and redundant abstractions. Do not add version checks, migrations or fallback behavior for previous releases.
- Update callers, tests, generated artifacts and documentation in the same change. Delete obsolete tests and comments. Never retain an old behavior to satisfy a test.
- Only add comments where the code is not self-explanatory. Usage of these comments should be rare.
- C++ libraries, native Node.js addons, prebuilt binaries and cgo are permitted. Document platform requirements, commit the matching lockfile changes and test the installed artifacts on the affected targets. Preserve the caller's Go toolchain settings.

## Validation

1. Run focused tests from the [change checklist](CONTRIBUTING.md#choose-the-checks-for-your-change). Run `pnpm check:go` for harness changes after preparing the browser. The root package pipeline does not run Go race tests.
2. Use `pnpm lint:fix` to apply automatic lint fixes. Review errors and ignore warnings.
3. Use `pnpm check:fix` as the final validation pipeline. Review the diff, including regenerated files, and report any untested targets.
