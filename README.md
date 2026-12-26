<h1 align="center">Yukino</h1>

<p align="center">
  <strong>Yukino</strong> is a terminal-based AI coding agent — chat with LLMs, edit files, run commands,<br/>and orchestrate multi-agent workflows, all from your terminal.
</p>

<p align="center">
  <a href="https://www.npmjs.com/package/@yukino.js/yukino"><img src="https://img.shields.io/npm/v/@yukino.js/yukino.svg?label=yukino" alt="yukino npm version" /></a>
  <a href="https://nodejs.org"><img src="https://img.shields.io/node/v/@yukino.js/yukino.svg" alt="node version" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/npm/l/@yukino.js/yukino.svg" alt="license" /></a>
</p>

---

## Highlights

- **Run modes**. Work in the terminal or browser, print a single result, connect an editor over ACP, drive a session over stdio RPC, or serve A2A 1.0 on loopback. Embed the same runtime through the Node SDK.
- **Configurable models and tools**. Connect Anthropic Messages, OpenAI Responses, or OpenAI-compatible Chat Completions. Read and patch files, run shells, compose tools in CodeMode, and extend the registry through MCP.
- **Sessions and goals**. Resume, branch, export or rewind a session, compact its context, recall saved memories, and continue toward a persistent goal with a token budget.
- **Parallel work**. Use foreground or background subagents, in-process teams, shared tasks, isolated Git worktrees, and replayable JavaScript workflows.
- **Project resources and permissions**. Load trusted project settings, skills, prompt templates, MCP servers and extensions. Both agents can start with a malformed `.mcp.json`. In valid JSON, a bad server entry leaves other entries available. Configure approvals, hooks, and the optional Bash OS sandbox.
- **Integrations**. Authorize MCP servers through OAuth, view MCP Apps in Remote mode, insert file references from VS Code, and opt in to telemetry and cache warming.

