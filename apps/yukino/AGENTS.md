# Yukino for Go

Run commands from the repository root. The root workspace instructions also apply. Use Go 1.27.3+, Node.js 24.6+ and the pnpm version pinned in the root `package.json`. Install workspace dependencies with `pnpm install --frozen-lockfile`.

## Start with the affected host

| Area                       | Implementation                                                                            | Comparison point                                                                                                                          |
| -------------------------- | ----------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| CLI and terminal           | [Command](cmd/yukino) and [terminal UI](internal/ui)                                      | [Node CLI](../../packages/yukino/src/cli.ts) and [terminal checks](tests/check-terminal-contracts.ts)                                     |
| Embedded sessions          | [SDK](session.go) and [RPC](rpc)                                                          | [SDK consumer](testdata/consumer/consumer_test.go) and [RPC comparison](tests/check-rpc.ts)                                               |
| Remote and Android         | [Remote host](remote) and [Android build](../../packages/mobile/scripts/build-harness.ts) | Shared [browser client](../../packages/yukino/src/remote/browser) and [mobile checks](../../packages/mobile/README.md#develop-and-verify) |
| Tool and storage contracts | [Tools](tools) and [storage](storage)                                                     | [Tool comparison](tests/check-tools.ts), [storage comparison](tests/check-storage.ts) and [Go MCP](../mcp/README.md#tool-contracts)       |

## Implementation

- Compare behavior with the corresponding implementation and tests under `packages/yukino`. Preserve user-visible defaults, command names, wire formats, tool schemas, trust decisions and stored data. Use idiomatic Go.
- Keep the [harness differences](README.md#differences-from-the-node-harness) explicit. ACP over stdio and WebSocket and the `just-bash` shell fallback are Node-only. Go searches files in process and uses system shells for commands, including on Android.
- Keep the CLI in `cmd/yukino` and terminal code in `internal/ui`. Public packages must be usable by an embedded host without terminal initialization or process exit handlers. Reuse the shared runtime and tool registry across hosts.
- Keep [LATEST](LATEST) to one unprefixed semantic version matching [the TypeScript package](../../packages/yukino/package.json). Nix reads this file and Go uses the matching generated constants in `internal/buildinfo`. Use `yukino.Version()` in Go.
- Prefer existing libraries and actively maintained Go dependencies. For cgo or C++ dependencies, document compiler and linker requirements for each target. Let Go select its defaults and respect caller-provided `CGO_ENABLED`, `CC` and `CXX`.
- Bound concurrency, honor context cancellation and join workers on shutdown. Preserve event ordering where it affects transcripts and tool results. Use the race detector and benchmark the affected operations with `-benchmem`.
- Remove obsolete code, compatibility branches, shims and outdated tests when behavior changes. Comment only where the intent is difficult to infer.
- Update [README.md](README.md) for user-facing or embedding changes. Keep maintenance instructions here.

## Image processing

Use `image.DecodeConfig` to check dimensions before allocating the decoded bitmap. Keep the supported formats, pixel budget, screenshot coordinate mapping, passthrough threshold and conversion policy aligned with the [Node worker](../../packages/yukino/src/images/image-worker.ts). Exercise the queue with cancellation and check that the next request can proceed. Run `go test -race ./apps/yukino/images ./apps/yukino/mcp` and the corresponding [Node tests](../../packages/yukino/AGENTS.md#image-processing-and-packaging).

## Test layout

Keep Go tests beside the package they exercise. Put shared cross-runtime tests and their TypeScript drivers in `tests/`. Keep package-specific fixtures in `testdata/` so Go skips them during package discovery. The SDK consumer test copies its fixture into a fresh module with the workspace disabled.

## Scripts and generated assets

Use strict TypeScript for project scripts in `scripts/` and cross-runtime fixtures in `tests/`. Validate external input and keep each script connected to a build, generator or test. The JavaScript in `internal/js_vm/` runs inside QuickJS. Go embeds the handwritten bridge, both generated preludes and the WASM engine from the SDK's pinned `quickjs-wasi` package.

The embedded browser is tracked so a Go-only checkout can build the CLI. Run `pnpm sync:browser` after browser edits and review new and removed hashed files under `remote/browser/dist/`. Make rebuilds a missing browser entry, but an existing bundle can be stale.

Run `pnpm sync:go` to rebuild tracked outputs or `pnpm check:generated` to verify them without writing. The pre-commit hook uses a temporary checkout of the Git index. Review the resulting diff, especially changes to tool schemas and expected behavior. Edit the inputs in `scripts/reference-inputs.ts` to add OpenAI and ComputerUse cases. The generator runs ComputerUse with a mock Linux command runner.

Use `pnpm release:go` to tag and push a prepared Go module release. Follow the [release procedure](../../CONTRIBUTING.md#publish-the-go-module), including staging changed embedded browser assets.

| When the source changes                           | Run from the repository root                                             |
| ------------------------------------------------- | ------------------------------------------------------------------------ |
| Browser client                                    | `pnpm sync:browser`                                                      |
| Terminal palettes                                 | `go generate ./apps/yukino/internal/ui`                                  |
| CodeMode, Workflow or QuickJS                     | `go generate ./apps/yukino/internal/js_vm`                               |
| OpenAI, ComputerUse or MCP contracts and settings | `pnpm sync:go`                                                           |
| Remote server failure behavior                    | `make -C apps/yukino generate-host-failures` and review the fixture diff |

## Validation

- Run `make -C apps/yukino check` for formatting, vet, race tests, live TypeScript comparisons, fixture freshness, strict type checking and ESLint. Use `make -C apps/yukino check-scripts` for script-only edits.
- Run `make -C apps/yukino check-terminal` for terminal changes on Linux or macOS. Check startup trust, settings, paste, resize, cancellation and restoration of terminal state. Use a native terminal to check fonts, clipboard and selection.
- Run `make -C apps/yukino check-storage check-rpc check-tools` to repeat the SQLite, protocol and tool comparisons without cached test results.
- For coverage, run `YUKINO_TS_INTEROP=1 go -C apps/yukino test -coverpkg=./... -coverprofile=/tmp/yukino-go.out ./...` and `go -C apps/yukino tool cover -func=/tmp/yukino-go.out`. Compare the affected cases with `pnpm --filter @yukino.js/yukino test:coverage`. Keep local reports outside the source tree.
- Run `make -C apps/yukino build-all` for platform and build changes. Cross-compilation checks linking. OS-specific behavior needs native tests.
- Keep the [Go flake package](../../nix/yukino-go.nix) aligned with the CLI and update its vendor hash when the vendored dependency tree changes. See the [Nix validation guide](../../nix/README.md) for the two package outputs, checks and hash refresh commands.
- Run `pnpm check:go` to include the second module and its race tests. Follow the [root lint instructions](../../AGENTS.md#validation) and finish with `pnpm check:fix`.
