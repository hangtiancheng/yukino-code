# Contributing to Yukino

Read the [code of conduct](CODE_OF_CONDUCT.md) and the [workspace instructions](AGENTS.md). For sensitive issues, follow the [private reporting process](SECURITY.md). For other bugs, include the affected client, version, operating system, minimal reproduction, expected result and actual result. Remove credentials and private data from all examples.

[Setup](#set-up-a-checkout) · [Choose checks](#choose-the-checks-for-your-change) · [Native builds](#native-dependencies-and-cross-compilation) · [Submit](#submit-a-change) · [Go release](#publish-the-go-module)

## Plan a contribution

| Change                       | Start with                                                                                               | Include in review                                                                                                     |
| ---------------------------- | -------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| Agent behavior or protocol   | [Node](packages/yukino/AGENTS.md) and [Go](apps/yukino/AGENTS.md)                                        | Matching behavior in both harnesses and both MCP implementations, regression tests and any generated contract changes |
| MCP tool                     | [Node catalog](packages/mcp/README.md#tools) and [Go contracts](apps/mcp/README.md#tool-contracts)       | Input schema, side effects, errors, backend settings and an example                                                   |
| Desktop or mobile experience | [Desktop](packages/app/README.md) or [Mobile](packages/mobile/README.md)                                 | Reproduction steps, redacted screenshots, platform coverage and verification of affected host behavior                |
| User documentation           | [CLI reference](packages/yukino/README.md) and [homepage sources](packages/docs/README.md#where-to-edit) | Verified commands, working links and any changed defaults                                                             |

Keep changes focused. Breaking changes are welcome. Remove obsolete behavior, compatibility branches and stale tests. Explain the migration in the pull request and update callers and examples in the same change.

## Set up a checkout

Use Git, Node.js 24.6 or newer and the exact pnpm release in the root [package.json](package.json). The two Go modules use Go 1.27.3 or newer and Make. Race tests require a working Go race detector toolchain. On macOS and Linux, install Bash and PowerShell (`pwsh`) for both installer tests.

Run commands from the repository root.

```sh
node --version
pnpm --version
pnpm install --frozen-lockfile
pnpm --filter docs test
```

See the [workspace command table](README.md#development) for each client. The docs test validates the generated reference and English catalog without a provider. To work on the CLI, use `pnpm dev`. For an offline exercise of session events, queues and branching, build the CLI and run `node packages/yukino/examples/sdk.ts`.

For a single check across packages, use `pnpm lint`, `pnpm typecheck` or `pnpm test`. Run `pnpm build` first on a fresh checkout so the desktop and mobile clients can load the SDK and CLI tests can launch the built executable. To check one package, run `pnpm --filter <package> check`. Use `format:check` in the same way to check formatting without rewriting files.

The install runs Husky's `prepare` script. Run `pnpm prepare` to reinstall the hooks after moving a checkout. CI disables local hooks with `HUSKY=0` and runs the checks explicitly.

## Native dependencies and cross-compilation

C++ libraries, native addons, prebuilt binaries and cgo are supported. Check the target operating system, CPU, libc and available prebuilds before changing a native dependency. Record any new compiler or runtime requirements in the affected package guide. Keep third-party install scripts scoped to packages that need them.

### XZ support in the Node shell

Keep optional dependencies enabled. The [JavaScript shell](#node-shell-fallback) uses `node-liblzma` to read and write `.tar.xz` archives. A workspace install can succeed even if pnpm skips this addon. The Go CLI uses system shells and does not need these headers.

| Platform                 | Build tools and headers                                                                                                                                        |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Linux (Debian or Ubuntu) | Run `apt install build-essential python3 pkg-config liblzma-dev` as root.                                                                                      |
| macOS                    | Run `xcode-select --install` for the Xcode Command Line Tools, then `brew install python pkgconf xz`.                                                          |
| Windows                  | Install Python 3, CMake and Visual Studio Build Tools with **Desktop development with C++** and the Windows SDK. The addon downloads and builds XZ by default. |

On Linux and macOS, check that `pkg-config --modversion liblzma` finds the system library. Run `pnpm install --frozen-lockfile` from the repository root. To verify the installed addon, compress and decompress a small buffer.

```sh
node -e "const xz = require('node-liblzma'); const data = Buffer.from('Yukino'); require('node:assert/strict').deepEqual(xz.unxzSync(xz.xzSync(data)), data)"
```

On Linux, if Clang rejects `-zdefs` or GCC treats an attribute warning in the Node headers as an error, use GCC for this installation only. The command preserves your Go compiler settings.

```sh
CC=gcc CXX=g++ CXXFLAGS="-Wno-error=attributes" pnpm install --frozen-lockfile
```

### Image processing and packaging

Run the following after changing image processing, the CLI bundle or the workspace lockfile.

```sh
pnpm install --frozen-lockfile
pnpm --filter @yukino.js/yukino exec vitest run tests/images.test.ts tests/computer-use.test.ts tests/mcp-content.test.ts tests/build-guards.test.ts
pnpm build:cli
go test -race ./apps/yukino/images ./apps/yukino/mcp
```

Run the [SDK image check](packages/yukino/README.md#verify-an-image-installation) from an installed package. Verify the [desktop production tree](packages/app/README.md#build-and-package) when changing SDK packaging. Refresh the [Nix dependency hash](nix/README.md#refresh-package-hashes) after dependency changes.

### Go builds

Native builds and development servers inherit the Go toolchain settings. The race detector needs a working host compiler. Cross-compiling with cgo requires a compiler and sysroot for the destination. Inspect the active settings and build from the repository root after preparing the browser assets.

```sh
go env GOOS GOARCH CGO_ENABLED CC CXX
make -C apps/yukino build
go build -o apps/mcp/dist/yukino-mcp ./apps/mcp/cmd/yukino-mcp
go version -m apps/yukino/dist/yukino
```

For a multi-target check on a Unix host, use `env -u CGO_ENABLED -u CC -u CXX make -C apps/yukino build-all` to let Go choose defaults for each target. For a specific cgo build, set the target compiler explicitly, for example `CGO_ENABLED=1 CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ make -C apps/yukino build-linux-arm64` with that toolchain installed. Cross-compilation checks linking. Run the resulting binary on the destination to verify dynamic libraries and runtime behavior.

## Node shell fallback

The Node [Bash tool](packages/yukino/src/tools/bash.ts) and `!`/`!!` commands share the same interpreter selection. The [Go harness](apps/yukino/README.md#differences-from-the-node-harness) and local Android sessions use system shells.

1. Discover Bash and then `sh` on absolute PATH entries. If neither can start, launch [the Node helper](packages/yukino/src/tools/bash-worker.ts) with `just-bash`. An explicit `shell_path` or a configured OS sandbox disables automatic JavaScript fallback. Hooks and PowerShell use separate paths.
2. Retry only a missing or unlaunchable interpreter. Once a PID exists the command may have modified files. Return its status, including 126 and 127. Permission errors on the command, cancellation, timeouts and sandbox failures never trigger a retry.
3. Apply `shell_command_prefix` and command permissions before launch. The helper maps the working directory to `ReadWriteFs`, blocks symlink traversal and checks paths with the parent over IPC before reading or writing. Approved changes persist on disk. The helper exposes built-in commands with networking disabled.
4. Use the [shell process manager](packages/yukino/src/tools/shell-process.ts) for background tasks, cancellation and output limits. The helper identifies itself on startup and returns command output when execution finishes.

[Regression tests](packages/yukino/tests/bash-fallback.test.ts) isolate PATH and cover interpreter launch errors, command replay, file access and task management.

## Reload the Go Remote server

Run `pnpm dev:go` from the repository root. Make prepares the embedded browser if it is missing and runs a pinned version of [Air](https://github.com/air-verse/air) with Go. The first run needs network access to download the tool. The server runs in `apps/yukino` and listens on `127.0.0.1:18888`. For a USB-connected Android device, run `adb reverse tcp:18888 tcp:18888` to reach it from the phone.

Air rebuilds on Go source, module, version and embedded asset changes. Test files and build outputs are ignored. A failed build stops the server until the next successful build. Each restart interrupts active work and prints a new invitation. Reconnect using that link and resume a saved session if needed. Press Ctrl+C to stop watching.

See [Android development builds](packages/mobile/README.md#android-development-builds) to test the executable on the device itself.

## Choose the checks for your change

| Area                                                   | Commands and notes                                                                                                                                                              |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [TypeScript agent and SDK](packages/yukino/AGENTS.md)  | `pnpm --filter @yukino.js/yukino exec vitest run tests/project.test.ts tests/mcp-startup.test.ts`                                                                               |
| [Go agent and SDK](apps/yukino/AGENTS.md)              | After browser changes run `pnpm sync:browser`, then run `make -C apps/yukino check`. Use `make -C apps/yukino check-terminal` for terminal changes.                             |
| [Desktop](packages/app/README.md#testing)              | Run `pnpm --filter @yukino.js/app build:workspace` before standalone checks, then `pnpm --filter @yukino.js/app check`. Run the UI and Electron suites for interaction changes. |
| [Mobile](packages/mobile/README.md#develop-and-verify) | Build the SDK with `pnpm build:cli` before `pnpm --filter @yukino.js/mobile check`. Check native changes on the affected platform.                                              |
| MCP servers                                            | Run `pnpm --filter @yukino.js/mcp check` and `go test -race ./apps/mcp/...`. Use local fixtures and mock backends.                                                              |
| [Documentation](packages/docs/README.md)               | Update the CLI README and homepage together, then run `pnpm --filter docs check`.                                                                                               |
| [Nix packages](nix/README.md)                          | Check the fixed-output hashes after changing the lockfile, pnpm or Go dependencies.                                                                                             |

### Shared runtime checks

Every harness change must include the TypeScript and Go agents, both MCP implementations and regression coverage. Check defaults, permissions, tool schemas, trust, Remote messages and persisted data together. Keep the Go version file aligned with the CLI package. Keep terminal UI imports out of the SDK.

```sh
pnpm sync:browser
pnpm sync:go
pnpm check:go
```

### Final validation

Run the root pipeline after focused tests. Start from a known diff because these commands can rewrite files.

```sh
pnpm lint:fix
pnpm check:fix
git diff --check
```

`pnpm check:go` checks both Go modules, including race tests and cross-runtime fixtures. The [Code Mode tests](apps/yukino/tests/code_mode_test.go) resume scripts in both directions between Node and Go and check that interrupted writes are never issued twice. `pnpm check` runs repository and package checks without automatic fixes. `pnpm check:fix` formats files, applies ESLint fixes and runs package checks, builds and tests. Review the resulting diff. If Node exhausts its heap, set `NODE_OPTIONS=--max-old-space-size=8192` for the command.

## Submit a change

1. Create a topic branch. Keep edits focused, write English UI text and documentation, and add tests that reproduce the behavior.
2. Check direct, transitive and optional dependencies before adding or updating packages. Document the target architectures, toolchains and runtime libraries used by native dependencies. Commit lockfile changes with the corresponding manifest changes. Explain each necessary pnpm override beside it and state when it can be removed.
3. Stage the intended files. Review `git diff --cached` before committing and `git show HEAD` afterward to inspect any automatic edits. The [pre-commit hook](.husky/pre-commit) runs ESLint where configured, Prettier and gofmt on matching files, then regenerates tracked outputs from the Git index.
4. Use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/) with a short imperative subject. Separate the body with a blank line. Document incompatible changes and migration steps in a `BREAKING CHANGE:` footer. Test a subject with `echo "docs: clarify project trust" | pnpm exec commitlint`.
5. Open a pull request against `main` using the [review template](.github/pull_request_template.md). Link the issue, describe user impact, list checks and identify untested platforms or release steps.

### Generated files and CI

- Change the CLI version in `packages/yukino/package.json`. Use `pnpm sync:go` to regenerate from the working tree and `pnpm check:generated` for a read-only comparison. Use `pnpm sync:browser` to rebuild the tracked Remote browser separately.
- The [staging script](apps/yukino/scripts/stage-generated.ts) works from a temporary checkout of the index. It stages changed [Go assets](apps/yukino/AGENTS.md#scripts-and-generated-assets) and [MCP contracts](apps/mcp/README.md#tool-contracts) and stops on conflicting unstaged edits. Resolve the conflicting edits and review the staged sources before retrying.
- [CI](.github/workflows/ci.yml) checks the repository, commit messages, five pnpm packages and both Go modules. Desktop CI also runs browser and native Electron tests. Documentation deploys after a successful push to `main`.

## Publish the Go module

The [release script](apps/yukino/scripts/release.ts) publishes one annotated tag for the CLI, SDK and library under `apps/yukino`. The separate Go MCP module and npm packages have their own versions. Run `pnpm test:release` to exercise the workflow against a temporary local Git remote.

1. Set the new version in [the CLI manifest](packages/yukino/package.json). Use an unprefixed semantic version such as `0.0.31`. The current Go module path supports major versions 0 and 1.
2. Regenerate the version and shared contracts, rebuild the embedded browser and verify both Go modules.

   ```sh
   pnpm sync:go
   pnpm sync:browser
   pnpm check:generated
   pnpm check:go
   git status --short
   ```

3. Review and commit the manifest, [LATEST](apps/yukino/LATEST), generated changes and the complete browser directory. Use `git add -A -- apps/yukino/remote/browser/dist` to include new filenames and remove obsolete ones. Push the release commit through the normal branch workflow.
4. At the release commit, run `pnpm release:go --dry-run`. Check the printed commit and tag, for example `apps/yukino/v0.0.31`. The preview only reads local Git state. Run `pnpm release:go` to create the tag and push that single ref to `origin`.

The script compares the committed versions, checks the embedded browser entry and its linked assets, and rejects pending changes to `LATEST` or the bundle. If the push fails, retry at the same commit to reuse the local tag. For a different commit, publish a new version.

From a separate Go module, verify the published version using the tag's version suffix. Replace `v0.0.31` with the version just published.

```sh
go get github.com/hangtiancheng/yukino-code/apps/yukino@v0.0.31
go install github.com/hangtiancheng/yukino-code/apps/yukino/cmd/yukino@v0.0.31
yukino --version
```

See the [Go installation guide](apps/yukino/README.md#install-the-go-cli) for the executable path and [library guide](apps/yukino/README.md#go-library) for public imports.

## License

Contributions are distributed under the repository's [MIT license](LICENSE).
