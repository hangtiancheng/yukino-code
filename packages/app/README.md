# Yukino Desktop

Yukino Desktop combines agent sessions, a code editor and a terminal in one Electron workspace. It uses the [Yukino SDK](../yukino/README.md#library-build) and shares the [CLI configuration](../yukino/README.md#configuration).

## Run from source

Start in the repository root with the [workspace prerequisites](../../README.md#development). Run the remaining commands in this guide from `packages/app`.

```sh
pnpm install --frozen-lockfile
cd packages/app
pnpm dev
```

`pnpm dev` rebuilds the workspace SDK and starts Electron Forge. Vite reloads renderer and preload changes, and Forge restarts Electron after main-process changes.

## Build and package

After `pnpm build:workspace`, run `pnpm build` to compile the main process, preload, and renderer into `.vite/`. Use `pnpm start` to launch that build.

- `pnpm build:unpack` packages an unpacked app for the current platform in `out/`.
- `pnpm build:mac`, `pnpm build:win`, and `pnpm build:linux` create Forge ZIP archives in `out/make/`.
- On a Linux host with `rpmbuild`, `pnpm build:linux` also creates an RPM package.
- `pnpm release` packages locally. Set `GITHUB_TOKEN` or `GH_TOKEN` and pass `mac`, `win`, `linux`, or `all` to publish to GitHub Releases.

macOS builds use ad hoc signing for local execution. Developer ID signing and notarization require separate configuration.

### Native image dependencies

Electron creates local previews with `nativeImage`. The SDK processes model attachments with the [Node image worker](../yukino/README.md#images-and-screenshots). A working thumbnail only verifies the preview path.

[Forge](forge.config.ts) keeps the app unpacked. The [production staging hook](scripts/stage-production-dependencies.ts) deploys the SDK and its runtime dependencies for the requested OS and CPU. Keep `sharp`, the matching `@img` binaries and the SDK worker chunks together. On Linux, use a build environment that matches the destination libc.

After `pnpm build:unpack`, locate `resources/app` under the packaged executable, or `Contents/Resources/app` inside a macOS bundle. Run the [SDK image diagnostic](../yukino/README.md#verify-an-image-installation) in that directory on the target platform. In the app, verify that a large PNG can be attached to a draft and that a rejected send preserves the draft. Use a synthetic image without private content.

## Interface language

The workspace, application menu and mini monitor use English. Conversation content and CLI settings are unchanged.

The main process and renderer share the [English i18next catalog](src/shared/locales/en.json).

## Working with projects

The header provides project selection, the command center, the Agent workbench, settings, and the code workspace. The session sidebar manages sessions only. Add a provider in settings on first launch. `~/.yukino/config.yaml` supports MCP, hooks, memory, and sandbox configuration.

When a project requests trust, review its path and resource counts in the **Agent approval** dialog. Choose **once** for this run, **persistent** until the execution declarations change, or **deny** to skip project resources. The request and answer stay out of chat. Ordinary agent questions remain in the conversation. A malformed [project MCP file](../yukino/README.md#project-level-mcp-servers-mcpjson) does not block a session.

- Sessions support `!` / `!!` shell commands, cross-project history, archive and tag filters, streaming, reasoning traces, permissions, questions, and individually editable steering or follow-up messages.
- The Agent workbench shows active goals, tasks, agents, and workflows. It also exposes branches, token usage for the latest model request, tool search, skills, MCP, memory, sandbox controls, and checkpoint restore.
- Run a trusted project workflow, a script path, or inline JavaScript from Workflows. Pass JSON arguments, inspect results and logs, stop a run or one worker, and resume an interrupted run.
- The command center jumps to specific workbench pages. Attach files from the picker or paste a PNG or JPEG from the clipboard. Review image thumbnails above the draft and use the remove button to discard an attachment. If the workspace rejects a send, the draft keeps its text and attachments. The app follows Catppuccin Latte or Mocha in light and dark modes.
- Editor: Monaco, file tree, Git changes, live refresh, diff comparison, drafts, conflict detection, and atomic saves.
- Open the application menu from the Yukino button in the title bar. **Help → GitHub repository** opens the project on GitHub.
- Use `⌘` on macOS or `Ctrl` on Windows and Linux with `K` for the command center, `B` for the session sidebar, `J` for the editor, `N` for a new session, `O` to open a project, `,` for settings, or `S` to save the active file. The command center supports arrow keys, Enter, and Escape.

Drafts survive editor closure; unsaved content is handled before switching projects, closing files, or quitting. Text files are limited to 2 MB, and binary files or files outside the project are never edited. Change comparisons use the content before the current edit or Git HEAD as the baseline.

## Mini monitor

Open **View → Mini monitor**, use the picture-in-picture button in the header, or press **⌘ U** on macOS or **Ctrl+U** on Windows and Linux. Minimize the workspace to keep the always-on-top monitor in view. It shows the project name, model, run status and queue count. **Stop** cancels the active run. **Review** returns to the workspace for approvals and questions.

Launching Yukino again restores the same workspace. Closing the monitor leaves the session running. Closing the workspace also closes its monitor after any draft confirmation.

The [window manager](src/main/windows.ts) transfers a fresh pair of message ports after either renderer loads. The [isolated preloads](src/preload/monitor.ts) exchange summaries and stop requests directly. Only the workspace has access to agent events, project files and terminal IPC.

## Testing

Build the workspace SDK first, especially after SDK changes. The UI and Electron suites run separately from unit tests.

```sh
pnpm build:workspace
pnpm check:fix
pnpm test:ui
pnpm test:electron
```

On headless Linux, the native tests need a window manager for minimize and restore events. With Xvfb and Openbox installed, run `xvfb-run -a sh -c 'openbox & pnpm test:electron'`. See the [contribution guide](../../CONTRIBUTING.md) for workspace checks.

UI tests use a mock Agent; Electron tests use temporary projects and an isolated application data directory without sending model requests. macOS uses the locally installed Chrome by default; other platforms can run `pnpm exec playwright install chromium` or specify a browser through `CHROME_PATH`.

The optional `pnpm test:e2e` screenshot tour sends live requests and can incur charges. It uses the `ds-anthropic` and `ds-openai` providers from `~/.yukino/config.yaml`, a temporary home and project, and one local fixture MCP server. It excludes user hooks, extensions, permission settings and other MCP servers. Some steps allow all tools, including shell commands. Run the tour in an isolated environment with test credentials. Screenshots, diagnostics and the manifest are written to `dist-e2e/`.

## Diagnostics

App diagnostics use Pino. Each launch writes a private JSONL file to `logs/` inside Electron's `userData` directory; **Settings → Open logs** opens this folder. App log files older than 30 days are removed on startup. Development also mirrors logs to stderr.

Logs cover app and window lifecycle, renderer warnings/errors, preload failures, Agent runs, and IPC failures. Set `YUKINO_LOG_LEVEL=debug pnpm dev` to include successful IPC requests and their duration. The default level is `info`; standard Pino levels, including `silent`, are supported. Logs omit IPC arguments/results, prompts, file contents, and complete provider settings. Credential fields and common credential patterns in error messages are redacted. Error stacks and cause chains are preserved, and shutdown flushes buffered logs before exiting.

## Integrated terminal

On macOS the terminal uses `expect` and `stty`. On Linux it uses util-linux `script`, `tty`, and `stty`. The app looks for these programs on PATH. When they are unavailable, the shell accepts one command per line. Windows uses this line mode with the system Command Prompt. The shell keeps its working directory between commands. Full-screen programs and interactive key sequences require a pseudo-terminal.
