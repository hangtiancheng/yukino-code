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

- **Five run modes**. Use the interactive terminal, print, Remote browser, bidirectional stdio RPC, or loopback A2A 1.0 server. Embed the same runtime through the Node SDK.
- **Configurable models and tools**. Connect Anthropic Messages, OpenAI Responses, or OpenAI-compatible Chat Completions. Read and patch files, run shells, compose tools in CodeMode, and extend the registry through MCP.
- **Sessions and goals**. Resume, branch, export or rewind a session, compact its context, recall saved memories, and continue toward a persistent goal with a token budget.
- **Parallel work**. Use foreground or background subagents, in-process teams, shared tasks, isolated Git worktrees, and replayable JavaScript workflows.
- **Project resources and permissions**. Load trusted project settings, skills, prompt templates, MCP servers and extensions. Configure approvals, hooks, and the optional Bash OS sandbox.
- **Integrations**. Authorize MCP servers through OAuth, view MCP Apps in Remote mode, insert file references from VS Code, and opt in to telemetry and cache warming.

Read the [documentation website](https://hangtiancheng.github.io/yukino-code/#reference) or use the [CLI and SDK reference](./packages/yukino/README.md) in this repository.

## Quick Start

The shell installers and npm installation require **Node.js 22.19+ on the 22.x line or 24+**.

### One-line installer

**macOS / Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.sh | bash
```

The installer supports `--uninstall`, `--version=X.Y.Z`, `--alpha`, `--beta`, `--rc`, `--canary`, `--nightly` and `--tag=NAME`:

```bash
curl -fsSL https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.sh | bash -s -- --alpha
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.ps1 | iex
```

The installer supports `-Uninstall`, `-Version X.Y.Z`, `-Alpha`, `-Beta`, `-Rc`, `-Canary`, `-Nightly` and `-Tag NAME`. Options are passed by invoking the downloaded script as a script block:

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.ps1))) -Alpha
```

If you downloaded the script locally, run it with `powershell -ExecutionPolicy Bypass -File install.ps1 [OPTIONS]`.

### Via npm

```bash
npm install -g @yukino.js/yukino
```

### Via Nix

From a checkout with flakes enabled, run Yukino with Nix on Linux (x86-64 or ARM64) or macOS (Apple Silicon). The flake builds the CLI from source with Node.js 24 and the repository's pnpm lockfile.

```bash
nix run . -- --version
nix profile add .#yukino
```

Use `nix build --no-link .` to build without creating a `result` symlink. To refresh the dependency hash after changing the CLI's dependencies, set `pnpmDeps.hash` in `nix/package.nix` to `lib.fakeHash`, run the build, and use the reported hash. When bumping pnpm, also refresh the platform tarball hashes in `nix/pnpm.nix`.

### Run it

```bash
yukino                              # interactive TUI
yukino -p "explain this codebase"   # print mode (non-interactive, CI-friendly)
yukino --remote                    # open the browser invitation URL printed at startup
yukino --rpc                       # bidirectional JSONL for a local host
yukino --a2a                       # loopback A2A server on port 18890
```

### Configuration

Run `yukino` and use `/login` to configure a model provider. The TUI opens this form automatically for an empty configuration. The other run modes require a configured provider.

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

This is a pnpm monorepo (workspace `packages/*`):

| Package                                  | Description                                                      |
| ---------------------------------------- | ---------------------------------------------------------------- |
| [`@yukino.js/yukino`](./packages/yukino) | The terminal AI coding agent (Node.js)                           |
| [`@yukino.js/mcp`](./packages/mcp)       | Official Yukino MCP tools collection — semantic doc search (RAG) |
| [`@yukino.js/app`](./packages/app)       | The Electron desktop workspace built on `@yukino.js/yukino`      |
| [`docs`](./packages/docs)                | The Backbone documentation website                               |

## Development

The docs package uses `file:../../../yukino.js/packages/backbone`. Place the `yukino.js` checkout beside `yukino-code`, then install and build `@yukino.js/backbone` in that checkout before running the commands below. The site builds its reference from [the CLI README](./packages/yukino/README.md).

```bash
pnpm install                          # use the pnpm version in package.json

pnpm --filter @yukino.js/yukino dev   # launch the TUI from source
pnpm --filter @yukino.js/app dev      # launch the desktop app from source
pnpm --filter docs dev               # run the documentation site
```

## License

[MIT](./LICENSE) © [hangtiancheng](https://github.com/hangtiancheng)
