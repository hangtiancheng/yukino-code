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

Use `nix build --no-link .` to build without creating a `result` symlink. The [Nix Docker guide](#validate-yukino-with-nix-in-docker) covers Compose setup, CLI-only dependency installation and tests, and how to refresh the package hashes.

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

The site builds its reference from [the CLI README](./packages/yukino/README.md).

```bash
pnpm install                          # use the pnpm version in package.json

pnpm --filter @yukino.js/yukino dev   # launch the TUI from source
pnpm --filter @yukino.js/app dev      # launch the desktop app from source
pnpm --filter docs dev               # run the documentation site
```

### Optional Bun development and builds

Run `pnpm install` once to install the workspace dependencies from the shared lockfile. Keep Node.js installed for Electron Forge and the standard validation pipeline. With Bun on your PATH (tested with 1.4.5), run these commands from the repository root.

```bash
bun run dev:bun          # run the CLI from TypeScript, e.g. bun run dev:bun --help
bun run dev:bun:mcp      # run the MCP server from TypeScript
bun run dev:bun:docs     # start Vite for the documentation site
bun run dev:bun:app      # build the SDK with Bun, then start Electron Forge
bun run build:bun        # build all four packages
```

For a single package, use `bun run --cwd packages/yukino --bun build` with the desired package directory. Build Yukino before building the desktop app. Bun runs the same tsup and Vite configurations as the pnpm workflow, so both workflows write to the same directories and produce Node-compatible packages. Run one build at a time.

The CLI Vitest suite also checks extension reloading under Bun when the executable is available.

### Validate Yukino with Nix in Docker

The flake packages `@yukino.js/yukino` with Node.js 24 and the pnpm version pinned in the root `package.json`. The [package recipe](./nix/package.nix) takes the CLI sources and workspace lockfile, fetches the CLI dependency graph, and installs the CLI's production dependencies into the Nix output. The desktop app, MCP server, and documentation site are outside this build.

#### Start the Compose service

Use Docker with the Compose plugin. The `nix` service in `~/github/hangtiancheng/docker-compose.yml` uses the `nixos/nix` image, enables flakes, and mounts its own workspace at `/workspace`. For a standalone setup, save this service in a separate `docker-compose.yml`.

```yaml
services:
  nix:
    image: nixos/nix:2.36.0@sha256:746280551ddc1c72177d1a597c05eacac86dfaa18d5d649bf86411278bcd5470
    profiles: [tools]
    stdin_open: true
    tty: true
    working_dir: /workspace
    environment:
      NIX_CONFIG: |
        extra-experimental-features = nix-command flakes
    volumes:
      - ./volumes/nix/workspace:/workspace
```

Set `compose_file` to your Compose file and run these commands from the Yukino checkout on the host. Targeting `nix` explicitly activates its profile. The first build can download the locked nixpkgs input, toolchain, and npm packages. Subsequent runs in the same container can reuse its Nix store.

```bash
compose_file="$HOME/github/hangtiancheng/docker-compose.yml"
docker compose -f "$compose_file" up -d --no-deps nix
docker compose -f "$compose_file" exec -T nix nix --version
docker compose -f "$compose_file" exec -T nix uname -m
```

#### Copy the checkout into the container

The workspace bind mount is relative to the Compose file. Stream a committed revision into a fresh directory to keep the validation independent of the host checkout and its `node_modules`. Replace `HEAD` with the revision you want to test if needed.

```bash
checkout_dir=$(docker compose -f "$compose_file" exec -T nix mktemp -d /tmp/yukino-nix.XXXXXX)
git archive --format=tar HEAD |
  docker compose -f "$compose_file" exec -T nix tar -xf - -C "$checkout_dir"
```

#### Check the flake and the packaged CLI

The Nix build runs an installation check that compares `yukino --version` with the CLI package manifest and runs `yukino --help`. The commands below also exercise the flake app and installation into a temporary profile. They run without provider credentials.

```bash
docker compose -f "$compose_file" exec -T -w "$checkout_dir" nix sh -ec '
  nix flake check --no-write-lock-file
  nix build --no-link --no-write-lock-file .
  nix run --no-write-lock-file . -- --version
  nix run --no-write-lock-file . -- --help

  profile_dir=$(mktemp -d /tmp/yukino-profile.XXXXXX)
  trap '\''rm -rf "$profile_dir"'\'' EXIT
  nix profile add --profile "$profile_dir/profile" --no-write-lock-file .#yukino
  "$profile_dir/profile/bin/yukino" --version

  nix flake check --all-systems --no-build --no-write-lock-file
'
```

The build and CLI runs cover the container's architecture. The last command evaluates the package and app outputs for `aarch64-linux`, `x86_64-linux`, and `aarch64-darwin`. To rebuild and compare against the existing store output on the current architecture, run `nix build --rebuild --no-link .` inside the copied checkout.

#### Run the CLI workspace checks

Use `nix develop` to put Node.js and pnpm on `PATH`. The build environment sets pnpm to offline mode, so unset `pnpm_config_offline` to allow the source install to populate its cache. Run this on the freshly copied workspace. The filter selects the CLI and its workspace dependencies, along with shared root tooling. The desktop app's Electron install step is outside this command.

```bash
docker compose -f "$compose_file" exec -T -w "$checkout_dir" nix \
  nix develop --no-write-lock-file . --command bash -ec '
    unset pnpm_config_offline
    export HUSKY=0
    pnpm --filter "@yukino.js/yukino..." install --frozen-lockfile
    NODE_OPTIONS=--max-old-space-size=4096 pnpm --filter @yukino.js/yukino happy:fix
  '
```

The frozen lockfile is shared with the workspace. The CLI pipeline runs type checking, formatting, ESLint fixes, the CLI and remote browser builds, and unit tests. Give Docker enough memory for the 4 GiB Node heap and the rest of the build. Formatting and lint fixes write to the container copy. When finished, remove that copy and leave the service available for the next validation.

```bash
docker compose -f "$compose_file" exec -T nix rm -rf -- "$checkout_dir"
```

#### Refresh package hashes

- If a dependency change causes a fixed-output hash mismatch, set `pnpmDeps.hash` in [the package recipe](./nix/package.nix) to `lib.fakeHash` and run `nix build --no-link .`. Replace `lib.fakeHash` with the `got:` hash from the error, then rerun the build and installation checks.
- When bumping pnpm, refresh the platform tarball hashes in [the pnpm recipe](./nix/pnpm.nix) for the three supported systems. Rebuild to check whether the dependency hash also needs updating.
- To see build output when the service has `keep-build-log = false`, run `nix build --no-link --option keep-build-log true -L .`.

## License

[MIT](./LICENSE) © [hangtiancheng](https://github.com/hangtiancheng)