Read the [documentation website](https://hangtiancheng.github.io/yukino-code/#reference) or use the [CLI and SDK reference](./packages/yukino/README.md) in this repository.

## Installation

The CLI needs **Node.js 22.19 or later on the 22.x line, or Node.js 24+**. For the MCP server or a full workspace checkout, use **Node.js 24.6+**.

```sh
npm install -g @yukino.js/yukino
yukino --version
yukino
```

Start in the directory you want to work on. On first launch, enter your provider, endpoint, API key and model in the login form. Use `/login` to add another provider and `/help` to explore commands. See [Configuration](#configuration) to set up a provider manually.

Run `yukino --yolo` to start in `bypassPermissions` for this invocation only. It leaves the configured permission mode unchanged. Explicit deny and ask rules, project trust, tool restrictions and the OS sandbox still apply. Combining `--yolo` with `--permission-mode` is an error.

### File search and shell commands

The built-in Grep tool tries bundled ripgrep, then system `rg`, then an included JavaScript implementation. The CLI and SDK can start and search files without either binary.

The Node Bash tool and `!` commands try Bash, then `sh`, then `just-bash` for built-in commands and files under the working directory. Explicit shells and OS sandboxes require native execution. The Go harness uses system shells.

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

Use `yukino update` to install a newer release from `latest`, or `yukino update --tag=canary` to track that tag for one update. Remove an npm installation with `npm uninstall -g @yukino.js/yukino`. User settings, credentials and session data remain under `~/.yukino/`.

If your shell cannot find `yukino`, check `npm prefix -g`. Add that directory on Windows or its `bin` subdirectory on macOS and Linux to your PATH, then open a new terminal.

### Via Nix

From a checkout with flakes enabled, run Yukino with Nix on Linux (x86-64 or ARM64) or macOS (Apple Silicon). The flake builds the CLI from source with Node.js 24 and the repository's pnpm lockfile.

```bash
nix run . -- --version
nix profile add .#yukino
```

Use `nix build --no-link .` to build without creating a `result` symlink. The [Nix Docker guide](./nix/README.md) covers Compose setup, CLI-only dependency installation and tests, and how to refresh the package hashes.

## Quick Start

```bash
yukino                              # interactive TUI
yukino -p "explain this codebase"   # print mode (non-interactive, CI-friendly)
yukino --remote                     # open the browser invitation URL printed at startup
yukino --rpc                        # bidirectional JSONL for a local host
yukino --acp                        # ACP v1 over stdio for editors
yukino --acp-ws 0                   # print a private ACP WebSocket URL on a free port
yukino --a2a                        # loopback A2A server on port 18890
```

### Configuration

Configure a provider before using headless modes. Keep Remote and ACP invitation URLs private. Print mode cannot prompt for approval, so commands that require interaction need prior authorization.

The default user config is `~/.yukino/config.yaml`. The minimal YAML below uses an OpenAI Responses endpoint and reads the credential from `OPENAI_API_KEY` in your host environment. Replace the model ID with one available to your account.

```yaml
permission_mode: default
providers:
  - name: openai
    protocol: openai
    base_url: https://api.openai.com/v1
    model: your-model-id
default_provider: 0
```

See the [configuration reference](./packages/yukino/README.md#configuration) for provider settings, environment variables, project preferences, permissions, MCP, hooks and sandboxing.

## Repository Layout

The [pnpm workspace](pnpm-workspace.yaml) covers `packages/*`. The [Go workspace](go.work) covers both modules under `apps/`.

| Package                                  | Description                                                           |
| ---------------------------------------- | --------------------------------------------------------------------- |
| [`@yukino.js/yukino`](./packages/yukino) | The terminal AI coding agent (Node.js)                                |
| [`@yukino.js/mcp`](./packages/mcp)       | Document search, MCP Apps, GitHub, databases and infrastructure tools |
| [`@yukino.js/app`](./packages/app)       | The Electron desktop workspace built on `@yukino.js/yukino`           |
| [`docs`](./packages/docs)                | The Backbone documentation website                                    |
| [`@yukino.js/mobile`](./packages/mobile) | Expo client for Remote with an Android ARM64 local agent              |
| [Go agent](./apps/yukino)                | Go CLI and embeddable SDK with the shared Remote browser              |
| [Go MCP server](./apps/mcp)              | Go implementation of the MCP tool catalog                             |

## Development

Use Node.js 24.6+ for workspace development, Go 1.27.3+ for the Go modules and the pnpm version pinned in [package.json](./package.json). Run these commands from the repository root. The [documentation site](./packages/docs/README.md) builds its reference from [the CLI README](./packages/yukino/README.md).

```bash
pnpm install --frozen-lockfile

pnpm --filter @yukino.js/yukino dev   # launch the TUI from source
pnpm --filter @yukino.js/mcp dev      # run the MCP server over stdio
pnpm --filter @yukino.js/app dev      # launch the desktop app from source
pnpm --filter docs dev                # run the documentation site
```

Run `pnpm check` for repository and package checks or `pnpm lint:fix` and `pnpm check:fix` to apply fixes. For Go, [prepare the shared browser](./apps/yukino/README.md#build-the-go-cli) before `pnpm check:go`. See [desktop tests](./packages/app/README.md#testing) for the separate Playwright and Electron suites.

The build accepts native Node.js modules, C++ libraries and cgo. Go commands inherit the toolchain environment. Check `go env GOOS GOARCH CGO_ENABLED CC CXX` when switching targets. See the [native build checklist](./CONTRIBUTING.md#native-dependencies-and-cross-compilation) for cross-compilation and installation checks.

### Optional Bun development and builds

Run `pnpm install --frozen-lockfile` once to install the workspace dependencies from the shared lockfile. Keep Node.js installed for Electron Forge and the standard validation pipeline. With Bun on your PATH, run these commands from the repository root.

```bash
bun run dev:bun          # run the CLI from TypeScript, e.g. bun run dev:bun --help
bun run dev:bun:mcp      # run the MCP server from TypeScript
bun run dev:bun:docs     # start Vite for the documentation site
bun run dev:bun:app      # build the SDK with Bun, then start Electron Forge
bun run build:bun        # build all four packages
```

For a single package, use `bun run --cwd packages/yukino --bun build` with the desired package directory. Build Yukino before building the desktop app. Bun runs the same tsup and Vite configurations as the pnpm workflow, so both workflows write to the same directories and produce Node-compatible packages. Run one build at a time.

The CLI Vitest suite also checks extension reloading under Bun when the executable is available.

## Contributing

Read the [contribution guide](CONTRIBUTING.md) for setup, staged checks, commit messages and CI. Follow the [code of conduct](CODE_OF_CONDUCT.md). Maintainers coordinate reviews and releases. Please [report vulnerabilities privately](SECURITY.md).

## License

[MIT](./LICENSE) © [hangtiancheng](https://github.com/hangtiancheng)
