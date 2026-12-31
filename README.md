<h1 align="center">Yukino</h1>

<p align="center">
  <strong>A coding agent for your own workspace.</strong><br/>
  Investigate a failure, review a plan, and follow the changes from the terminal, desktop, browser or phone.
</p>

<p align="center">
  <a href="https://www.npmjs.com/package/@yukino.js/yukino"><img src="https://img.shields.io/npm/v/@yukino.js/yukino.svg?label=yukino" alt="yukino npm version" /></a>
  <a href="https://nodejs.org"><img src="https://img.shields.io/node/v/@yukino.js/yukino.svg" alt="node version" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/npm/l/@yukino.js/yukino.svg" alt="license" /></a>
</p>

[Quick start](#quick-start) · [Installation](#installation) · [Development](#development) · [CLI reference](packages/yukino/README.md) · [Go guide](apps/yukino/README.md) · [MCP tools](packages/mcp/README.md#tools) · [Documentation site](https://hangtiancheng.github.io/yukino-code/#reference)

Yukino connects your project to Anthropic Messages, OpenAI Responses or an OpenAI-compatible Chat Completions endpoint. Choose a Node.js or Go host. The host reads files, runs tools and keeps session history. The provider receives the context for each model request.

## Quick Start

Install the Node CLI with **Node.js 22.19+ on the 22.x line or Node.js 24+**. For other installation methods, see [Installation](#installation).

```sh
npm install -g @yukino.js/yukino
yukino --version
```

1. Open a terminal in your project and run `yukino`. Review the project path and any requested resources. You can skip them and still explore the code.
2. If prompted, enter a provider name, protocol, base URL, API key and model ID. Use `/login` to add a provider later. For automation, [configure the host](#configuration) first.
3. Try `/plan Trace one failing test to its implementation and propose a minimal fix`. Choose **Keep planning** to stop at the proposal, request changes or approve with confirmations enabled. Review each proposed edit and command.
4. Check the diff and test output. Later, run `yukino --continue` in the same directory or `yukino --resume` to choose a saved session.

For a first request without tool calls, pipe a reviewed diff to the configured model. This sends the diff to your provider.

```sh
git diff --cached | yukino -p "Flag regressions in this staged diff" --stdin --no-tools --no-project-resources --no-persist
```

This review runs in memory and cannot be resumed. To save it, omit `--no-persist`. A temporary review leaves your latest saved session unchanged. Continue in the same directory with `yukino --continue --no-tools --no-project-resources` to keep the same restrictions.

From a different directory, add `--cwd /absolute/path/to/project` to select the original project. See [session selection](packages/yukino/README.md#continue-a-saved-conversation) for a complete example.

## Highlights

| When you need to…                 | Use                                                                                                                                                                                                                                                                 |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Inspect a codebase before editing | [Plan mode](packages/yukino/README.md#planning-and-approval), file search, image attachments and reviewable patches                                                                                                                                                 |
| Try a different approach          | [Session trees](packages/yukino/README.md#project-trust-and-session-trees), forks and checkpoints with optional tracked file restoration                                                                                                                            |
| Finish work across several turns  | A [persistent goal](packages/yukino/README.md#persistent-goals) with a token budget, pause and resume controls                                                                                                                                                      |
| Split independent work            | [Subagents and teams](packages/yukino/README.md#worker-lifecycle) with shared tasks, mailboxes and optional Git worktrees                                                                                                                                           |
| Repeat a procedure                | [Skills and prompts](packages/yukino/README.md#skills-and-prompts), Code Mode in [Node](packages/yukino/README.md#codemode) or [Go](apps/yukino/README.md#code-mode) for composing tools, or [workflows](packages/yukino/README.md#workflows) with a replay journal |
| Connect external services         | [MCP](packages/yukino/README.md#mcp-commands-and-resources) with per-tool visibility, OAuth, resources and interactive MCP Apps                                                                                                                                     |

## Choose an interface

| Interface                                                           | Start here                                                                                          | Where work runs                                                 |
| ------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| Terminal                                                            | `yukino` or [install the Go CLI](apps/yukino/README.md#install-the-go-cli)                          | Current project on the CLI host                                 |
| [Desktop](packages/app/README.md)                                   | Open a project in the Electron app                                                                  | Local Node SDK, alongside the editor, terminal and mini monitor |
| [Browser](packages/yukino/README.md#remote-mode-browser-and-mobile) | `yukino --remote` and open the invitation                                                           | CLI host, listening on loopback by default                      |
| [Mobile](packages/mobile/README.md)                                 | Paste a reachable invitation on iOS or Android                                                      | Connected host, or the on-device Go process on Android ARM64    |
| Automation                                                          | `yukino -p "Explain the test suite" --output-format stream-json`                                    | One non-interactive run with a final result event               |
| Editors and services                                                | `yukino --rpc` for JSONL, `yukino --a2a` for loopback A2A, Node CLI `--acp` or `--acp-ws 0` for ACP | CLI subprocess or server                                        |
| Embedded application                                                | [Node SDK](packages/yukino/README.md#library-build) or [Go SDK](apps/yukino/README.md#go-sdk)       | Your application owns the session lifecycle                     |

**Keep invitations private.** Remote clients can read and edit project files directly. Use the [mobile connection guide](packages/mobile/README.md#connect-to-a-computer) for LAN and HTTPS setup.

## Installation

Both CLIs install a command named `yukino`. Choose one for your shell. If you install both, check which executable comes first with `command -v yukino` or `Get-Command yukino` in PowerShell.

| Host                                               | Requirement                            | Install or update                                                               |
| -------------------------------------------------- | -------------------------------------- | ------------------------------------------------------------------------------- |
| [Node CLI](packages/yukino/README.md#installation) | Node.js 22.19+ on the 22.x line or 24+ | `npm install -g @yukino.js/yukino`                                              |
| [Go CLI](apps/yukino/README.md#install-the-go-cli) | Go 1.27.3+                             | `go install github.com/hangtiancheng/yukino-code/apps/yukino/cmd/yukino@latest` |

The Go executable includes the Remote browser. For integration in a Go application, choose [managed sessions](apps/yukino/README.md#go-sdk) or [lower-level packages](apps/yukino/README.md#go-library). The standalone [Node MCP server](packages/mcp/README.md#getting-started) and workspace development require Node.js 24.6+.

### File search and shell commands

The Node Grep tool tries bundled ripgrep, then system `rg`, then an included JavaScript implementation. The CLI and SDK can start and search files without either binary.

The Node Bash tool and `!` commands try Bash, then `sh`, then `just-bash` for built-in commands and files under the working directory. Explicit shells and OS sandboxes require native execution. The Go harness uses system shells. For XZ support in the Node fallback, see the [native build instructions](CONTRIBUTING.md#native-dependencies-and-cross-compilation).

### Image support

Attach a PNG, JPEG, GIF or WebP file with `@path/to/image.png`. The Node CLI and SDK use [sharp](https://sharp.pixelplumbing.com/install/) and libvips for large attachments and ComputerUse screenshots. Keep optional dependencies enabled for native performance. If the native binding fails to load, the image worker automatically uses the included WebAssembly build.

The [image guide](./packages/yukino/README.md#images-and-screenshots) covers file limits, re-encoding, metadata and troubleshooting. The [Go agent](./apps/yukino/README.md#images-and-screenshots) uses Go codecs, including when it runs locally on Android.

### Installer scripts

The scripts install the CLI globally through npm. After a successful install they create [a starter configuration](./packages/yukino/README.md#configuration) if missing. It disables automatic memory and contains no providers, hooks or MCP servers. Existing files are preserved. Review the [Bash](./install.sh) or [PowerShell](./install.ps1) script before running it.

**macOS and Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.sh | bash
```

**Windows PowerShell 5.1 or PowerShell 7**

```powershell
& ([scriptblock]::Create((Invoke-RestMethod https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.ps1)))
```

Choose at most one option. For example, from a checkout run `bash install.sh --tag=canary` or `& .\install.ps1 -Tag canary`. Use `npm view @yukino.js/yukino dist-tags` to see which tags are published.

| Action                 | Bash                                                          | PowerShell                                              |
| ---------------------- | ------------------------------------------------------------- | ------------------------------------------------------- |
| Pin a version          | `--version=X.Y.Z`                                             | `-Version X.Y.Z`                                        |
| Select a tag           | `--tag=NAME`                                                  | `-Tag NAME`                                             |
| Tag shortcuts          | `--alpha`, `--beta`, `--rc`, `--canary`, `--nightly`, `--dev` | `-Alpha`, `-Beta`, `-Rc`, `-Canary`, `-Nightly`, `-Dev` |
| Remove the npm package | `--uninstall`                                                 | `-Uninstall`                                            |
| Show help              | `--help`                                                      | `-Help`                                                 |

### Update and uninstall

For a Go installation, repeat the [Go install command](apps/yukino/README.md#install-the-go-cli) to update. Remove the installed executable to uninstall.

For an npm installation, use `yukino update` to install a newer release from `latest`, or `yukino update --tag=canary` to track that tag for one update. Remove an npm installation with `npm uninstall -g @yukino.js/yukino`. User settings, credentials and session data remain under `~/.yukino/`.

If your shell cannot find `yukino`, check `npm prefix -g`. Add that directory on Windows or its `bin` subdirectory on macOS and Linux to your PATH, then open a new terminal.

### Via Nix

From a checkout with flakes enabled, run Yukino with Nix on Linux (x86-64 or ARM64) or macOS (Apple Silicon). The flake builds both CLIs from source. The default output uses Node.js 24 and the repository’s pnpm lockfile.

```bash
nix run . -- --version
nix run .#yukino-go -- --version
nix profile add .#yukino
```

Use `nix build --no-link .` to build without creating a `result` symlink. The [Nix Docker guide](./nix/README.md) covers Compose setup, CLI-only dependency installation and tests, and how to refresh the package hashes.

## Configuration

Run `yukino --yolo` to start in `bypassPermissions` for this invocation only. Explicit deny and ask rules, project trust, tool restrictions and the OS sandbox still apply. Combining `--yolo` with `--permission-mode` is an error.

Print mode cannot answer approval prompts. Preauthorize only the operations the job needs or use an interactive session. `--no-persist` keeps the conversation in memory. Tools and diagnostics can still write files.

The default user config is `~/.yukino/config.yaml`. The minimal YAML below uses an OpenAI Responses endpoint and reads the credential from `OPENAI_API_KEY` in your host environment. Replace the model ID with one available to your account.

```yaml
permission_mode: default
providers:
  - name: openai
    protocol: openai
    base_url: https://api.openai.com/v1
    model: your-model-id
default_provider: 0
enable_memory: false
```

Automatic memory defaults to on when the field is absent. This example and the installer starter turn it off. See the [configuration reference](./packages/yukino/README.md#configuration) for provider settings, environment variables, project preferences, permissions, MCP, hooks and sandboxing.

## Repository Layout

The [pnpm workspace](pnpm-workspace.yaml) covers `packages/*`. The [Go workspace](go.work) covers both modules under `apps/`.

| Package                                  | Description                                                                                                                |
| ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| [`@yukino.js/yukino`](./packages/yukino) | Node CLI, session SDK, RPC protocol and Remote browser                                                                     |
| [`@yukino.js/mcp`](./packages/mcp)       | Document search, MCP Apps, GitHub, databases and infrastructure tools                                                      |
| [`@yukino.js/app`](./packages/app)       | The Electron desktop workspace built on `@yukino.js/yukino`                                                                |
| [`docs`](./packages/docs)                | The server-rendered React documentation website                                                                            |
| [`@yukino.js/mobile`](./packages/mobile) | Expo client for Remote with an Android ARM64 local agent                                                                   |
| [Go agent](./apps/yukino)                | Go CLI and embeddable SDK with the shared Remote browser                                                                   |
| [Go MCP server](./apps/mcp)              | [Go server settings](apps/mcp/README.md#configuration-and-transports) for the same 15 tools over stdio and Streamable HTTP |

## Development

Use Node.js 24.6+ for workspace development, Go 1.27.3+ for the Go modules and the pnpm version pinned in [package.json](./package.json). Run these commands from the repository root. The [documentation site](./packages/docs/README.md) builds its reference from [the CLI README](./packages/yukino/README.md).

```sh
pnpm install --frozen-lockfile
pnpm dev
```

Use `pnpm` to list workspace commands and `make -C apps/yukino help` for Go targets.

| Component        | Develop                                             | Build                                                                           |
| ---------------- | --------------------------------------------------- | ------------------------------------------------------------------------------- |
| Node CLI and SDK | `pnpm dev`                                          | `pnpm build:cli`                                                                |
| Go CLI           | `pnpm dev:go` starts Remote with automatic restarts | `pnpm build:go`                                                                 |
| Remote browser   | `pnpm --filter @yukino.js/yukino dev:browser`       | `pnpm build:browser` for Node or `pnpm sync:browser` to rebuild and embed in Go |
| MCP servers      | `pnpm dev:mcp` for Node stdio                       | `pnpm build:mcp` or `pnpm build:go:mcp`                                         |
| Desktop          | `pnpm dev:app`                                      | `pnpm build:app` includes the SDK                                               |
| Mobile           | `pnpm dev:mobile` starts Metro                      | [Native development builds](packages/mobile/README.md#develop-and-verify)       |
| Documentation    | `pnpm dev:docs`                                     | `pnpm build:docs`                                                               |

`pnpm build` builds the four pnpm packages with build scripts. Use `pnpm check` for workspace checks or `pnpm check:fix` to apply formatting and lint fixes as well. Run `pnpm check:go` separately for both Go modules. See the [checklist](CONTRIBUTING.md#choose-the-checks-for-your-change) for focused tests and [desktop checks](packages/app/README.md#testing) for Playwright and Electron.

The build accepts native Node.js modules, C++ libraries and cgo. Go commands inherit the toolchain environment. Check `go env GOOS GOARCH CGO_ENABLED CC CXX` when switching targets. See the [native build checklist](./CONTRIBUTING.md#native-dependencies-and-cross-compilation) for cross-compilation and installation checks.

### Optional Bun development and builds

Run `pnpm install --frozen-lockfile` once to install the workspace dependencies from the shared lockfile. Keep Node.js installed for Electron Forge and the standard validation pipeline. With Bun on your PATH, run these commands from the repository root.

```bash
bun run dev:bun          # run the CLI from TypeScript, e.g. bun run dev:bun --help
bun run dev:mcp:bun      # run the MCP server from TypeScript
bun run dev:docs:bun     # start Vite for the documentation site
bun run dev:app:bun      # build the SDK with Bun, then start Electron Forge
bun run build:bun        # build all four packages
```

For a single package, use `bun run --cwd packages/yukino --bun build` with the desired package directory. Build Yukino before building the desktop app. Bun runs the same tsup and Vite configurations as the pnpm workflow, so both workflows write to the same directories and produce Node-compatible packages. Run one build at a time.

The CLI Vitest suite also checks extension reloading under Bun when the executable is available.

## Contributing

Read the [contribution guide](CONTRIBUTING.md) for setup, staged checks, commit messages and CI. Follow the [code of conduct](CODE_OF_CONDUCT.md). Maintainers coordinate reviews and releases. Please [report vulnerabilities privately](SECURITY.md).

## License

[MIT](./LICENSE) © [hangtiancheng](https://github.com/hangtiancheng)
