# Yukino Desktop

Yukino Desktop combines agent sessions, a code editor and a terminal in one Electron workspace. It uses the [Yukino SDK](../yukino/README.md#library-build) and shares the [CLI configuration](../yukino/README.md#configuration).

[Start locally](#run-from-source) · [Project workflow](#working-with-projects) · [Shortcuts](#keyboard-shortcuts) · [Mini monitor](#mini-monitor) · [Packaging](#build-and-package) · [Diagnostics](#diagnostics)

## Run from source

Use the [workspace prerequisites](../../CONTRIBUTING.md#set-up-a-checkout). Run all commands in this guide from the repository root.

```sh
pnpm install --frozen-lockfile
pnpm --filter @yukino.js/app dev
```

The dev script builds the workspace SDK and starts Electron Forge. Vite reloads renderer and preload changes. Forge restarts Electron after main-process changes. Restart the dev script after editing the SDK to pick up a fresh build.

## Working with projects

1. **Open a project.** Select the folder from the header. Open Settings to add a provider on first launch. The app shares `~/.yukino/config.yaml` with the CLI, including settings for MCP, hooks, memory and the sandbox.
2. **Review trust.** Check the path and resource counts in **Agent approval**. Choose **once** for this run, **persistent** until execution declarations change, or **deny** to skip project resources. The decision stays out of chat. Agent questions appear in the conversation. A malformed [project MCP file](../yukino/README.md#project-level-mcp-servers-mcpjson) can leave tools unavailable while the rest of the session works.
3. **Start a session.** Describe the task, attach a file or paste a PNG or JPEG. Remove unwanted thumbnails before sending. If the workspace rejects a send, the text and attachments stay in the draft. While a reply streams, steer the run or queue a follow-up. You can edit queued messages individually.
4. **Review changes.** Open the code workspace for the file tree, Monaco editor and Git changes. Compare against the pre-edit contents or Git HEAD. Use the integrated terminal for checks. In chat, `! git status` includes the command and result in the next model context. `!! git status` keeps both out of model context.
5. **Return to earlier work.** The session sidebar offers cross-project history, tags and archive filters. Use the Agent workbench to inspect branches and restore a checkpoint.

### Agent workbench

| Page or control         | What you can do                                                                                                                                           |
| ----------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Goals, tasks and agents | Follow the active objective, inspect parallel work and stop a worker                                                                                      |
| Workflows               | Run a trusted project workflow, a script path or inline JavaScript. Supply JSON arguments, review logs and results, stop a run or resume an interruption. |
| Session and tools       | Check the latest request's token usage, search tools and inspect skills, MCP, memory and sandbox controls                                                 |

The editor accepts project text files up to **2 MiB**. It rejects binary files and paths outside the project. External changes trigger refresh or conflict detection. Saves are atomic. Closing the editor preserves drafts. Resolve unsaved changes before closing a file, switching projects or quitting.

### Keyboard shortcuts

Use **⌘** on macOS or **Ctrl** on Windows and Linux with the keys below. In the command center, use the arrow keys, Enter and Escape.

| Key | Action                    | Key | Action                     |
| --- | ------------------------- | --- | -------------------------- |
| `K` | Open the command center   | `B` | Toggle the session sidebar |
| `O` | Open a project            | `N` | Start a session            |
| `J` | Toggle the code workspace | `S` | Save the active file       |
| `,` | Open Settings             | `U` | Open the mini monitor      |

Open the Yukino menu in the title bar for **Help → GitHub repository**. The workspace follows Catppuccin Latte and Mocha in light and dark modes. The main process, renderer and mini monitor use the [English catalog](src/shared/locales/en.json). Conversation text retains its original language.

## Mini monitor

Open **View → Mini monitor**, use the picture-in-picture button in the header, or press **⌘ U** on macOS or **Ctrl+U** on Windows and Linux. Minimize the workspace to keep the always-on-top monitor in view. It shows the project name, model, run status and queue count. **Stop** cancels the active run. **Review** returns to the workspace for approvals and questions.

Launching Yukino again restores the same workspace. Closing the monitor leaves the session running. Closing the workspace also closes its monitor after any draft confirmation.

The [window manager](src/main/windows.ts) transfers a fresh pair of message ports after either renderer loads. The [isolated preloads](src/preload/monitor.ts) exchange summaries and stop requests directly. Only the workspace has access to agent events, project files and terminal IPC.

## Integrated terminal

On macOS the terminal uses `expect` and `stty`. On Linux it uses util-linux `script`, `tty`, and `stty`. The app looks for these programs on PATH. When they are unavailable, the shell accepts one command per line. Windows uses this line mode with the system Command Prompt. The shell keeps its working directory between commands. Full-screen programs and interactive key sequences require a pseudo-terminal.

## Build and package

For a standalone build, prepare the SDK first. The app build compiles the main process, preload and renderer into `packages/app/.vite/`.

```sh
pnpm --filter @yukino.js/app build:workspace
pnpm --filter @yukino.js/app build
pnpm --filter @yukino.js/app start
```

| Command from the root                       | Output                                                               |
| ------------------------------------------- | -------------------------------------------------------------------- |
| `pnpm --filter @yukino.js/app build:unpack` | Unpacked application for the current platform in `packages/app/out/` |
| `pnpm --filter @yukino.js/app build:mac`    | macOS ZIP in `packages/app/out/make/`                                |
| `pnpm --filter @yukino.js/app build:win`    | Windows ZIP                                                          |
| `pnpm --filter @yukino.js/app build:linux`  | Linux ZIP and, on Linux with `rpmbuild`, an RPM                      |

`pnpm --filter @yukino.js/app release` without a target packages locally. **Supplying a target publishes to GitHub Releases.** The [release script](scripts/release.ts) accepts `mac`, `win`, `linux` or `all` and requires `GITHUB_TOKEN` or `GH_TOKEN` for publishing.

macOS builds use ad hoc signing for local execution. Developer ID signing and notarization require separate configuration.

### Native image dependencies

Electron creates local previews with `nativeImage`. The SDK processes model attachments with the [Node image worker](../yukino/README.md#images-and-screenshots). A working thumbnail only verifies the preview path.

[Forge](forge.config.ts) keeps the app unpacked. The [production staging hook](scripts/stage-production-dependencies.ts) deploys the SDK and its runtime dependencies for the requested OS and CPU. Keep `sharp`, the matching `@img` binaries and the SDK worker chunks together. On Linux, use a build environment that matches the destination libc.

After packaging, locate `resources/app` under the packaged executable, or `Contents/Resources/app` inside a macOS bundle. Run the [SDK image diagnostic](../yukino/README.md#verify-an-image-installation) in that directory on the target platform. In the app, verify that a large PNG can be attached to a draft and that a rejected send preserves the draft. Use a synthetic image without private content.

## Testing

Build the workspace SDK first, especially after SDK changes. The UI and Electron suites run separately from unit tests.

```sh
pnpm --filter @yukino.js/app build:workspace
pnpm --filter @yukino.js/app check:fix
pnpm --filter @yukino.js/app test:ui
pnpm --filter @yukino.js/app test:electron
```

On headless Linux, the native tests need a window manager for minimize and restore events. With Xvfb and Openbox installed, run `xvfb-run -a sh -c 'openbox & pnpm --filter @yukino.js/app test:electron'`. See the [contribution guide](../../CONTRIBUTING.md) for workspace checks.

UI tests use a mock Agent; Electron tests use temporary projects and an isolated application data directory without sending model requests. macOS uses the locally installed Chrome by default; other platforms can run `pnpm --filter @yukino.js/app exec playwright install chromium` or specify a browser through `CHROME_PATH`.

The optional `pnpm --filter @yukino.js/app test:e2e` screenshot tour sends live requests and can incur charges. It uses the `ds-anthropic` and `ds-openai` providers from `~/.yukino/config.yaml`, a temporary home and project, and one local fixture MCP server. It excludes user hooks, extensions, permission settings and other MCP servers. Some steps allow all tools, including shell commands. Run the tour in an isolated environment with test credentials. Screenshots, diagnostics and the manifest are written to `dist-e2e/`.

## Diagnostics

App diagnostics use Pino. Each launch writes a private JSONL file to `logs/` inside Electron's `userData` directory; **Settings → Open logs** opens this folder. App log files older than 30 days are removed on startup. Development also mirrors logs to stderr.

Logs cover app and window lifecycle, renderer warnings/errors, preload failures, Agent runs, and IPC failures. Set `YUKINO_LOG_LEVEL=debug pnpm --filter @yukino.js/app dev` to include successful IPC requests and their duration. The default level is `info`; standard Pino levels, including `silent`, are supported. Logs omit IPC arguments/results, prompts, file contents, and complete provider settings. Credential fields and common credential patterns in error messages are redacted. Error stacks and cause chains are preserved, and shutdown flushes buffered logs before exiting.
