# Yukino for Go

Run commands from the repository root. The root workspace instructions also apply. Use Go 1.27.3+, Node.js 24.6+ and the pnpm version pinned in the root `package.json`. Install workspace dependencies with `pnpm install --frozen-lockfile`.

## Implementation

- Compare behavior with the corresponding implementation and tests under `packages/yukino`. Preserve user-visible defaults, command names, wire formats, tool schemas, trust decisions and stored data. Use idiomatic Go. ACP and its WebSocket transport are outside the Go port.
- Keep the CLI in `cmd/yukino` and terminal code in `internal/ui`. Public packages must be usable by an embedded host without terminal initialization or process exit handlers. Reuse the shared runtime and tool registry across hosts.
- Keep [VERSION.md](VERSION.md) to one unprefixed semantic version matching [the TypeScript package](../../packages/yukino/package.json). Go embeds this file in the module root and Nix reads it for package metadata. Use `yukino.Version()` in Go.
- Prefer existing libraries and actively maintained Go dependencies. Inspect the full dependency tree for C++ requirements before changing dependencies. Keep the CLI buildable with `CGO_ENABLED=0`.
- Bound concurrency, honor context cancellation and join workers on shutdown. Preserve event ordering where it affects transcripts and tool results. Use the race detector and benchmark the affected operations with `-benchmem`.
- Remove obsolete code, compatibility branches, shims and outdated tests when behavior changes. Comment only where the intent is difficult to infer.
- Update [README.md](README.md) for user-facing or embedding changes. Keep maintenance instructions here.

## Test layout

Keep Go tests beside the package they exercise. Put shared cross-runtime tests and their TypeScript drivers in `tests/`. Keep package-specific fixtures in `testdata/` so Go skips them during package discovery. The SDK consumer test copies its fixture into a fresh module with the workspace disabled.

## Scripts and generated assets

Use strict TypeScript for project scripts in `scripts/` and cross-runtime fixtures in `tests/`. Validate external input and keep each script connected to a build, generator or test. The JavaScript in `internal/js_vm/` runs inside QuickJS. Go embeds the bridge and both generated preludes.

| When the source changes        | Run from the repository root                                                                        |
| ------------------------------ | --------------------------------------------------------------------------------------------------- |
| Browser client                 | `pnpm --filter @yukino.js/yukino build:browser` followed by `make -C apps/yukino sync-browser-dist` |
| Terminal palettes              | `go generate ./apps/yukino/internal/ui`                                                             |
| CodeMode or Workflow prelude   | `go generate ./apps/yukino/internal/js_vm`                                                          |
| Remote server failure behavior | `make -C apps/yukino generate-host-failures` and review the fixture diff                            |

## Validation

- Run `make -C apps/yukino check` for formatting, vet, race tests, live TypeScript comparisons, fixture freshness, strict type checking and ESLint. Use `make -C apps/yukino check-scripts` for script-only edits.
- Run `make -C apps/yukino check-terminal` for terminal changes on Linux or macOS. Check startup trust, settings, paste, resize, cancellation and restoration of terminal state. Use a native terminal to check fonts, clipboard and selection.
- Run `make -C apps/yukino check-storage check-rpc check-tools` to repeat the SQLite, protocol and tool comparisons without cached test results.
- For coverage, run `YUKINO_TS_INTEROP=1 go -C apps/yukino test -coverpkg=./... -coverprofile=/tmp/yukino-go.out ./...` and `go -C apps/yukino tool cover -func=/tmp/yukino-go.out`. Compare the affected cases with `pnpm --filter @yukino.js/yukino test:coverage`. Keep local reports outside the source tree.
- Run `make -C apps/yukino cross-compile` for platform and build changes. Cross-compilation checks linking. OS-specific behavior needs native tests.
- Keep the [Go flake package](../../nix/yukino-go.nix) aligned with the CLI and update its vendor hash when the vendored dependency tree changes. See the [Nix validation guide](../../nix/README.md) for the two package outputs, checks and hash refresh commands.
- Follow the root lint instructions and finish with `pnpm check:fix`.
