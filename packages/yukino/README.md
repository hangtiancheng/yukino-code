# Yukino CLI and Node SDK

Run a coding session from the terminal, connect an editor or browser, or build an application around the same session API. Yukino supports Anthropic Messages, OpenAI Responses and OpenAI-compatible Chat Completions.

## Overview

[Node installation](#installation) · [Go installation](#install-the-go-cli) · [First session](#first-session) · [CLI options](#command-line-options) · [Commands](#slash-commands) · [Configuration](#configuration) · [Tools](#built-in-tool-reference) · [Node SDK](#library-build) · [Documentation site](https://hangtiancheng.github.io/yukino-code/#reference)

## Installation

Use Node.js 22.19+ on the 22.x line or Node.js 24+. Run the CLI in your project directory and configure a provider with `/login`.

```bash
npm install -g @yukino.js/yukino
yukino --version
yukino
```

Keep optional dependencies enabled for native image processing. If the native `sharp` binding cannot load, the worker automatically uses the included `@img/sharp-wasm32` package. The [image guide](#images-and-screenshots) includes a diagnostic for SDK installations.

Or use the one-line installers ([macOS / Linux](../../install.sh), [Windows](../../install.ps1)):

```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.sh | bash
```

```powershell
# Windows (PowerShell)
& ([scriptblock]::Create((Invoke-RestMethod https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.ps1)))
```

The scripts check Node.js and npm before installation and create the [starter configuration](#configuration) only after npm succeeds. See [installer options](../../README.md#installer-scripts) or run `bash install.sh --help` or `./install.ps1 -Help` from a checkout. Uninstall with `npm uninstall -g @yukino.js/yukino` to keep local data intact.

Update a global npm, yarn, or pnpm installation with:

```bash
yukino update
yukino update --tag=canary
yukino --version
```

The command checks npm's `latest` dist-tag by default. Use `--tag=canary` (or `--tag canary`) to check another dist-tag. If its version is newer according to SemVer, the command installs that exact version using the package manager that provides the current installation. For example, `0.0.10-canary` is newer than `0.0.8-dev`. Equal or older versions are not installed. Both one-line installers use npm, so their installations support `yukino update` too. Source checkouts must be updated from the repository.

The TUI always checks npm's `latest` dist-tag for a newer release asynchronously and shows a `yukino update` hint on entry when one is available. The hint disappears after the first input submission or when a session is resumed; late check results stay hidden during the conversation. Available updates are shown again on the last line of the exit summary. Network errors do not interrupt the UI. Explicit `yukino update` also checks for updates.

After [workspace setup](../../README.md#development), run from the monorepo root.

```bash
pnpm dev
```

### Install the Go CLI

With Go 1.27.3 or newer, run the following command. The [Go guide](../../apps/yukino/README.md#install-the-go-cli) explains `GOBIN` and version selection. Go applications can use the [SDK](../../apps/yukino/README.md#go-sdk) or [import the library packages directly](../../apps/yukino/README.md#go-library).

```sh
go install github.com/hangtiancheng/yukino-code/apps/yukino/cmd/yukino@latest
```

### First session

1. Run `yukino` from the project directory. Review the resources requested by that project. To skip them for this run, start with `yukino --no-project-resources`.
2. Complete the provider form if prompted. Use `/provider` to switch providers and `/settings` to inspect the effective settings and their sources.
3. Enter `/plan Trace how this project loads its configuration and suggest a test for a missing file`. The planning agent returns a proposal. Review it before allowing implementation.
4. Ask for the focused test output and a summary of changed files. Use `/tree` to revisit an earlier conversation branch. Use `/rewind` for a checkpoint and review the separate option to restore tracked files.

To resume, run `yukino --continue` in the same directory. For a one-off review without interactive approvals, [use print mode](#print-mode-non-interactive).

## Command-line options

Use `yukino --help` for the installed binary's option list and `yukino update --help` for the updater. The [CLI parser](./src/cli.ts) defines argument validation and which modes accept each option.

| Options                                                                                       | Behavior                                                                                                                                                     |
| --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `-h`, `--help`, `-v`, `--version`                                                             | Show help or the installed version.                                                                                                                          |
| `-p <prompt>`, `-p -`, `--stdin`, `[prompt...]`                                               | Run a non-interactive prompt. Use `-p -` or `--stdin` to read stdin, and `--` to mark the rest of argv as prompt text.                                       |
| `--output-format text\|stream-json`                                                           | Select plain text or typed JSONL in print mode.                                                                                                              |
| `--rpc`, `--acp`, `--acp-ws [addr]`, `--remote [addr]`, `--a2a [addr]`                        | Start a local RPC, ACP, browser, or Agent2Agent host. Starting without a mode or prompt opens the TUI.                                                       |
| `--cwd <path>`, `--config <path>`                                                             | Select the working directory and user YAML file.                                                                                                             |
| `--provider <name>`, `--model <id>`, `--thinking <level>`                                     | Override model selection for this invocation.                                                                                                                |
| `--resume [id]`, `--session <id>`, `--continue`                                               | Open a saved session, the interactive resume picker (bare `--resume`), or the latest session for the selected directory.                                     |
| `--name <name>`, `--no-persist`                                                               | Name the session or hold the conversation in memory. In-memory runs cannot resume disk sessions.                                                             |
| `--tools <names>`, `--exclude-tools <names>`, `--no-tools`                                    | Set a comma-separated model tool allowlist, exclusions, or disable direct and indirect model tool calls.                                                     |
| `--system-prompt <text>`, `--system-prompt-file <path>`, `--append-system-prompt-file <path>` | Replace the system prompt with text or file contents, or append file contents. A replacement passed as text and one passed as a file are mutually exclusive. |
| `--attachment <path>`                                                                         | Attach a local file to a print-mode prompt. Repeat the flag for several files.                                                                               |
| `--yolo`                                                                                      | Start in YOLO mode (`bypassPermissions`) for this invocation only.                                                                                           |
| `--permission-mode <mode>`, `--trust-project`, `--no-project-resources`                       | Set this run's permission mode, grant one-time project trust, or disable project resource loading.                                                           |
| `update [--tag <tag>]`                                                                        | Update a global install from an npm dist-tag. The default tag is `latest`.                                                                                   |

```bash
yukino -p "Summarize this project" --tools ReadFile,Glob,Grep
yukino -p "Describe this diagram" --attachment ./diagram.png --no-persist
yukino --rpc --cwd ./project
```

### Agent Client Protocol

For an ACP v1 editor such as Zed, configure the agent command as `yukino` with arguments `["--acp"]`. Yukino uses its regular provider configuration. The editor supplies each session's working directory, receives updates for responses, tool calls, and context-window usage, and presents permission requests. It can list and reopen saved Yukino sessions and pass MCP servers over stdio or Streamable HTTP. `--trust-project` applies to the launch directory, or the directory explicitly named by `--cwd`. [ACP v1 overview](https://agentclientprotocol.com/protocol/v1/overview)

Clients with WebSocket transport support can connect to the token-bearing `ws://` URL printed to stderr by `yukino --acp-ws`. The default listener is `127.0.0.1:18889` and only accepts loopback bindings. Pass a port or `host:port` to choose the address, or use `yukino --acp-ws 0` to let the OS assign a port. After reconnecting, a client can load a saved session by its ID.

Use the full URL including the token and keep it private. Let the client manage sessions. ACP cannot be combined with `--resume`, `--session` or `--continue`.

### Composer and editor integration

In the terminal or Remote UI, type `@` for file completion. References can include line ranges and expand when the prompt is submitted. Supported images become image content blocks. Other files are read as text subject to size limits. The composer keeps a persistent prompt history and a separate queue for steering and follow-ups. Steering reaches the agent after the current tool batch. Follow-ups are delivered after the current run. Each queue can deliver all entries or one at a time. Interrupting a run and clearing queued input are separate actions.

In VS Code, Yukino can connect to the Claude Code extension's local MCP WebSocket endpoint. It uses the extension's advertised port (`CLAUDE_CODE_SSE_PORT`) or an unambiguous workspace lockfile and reads lockfiles from `$CLAUDE_CONFIG_DIR/ide` (default `~/.claude/ide`). An IDE file reference inserts the path and optional line range into the terminal input. The TUI continues to accept ordinary references without an IDE connection.

## Usage

| Choose                                    | When you need                                                    |
| ----------------------------------------- | ---------------------------------------------------------------- |
| [Terminal](#interactive-ui-mode)          | Interactive planning, edits and approvals                        |
| [Print](#print-mode-non-interactive)      | A single prompt with text or JSONL output                        |
| [Remote](#remote-mode-browser-and-mobile) | A browser or phone connected to the host workspace               |
| [RPC](#stdio-rpc)                         | A long-lived child process with events and interaction responses |
| [A2A](#a2a-mode-agent2agent-server)       | A loopback Agent2Agent server                                    |
| [ACP](#agent-client-protocol)             | An editor using stdio or WebSocket                               |

Run `yukino --help` (or `-h`) for a summary of all command-line options; type `/help` inside a session for the list of slash commands.

### Interactive UI Mode

```bash
yukino
yukino --resume              # open the session picker at startup
yukino --resume SESSION_ID   # replace SESSION_ID with a saved ID
yukino --continue            # latest session in this directory
```

The terminal starts with the provider recorded as `default_provider` in `~/.yukino/config.yaml` (the one last selected via `/provider` or `/login`; the first provider by default). Use `/provider` to switch providers at runtime. When no provider is configured, the login form opens automatically.

Use `/login` to configure and activate a provider from the UI. Name, protocol, base URL, API key, and model are required in the form. Use ↑↓ or Tab to move between fields, ←→ to select protocol or cycle the thinking level, Enter to save, and Esc to cancel. Changing the protocol keeps the thinking level; levels the new protocol cannot support display clamped to the nearest available level.

The form saves to `~/.yukino/config.yaml`, retaining existing providers and other settings. `--config` selects the file used for initial loading, reload, and preference persistence through `/settings`. `base_url` is the provider identity: saving a provider whose `base_url` already exists replaces that entry in place instead of adding another one, and names may repeat freely. Context window accepts integers from 1000 to 10000000; max output accepts integers from 1 to 1000000 and must not exceed the context window. Leave optional fields empty to use the provider defaults.

### Planning and approval

Use `/plan` for the current task or `/plan <task>` for a specific request. In the terminal or browser, this command and the main agent's `EnterPlanMode` tool start a read-only planning agent with a copy of the conversation. The host saves the proposal and asks for a decision. Failed or cancelled planning skips the approval dialog.

- **Keep planning** or Esc dismisses the dialog without starting implementation.
- **Request changes** sends feedback for another pass.
- The first approval option keeps edit confirmations enabled. Review any option that skips future confirmations before selecting it.

`Shift+Tab` and the browser permission badge cycle through execution modes. From plan mode they return to `default`.

### Continue a saved conversation

`--continue` selects the latest readable, nonempty, unarchived session in the selected project directory. `--cwd` applies to one invocation. If your shell is already in that project, `yukino --continue` is sufficient. From another directory, select the project again. Use `--resume` to choose a specific saved session.

```sh
yukino --cwd /absolute/path/to/project --continue
```

Use `yukino --continue --provider NAME` or `yukino --session SESSION_ID --model MODEL` to override the saved provider selection on startup. Without a provider, model or thinking override, Yukino restores the saved settings when the endpoint still matches.

An in-memory review leaves the latest saved session unchanged. To keep a review for follow-up, run both commands from the project directory.

```sh
git diff --cached | yukino -p "Review the staged changes" --stdin --no-tools --no-project-resources
yukino --continue --no-tools --no-project-resources
```

### Print Mode (Non-Interactive)

Review piped input before sending it to your configured model. Use a tool allowlist when the task needs local files. The staged diff example below uses `--no-persist`. It cannot be resumed. For a follow-up, [save the review](#continue-a-saved-conversation).

```bash
yukino -p "explain this codebase"
yukino -p "Find tests for the config loader" --tools ReadFile,Glob,Grep --output-format stream-json
git diff --cached | yukino -p "Review the staged changes" --stdin --no-tools --no-project-resources --no-persist
yukino -- "--flag-like prompt text"
```

The `-p` flag uses the session SDK and prints text or typed session events with a final `result` (`--output-format stream-json`). It supports `--session`/`--resume <id>`, `--continue`, invocation model/tool/system-prompt controls, stdin (`-p -`) and `--no-persist`. Print has no implicit permission bypass: requests needing permission, questions or plan approval fail without preauthorization. Use trusted user policy or an explicit `--permission-mode` rather than putting API keys in argv.

JSONL output includes incremental `stream_text` and `thinking_text`, tool lifecycle events paired by `tool_id`, cache usage, retry/compaction events, completion events, and a final `result`. SIGINT and SIGTERM cancel owned background tasks and retain exit codes 130 and 143. Put options before `--`; tokens after it are prompt data. CLI options and help are defined with [Commander](https://github.com/tj/commander.js). Repeated scalar options use the last value; `--attachment` accumulates files. A single dash-prefixed prompt can also be supplied as the required value of `-p`.

### Remote Mode (Browser and Mobile)

```sh
yukino --remote                  # 127.0.0.1:18888
yukino --remote 9000             # custom loopback port, also accepts :9000
yukino --remote 0                # let the OS select an available port
```

Open the entire printed invitation, including `#token=…`. The browser moves the token into session storage and removes it from the address bar. The host checks the token and browser origin. Each server restart requires a new invitation.

**Keep the link private.** A connected client can read and edit workspace files independently of agent tool permissions. On a trusted LAN, replace the example IP in `yukino --remote 192.168.1.8:18888` with the computer's address. For public access, use an HTTPS proxy with WebSocket support.

[Yukino Mobile](../../packages/mobile/README.md#connect-to-a-computer) connects to either host. Tap the folder to preview files, edit UTF-8 text up to 512 KiB or mention a file in chat. Reload a conflicting file or save a copy. Tap **Open app** on a compatible MCP result. Android ARM64 builds can also run the Go agent on the device.

Review project trust in a separate dialog. Your choice stays out of the conversation. In the browser, choose, paste or drop images into the composer. Select a thumbnail to preview it or remove it before sending. Images upload to the Remote host when attached. Browser and mobile drafts resume pending uploads after a reconnect. If a reply is lost, resending the same upload reuses its saved file in that session. Retry a failed image or remove its thumbnail to exclude it from the message.

In a supported browser, open Remote over HTTPS or on loopback and choose **Install** or **Add to Home Screen**. If Yukino Remote asks for an invitation, paste the full URL for the same origin and select **Connect**. The token stays in session storage. The app can reopen offline after the first visit, but chatting and reviewing tool requests require a live connection.

The Node host serves the bundled React client over Express and streams events over WebSocket.

| In the browser        | Controls                                                                                                                                     |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| Follow a run          | Inspect streamed text, reasoning, live tool output, TODO progress and context usage. Review questions, permissions and plans as they arrive. |
| Change direction      | Send steering input or queue a follow-up. Esc cancels a turn. Ctrl+B moves a foreground shell to the background.                             |
| Inspect parallel work | Open the Agents panel for subagents, tasks and teammates. Completions and notifications can wake an idle server.                             |
| Compose a request     | Use ↑ and ↓ for history, `@file` for completion, `!` or `!!` for commands, and `/review` or a forked skill for focused work.                 |
| Manage the session    | Use `/resume`, `/rewind`, `/worktree`, `/sandbox` or `/mcp reload`. **`/quit` shuts down the server.**                                       |
| Adjust preferences    | Switch themes or use `/login`, `/provider`, `/model` and `/thinking`.                                                                        |

Remote mode also hosts [MCP Apps](https://modelcontextprotocol.io/extensions/apps/build). Tools that declare `_meta.ui.resourceUri`, including yukino-mcp's `create_app`, display their UI below the tool card in a sandboxed iframe. The host forwards the tool input and full result (including `structuredContent` and UI-only `_meta`), applies the resource's CSP domains, and synchronizes theme and content height. Apps can load their declared `ui://` view and read ordinary resources on their originating MCP server through `McpReadResource`. A model-only tool can open a view without letting the App invoke that tool. Resource reads and app-visible tool calls use Yukino's permissions and pre-tool hooks. Open links and text messages back to the agent are supported. Apps are restored after browser refresh while the remote session remains active; clearing the transcript removes them. Saved-session resume does not restore App views.

### A2A Mode (Agent2Agent Server)

```bash
yukino --a2a                 # A2A server, listens on 127.0.0.1:18890
yukino --a2a 9000            # custom loopback port (host:port also works)
```

Serves Yukino as an Agent2Agent (`@a2a-js/sdk`) agent so other agents and orchestrators can call it. The agent card is at `/.well-known/agent-card.json`; JSON-RPC is served at `POST /` and HTTP+JSON/REST under `/v1/...`. Only A2A 1.0 is supported. Send `A2A-Version: 1.0` on every protocol request. JSON-RPC uses names such as `SendMessage`, `SendStreamingMessage`, `GetTask`, and `ListTasks`. The server only binds loopback addresses.

Each context maps to one Yukino session. Assistant text streams as artifact updates with one stable artifact ID per assistant turn; the final update replaces its deltas with the complete text. Completed tasks expose the full final reply in `status.message` and in the corresponding artifact. History contains complete assistant messages, rather than individual tokens. Thinking and tool events appear only in streaming status-update `metadata.yukino`, using the `yukino` discriminator (`thinking`, `tool-call`, `tool-result`).

`SendMessage.configuration.historyLength`, `GetTask.historyLength`, and `ListTasks.historyLength` default to 10 recent messages. REST uses the same field on send and the `historyLength` query parameter on task queries. Set it to 0 to omit history; `status.message` and artifacts still carry the answer. Request a larger value to retrieve more history. The JSON request-body limit is 100 KiB; oversized requests return a structured HTTP 413 error.

#### Yukino A2A permissions v1

The agent card declares the permission handshake as an extension, including the supported decisions. The server applies its local `permission_mode` configuration and project permission rules. Client metadata cannot elevate that policy. `default` asks before edits and commands; `acceptEdits` permits edits while commands remain subject to approval; `bypassPermissions` permits operations subject to explicit rules.

Tool permission requests surface as `TASK_STATE_INPUT_REQUIRED` status updates. `status.message.parts` contains data parts with `{ yukino: "permission-request", permissionId, toolCallId, toolName, reason, args, source? }`. `source`, when present, contains `agentName` and `cwd`; `reason` contains only the approval reason. Send a data part `{ yukino: "permission-response", permissionId, decision: "allow" | "deny" | "allowAlways" }` on the same task and context. `allowAlways` persists matching project rules for future calls, while explicit denials still apply. Answer one pending permission per message; when several tools await approval, the server re-emits the remaining requests after each decision.

### Slash Commands

Use `/help` to list commands in your active session. Trusted resources can add more commands.

| Command                              | Description                                                                                                                                                                                         |
| ------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `/login`                             | Configure, save, and activate an LLM provider                                                                                                                                                       |
| `/provider`                          | Switch the active provider                                                                                                                                                                          |
| `/model [model]`                     | Switch the model of the current provider; without an argument, open the model picker                                                                                                                |
| `/help [command]`                    | Show available commands, or details for a single command                                                                                                                                            |
| `/status`                            | Show current session status (mode, model, provider, tokens, tools, sandbox, memories, skills, MCP, session, directory)                                                                              |
| `/session`                           | Confirm the session is active; use /resume to list past sessions                                                                                                                                    |
| `/memory`                            | List stored memories                                                                                                                                                                                |
| `/memory clear`                      | Clear all memories                                                                                                                                                                                  |
| `/skills`                            | List available skills                                                                                                                                                                               |
| `/reload`                            | Reload configuration preferences, hooks, prompt templates, skills, workflows, project extensions/dependencies, MCP and instruction resources; preserve the current conversation and permission mode |
| `/settings`                          | Search and change runtime/display preferences; ←/→ or Enter changes a value, Ctrl+S toggles saving to the selected user configuration, Esc closes                                                   |
| `/retry [status / on / off / abort]` | Query/toggle automatic retry or cancel only the current retry wait                                                                                                                                  |
| `/skills reload`                     | Hot-reload skills from disk                                                                                                                                                                         |
| `/skill <name> [args]`               | Run a skill by name (shorthand for `/<name> [args]`; `/skill reload` routes to `/skills reload`)                                                                                                    |
| `/plan [task]`                       | Run the built-in read-only plan agent synchronously with the main conversation context                                                                                                              |
| `/goal [args]`                       | Set or view a persistent goal; pause, resume, replace, complete, clear, or continue after the turn limit                                                                                            |
| `/compact`                           | Force conversation compaction                                                                                                                                                                       |
| `/clear`                             | Reset the session and clear the terminal                                                                                                                                                            |
| `/resume [id]`                       | List or restore a previous session                                                                                                                                                                  |
| `/rewind`                            | Open checkpoint rewind dialog                                                                                                                                                                       |
| `/sandbox [mode]`                    | Configure sandbox (auto=on+auto, manual=on+manual, off)                                                                                                                                             |
| `/ultra-code <task>`                 | Ask the main agent to create and execute a multi-agent workflow for the task                                                                                                                        |
| `/workflows`                         | Open the terminal workflow monitor; in other hosts, list workflow runs                                                                                                                              |
| `/workflows list`                    | List workflow run IDs, names, statuses, agent counts, and task IDs                                                                                                                                  |
| `/workflows <run_id>`                | Show a workflow run's status, result, or error                                                                                                                                                      |
| `/workflows stop <run_id>`           | Stop a running workflow and cancel its agents                                                                                                                                                       |
| `/workflows resume <run_id>`         | Resume a saved workflow using its script, JSON arguments, and journal                                                                                                                               |
| `/worktree`                          | List git worktrees                                                                                                                                                                                  |
| `/mcp`                               | Show MCP server status                                                                                                                                                                              |
| `/mcp reload`                        | Re-read MCP config; disconnect every server and reconnect the freshly read list                                                                                                                     |
| `/thinking [level]`                  | Without an argument, open a picker of the supported thinking levels; with one, set the level (off, minimal, low, medium, high, xhigh, max). The setting persists to `~/.yukino/config.yaml`         |
| `/review [PR or URL]`                | Review a pull request in a foreground subagent; without arguments, list open PRs                                                                                                                    |
| `/quit`                              | Exit the application                                                                                                                                                                                |

`/ultra-code` gives the main agent workflow orchestration instructions. The agent scopes the task, writes a JavaScript workflow, and invokes the `Workflow` tool. Agents run in the background with a default concurrency of 3; their final result returns through a task notification.

```text
/ultra-code Review the current changes for correctness, security, and test coverage; verify the findings and summarize.
/workflows
/workflows list
/workflows <run_id>
/workflows stop <run_id>
/workflows resume <run_id>
```

Replace `<run_id>` with the `run_id` returned by `Workflow` or listed by `/workflows list`. These commands use workflow run IDs; `TaskOutput` and `TaskStop` use the separate `task_id`. Resuming replays matching recorded outcomes without repeating effects. Started calls without a durable outcome are uncertain and block automatic retry; source changes invalidate only a verified divergent suffix. Completed replays do not create duplicate tasks, notifications or fees.

In the terminal monitor, Tab/Shift+Tab switches runs, ↑/↓ selects agents, x stops the selected agent, K stops the whole workflow, r resumes a finished run, and Esc/q closes the monitor. Stopping work requires confirmation in the monitor. See [Workflows](#workflows) for script primitives, named workflows, and persistence details.

### User Bash Commands

Start the main terminal input with `!` or `!!` to execute Bash directly, without calling the model. `! git status` includes the command and result in the next model context; `!! pnpm test` excludes both from model context. Commands are literal shell input: `@` references, slash commands, and skills are not expanded. Plan feedback and other dialogs do not interpret these prefixes.

The command runs in the current workspace with Yukino's Bash timeout and output limits. Output appears while it runs, and Ctrl+O expands the tool card. Results retain at most the last 2,000 lines / 50 KiB; larger output is saved to a file whose path appears in the result. Prompt history supports recalling commands. Both modes persist their cards for `/resume` and checkpoint rewind, while `!!` results remain excluded when rebuilding model context. Agent permission modes (including Plan) do not restrict commands explicitly entered by the user; an enabled OS sandbox still applies and fails closed if unavailable.

Commands can run while the model is streaming, with at most one user command at a time. Completed results wait until the current model turn or compaction finishes before entering session history and model context, preserving tool-call/result ordering. Esc or Ctrl+C cancels the user command first without stopping the model or background agents. New idle chat turns and slash commands wait for it to finish. User commands cannot be moved to the background with Ctrl+B and never produce model-facing task notifications.

### Keyboard Shortcuts

| Key       | Action                                                                              |
| --------- | ----------------------------------------------------------------------------------- |
| Ctrl+C    | Clear input or interrupt streaming (first press), exit app (second press within 2s) |
| Ctrl+O    | Toggle full vs. truncated tool output                                               |
| ↓         | On the last input line, view all teammates and background subagents                 |
| Ctrl+B    | Move running foreground Bash/PowerShell tasks to the background                     |
| Ctrl+V    | Paste a clipboard image (Alt+V on Windows)                                          |
| Shift+Tab | Cycle default → acceptEdits → bypassPermissions → default                           |

Press ↓ on the last visual row of the input to view all teammates and background subagents, including while the foreground agent is streaming. Completion menus and prompt-history navigation take precedence. Enter opens an agent's details, Escape returns or closes the list, and the unsent draft and cursor are preserved. Teammate spawn cards scroll with the transcript like background subagent cards; current progress is available in the Agents list.

Terminal and browser UI share Catppuccin Mocha (dark) and Latte (light) palettes. Named foundation colors feed shared semantic tokens for both interfaces. Mauve identifies focus and progress, blue and mauve separate user and system messages, and tool cards use blue while running, green on success, and red on failure. Stopped terminal tool cards use yellow. Tinted surfaces and readable foreground shades are derived from the same palette. Automatic terminal appearance uses the reported background and foreground first, then a light/dark report, then `COLORFGBG`, and defaults to dark. Supporting terminals notify Yukino when their appearance changes; history, live output, and dialogs update together. Explicit light or dark settings remain fixed. Messages, tool cards, Markdown, and dialogs retain generous spacing, with layouts adapting to smaller terminals and screens.

The terminal uses native scrollback. Scroll with the mouse wheel or trackpad, drag to select, and use the terminal's copy/paste shortcuts. The input and footer scroll out of view while reading history; new-output following and scrollback retention depend on the terminal. Up/Down navigates completion menus, visual input rows, and prompt history. Home/End and Ctrl+A/E move within the input line; PageUp/PageDown use the terminal's bindings.

Completed messages stay in scrollback when the terminal resizes; live text, tools, input, and status use the current dimensions. Markdown tables wrap cells and fall back to raw Markdown when a grid cannot fit. Ctrl+O rebuilds the transcript with expanded or collapsed details; clear, resume, and rewind also rebuild it, clearing the prior screen and scrollback.

Pastes longer than 10 lines or 1,000 characters collapse to `[paste #1 +124 lines]` or `[paste #1 1234 chars]`. Clipboard images appear as `[Image #1]`. Arrow keys move across each placeholder as a unit, and Backspace/Delete remove it as a unit. Placeholders survive dialog switches; submitting restores the full text and image attachments.

Pasting an image saves it as a PNG under `~/.yukino/sessions/artifacts/<session-id>/file-history/`. Its placeholder expands to a cwd-relative `@` reference on submit and loads as an inline image block. Linux requires `wl-clipboard` (Wayland) or `xclip` (X11).

## Features

| Task                              | Start here                                                                                                                                                               |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Investigate an unfamiliar project | [Plan a change](#first-session), search approved files and review tool calls                                                                                             |
| Work across sessions              | [Navigate branches](#project-trust-and-session-trees), restore checkpoints or [export a session](#session-organization-and-maintenance)                                  |
| Coordinate a longer task          | [Goals](#persistent-goals), [teams](#worker-lifecycle), [Git worktrees](#git-worktrees) and [workflows](#workflows)                                                      |
| Customize your environment        | [Project resources](#project-resources-and-extensions), [hooks](#hooks) and [MCP servers](#mcp-commands-and-resources)                                                   |
| Integrate another client          | [Print](#print-mode-non-interactive), [Remote](#remote-mode-browser-and-mobile), [RPC](#stdio-rpc), [ACP](#agent-client-protocol) or [A2A](#a2a-mode-agent2agent-server) |

### Core Capabilities

The terminal streams replies, reasoning indicators and tool results. Calls can finish out of order while the saved transcript preserves the original call order. [Yukino Desktop](../app/README.md#mini-monitor) adds a local editor, terminal and mini monitor. The [Go CLI](../../apps/yukino/README.md#differences-from-the-node-harness) shares the Remote browser and implements its own file search and image processing.

- The [tool registry](#built-in-tool-reference) covers files, shells, desktop actions, web content and external MCP services. [Project trust](#project-trust-and-session-trees), permission rules and the optional [Bash sandbox](#path-and-shell-restrictions) govern different parts of execution.
- File tools can read concurrently. Batched edits check overlapping changes and preserve line endings. File tools, search and permission checks expand `~` and `~/...` consistently.

- Grep loads [bundled ripgrep](https://github.com/microsoft/vscode-ripgrep) on demand. If unavailable, it tries a system `rg` on an absolute PATH outside the working directory, then the pure JavaScript `rg` from [just-bash](https://github.com/vercel-labs/just-bash) in an isolated worker. All backends receive only approved files. The JavaScript engine supports common Unicode patterns, but advanced character classes and word boundaries can differ. Invalid patterns, timeouts and cancellation stop the search. The Linux Bash sandbox still requires system ripgrep.
- Grep and Glob bound their result bodies to 50 KiB and honor cancellation; Grep shortens long matching lines at UTF-8 boundaries and explains how to read the full text
- Image reads detect the actual format, including files without an image extension
- Transient provider failures use bounded, interruptible retries before visible output; incomplete responses cannot execute pending tools

`EditFile` accepts `file_path` and a non-empty `edits` array. Each entry contains `old_string`, `new_string`, and optional `replace_all`. All entries match the original file, and validation completes before the file is written once. Use one call for disjoint changes in the same file:

```json
{
  "file_path": "src/example.ts",
  "edits": [
    { "old_string": "const first = 1;", "new_string": "const first = 2;" },
    { "old_string": "const second = 3;", "new_string": "const second = 4;" }
  ]
}
```

### Conversation and Memory

- Session persistence with SQLite storage for cross-session resume and JSONL import/export
- Session-local persistent goals with automatic continuation, explicit pause/resume, token budgets, and completion/blocker audits
- Automatic context compaction when conversations approach the model's context window
- Long-term memory extraction and recall across sessions (disable with `enable_memory: false` in `~/.yukino/config.yaml`)
- [Instruction files](#live-resources-settings-and-shell-preferences) load from the user directory and from the Git root down to the working directory

### Skills and Commands

- Skill catalog loading from `~/.agents/skills/`, `~/.yukino/skills/`, and project `.agents/skills/`, in increasing priority
- Hot-reload support for skills edited on disk
- Recursive discovery of grouped skills, with cycle protection and discovery stopping at each declared skill root
- Inline and fork execution modes for skills
- Slash command system with built-in commands and prompt templates from `~/.yukino/prompts/` and trusted project resources
- Skill installation from a local path or a raw SKILL.md URL

Command templates support quoted positional arguments (`$1`, `$2`, ...), `$@`, defaults such as `${1:-main}`, and slices such as `${@:2:3}`. `$ARGUMENTS` and `$@` join parsed arguments with spaces, as in `/check "two words" src` → `two words src`. Substitution runs once, so placeholder text inside an argument stays literal. A template without a placeholder appends the original arguments.

### Agent Orchestration

Choose the smallest unit that fits the work.

| Mechanism    | Example                                                                                                                               | Where to check progress                                       |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------- |
| Subagent     | Ask `explore` to trace callers, `plan` to design a change, `review` to inspect a pull request or `general-purpose` to implement a fix | [Worker lifecycle](#worker-lifecycle)                         |
| Team         | Share tasks and messages. Optional coordinator mode limits the leader to delegation while a team exists.                              | [Tasks and background work](#tasks-todos-and-background-work) |
| Git worktree | Give concurrent edits separate working directories                                                                                    | `/worktree`                                                   |
| Workflow     | Run the same review over a list of files and collect the results                                                                      | `/workflows list` and [replay rules](#workflows)              |
| Goal         | Keep working toward a verifiable outcome across turns                                                                                 | `/goal status` and [budget rules](#persistent-goals)          |

### Hooks

Hooks can run shell commands, make HTTP requests or inject prompts. Review executable hooks before enabling them. Configuration rejects `agent` actions.

- Session events include `session_start`, `session_end` and `shutdown`.
- Turn and provider events include `turn_start`, `turn_end`, `pre_send` and `post_receive`.
- Use `pre_tool_use` to check a call before execution and `post_tool_use` to act on its result. A rejecting hook must run synchronously. `async` and `reject` are mutually exclusive.
- Use a condition to narrow the event, `once` for a single execution and `on_error` to select `ignore`, `fail` or `reject`.

### Remote Mode

Run `yukino --remote` to serve the browser on loopback. The agent and its credentials stay on the host. **Anyone with the invitation can access workspace files directly.** See [Remote setup](#remote-mode-browser-and-mobile) for authentication, reconnects and mobile access.

## Images and screenshots

Use `@path/to/file` for an image in the workspace, paste from the clipboard, or choose a file in Remote. The host reads the file and prepares the model input. Check that your selected provider and model accept image content before sending it.

### Formats and limits

| Path                 | Behavior                                                                                                                                                                                     |
| -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| File attachments     | Up to 50 MiB per file on disk. Yukino checks the file signature for PNG, JPEG, GIF or WebP, even when the extension disagrees.                                                               |
| Clipboard and Remote | Clipboard PNG storage accepts up to 32 MiB. The browser checks the upload size and allows up to 10 images per message.                                                                       |
| Small attachments    | Up to and including 3,932,160 bytes (3.75 MiB) pass through unchanged. The base64 payload fits within 5 MiB.                                                                                 |
| Image decoding       | The worker limits an input to 100 million pixels and checks the GIF canvas as well as the decoded frame. Empty input fails.                                                                  |
| Large attachments    | The longest edge fits within 2,000 pixels. The other edge scales proportionally and stays at least one pixel wide.                                                                           |
| ComputerUse          | A full screenshot fits the requested display bounds. A zoom request crops the original pixels using the displayed coordinates. The result retains the logical screen size for later actions. |

The worker tries native sharp first. If the binding is missing or fails to load, for example on Linux with an incompatible libc, sharp loads WebAssembly locally. No additional installation or configuration is needed. WebAssembly can be slower. Both backends use the same pixel and byte limits, cropping rules and 120-second deadline. A decoding error or timeout does not trigger a second attempt with another backend.

Small attachments skip decoding. Their original metadata and animation may reach the provider. Remove private metadata before attaching a file. The byte threshold alone says nothing about the validity of the image or its pixel dimensions.

For larger inputs, the worker uses the first frame and produces a still image. An animated WebP frame keeps its position on the full canvas, including transparent margins. PNG and GIF inputs get a lossless PNG attempt first. JPEG and WebP go directly to JPEG. If necessary, the worker tries JPEG qualities 80, 60, 40 and 20, then halves both dimensions and retries, for up to three sizes. JPEG flattens transparency against black. Screenshots get a PNG attempt at the requested crop or display size before the usual compression limits apply.

The worker returns the actual MIME type, byte count and base64 payload. A failed conversion never sends oversized bytes. An MCP tool response retains the surrounding text and includes a note for a dropped image. To retry, export a smaller still PNG or JPEG and attach that file.

### Verify an image installation

Run the following from an application with `@yukino.js/yukino` installed, or from the repository root after building the CLI. This exercises the installed SDK worker, the selected decoder and the PNG encoder without contacting a provider.

```sh
node --input-type=module <<'JS'
import { processImage } from "@yukino.js/yukino/images"
const bytes = Buffer.from("R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==", "base64")
const { mediaType, width, height } = await processImage({ bytes })
console.log(mediaType, width, height) // image/png 1 1
JS
```

If neither binding loads, verify that the deployed package includes matching versions of `sharp` and `@img/sharp-wasm32`, including the latter’s `.wasm` file. Check the runtime with `node -p "process.platform + '-' + process.arch"`. On Linux, check the target's libc as well. Reinstall on the target with optional dependencies enabled. For a global npm installation, run `npm install -g --include=optional @yukino.js/yukino`. For a workspace checkout, run `pnpm install --frozen-lockfile` and rebuild the package. See the [sharp installation guide](https://sharp.pixelplumbing.com/install/) for supported binaries, cross-platform installs and source builds.

## Configuration

User configuration defaults to `~/.yukino/config.yaml`. Use `--config <path>` for a different user file. Trusted projects can also contribute settings from `.yukino/config.yaml`.

Use snake_case keys in YAML. Unknown top-level keys and sandbox options are rejected. Set `shell_path` to choose the Bash executable and `shell_command_prefix` to run initialization commands in the same shell before each command. Changing either setting in a project requires a new trust decision. Set `sandbox.enable_network` to `false` to disable networking while the sandbox is active.

### Installer defaults

Both installer scripts write this starter only if `~/.yukino/config.yaml` is missing. They preserve existing files and credentials. The starter uses `permission_mode: default`, has no providers, MCP servers or hooks, and explicitly disables automatic memory, coordinator mode and CodeMode. It does not start external MCP processes, connect to MCP endpoints or run command hooks.

```yaml
permission_mode: default
providers: []
default_provider: 0
enable_memory: false
enable_coordinator_mode: false
code_mode:
  mode: off
  inline_budget: 12000
mcp_servers: []
hooks: []
sandbox:
  enabled: false
  auto_allow: false
  enable_network: true
```

With no provider, the TUI opens the login form. Remote mode also supports provider setup from the browser. Configure a provider before running prompts through print, RPC, ACP or A2A. Unless overridden, Yukino selects `default_provider` and falls back to the first entry if the index is out of range. Print has no implicit permission bypass: non-interactive operations requiring approval fail without explicit preauthorization. The disabled OS sandbox is not isolation; `enable_network: true` does not itself initiate network access.

### Annotated configuration

Use this example to select individual settings. The installer creates only the shorter file above. Configure a provider with `/login` or fill in the empty `api_key` privately. **Omit the field entirely** to use the matching host environment variable. An explicit empty string overrides that fallback. Keep credentials out of source control.

```yaml
# Initial permission mode. Enum: default | acceptEdits | plan | bypassPermissions.
# default asks for writes/commands unless policy preauthorizes them; acceptEdits allows
# edits; plan is read-only; bypassPermissions still honors explicit restrictions.
# Invalid values fail validation. Shift+Tab cycles default, acceptEdits, bypassPermissions.
permission_mode: default

# Explicit provider examples. The starter has providers: []; configure a provider before headless use.
providers:
  - name: ds-anthropic # Display name
    # Wire protocol. Enum: anthropic | openai | openai-compat. Also selects the API key
    # environment fallback: anthropic → ANTHROPIC_API_KEY, openai / openai-compat → OPENAI_API_KEY.
    protocol: anthropic
    # API endpoint. The provider identity — duplicate base_url across providers is rejected.
    base_url: https://api.deepseek.com/anthropic
    model: deepseek-flash # Model identifier
    api_key: "" # Set privately to your own API key; empty does not use environment fallback
    # Thinking level. Enum: off | minimal | low | medium | high | xhigh | max. Default: high.
    thinking: high
    context_window: 1000000 # Context window in tokens. Default: 1000000
    # Output token ceiling. Default: 128000; clamped to context_window; the thinking
    # budget shares this ceiling instead of raising it.
    max_output_tokens: 128000
  # Second provider, same fields as above, demonstrating the openai-compat protocol.
  - name: ds-openai
    protocol: openai-compat
    base_url: https://api.deepseek.com
    model: deepseek-flash
    api_key: "" # Set privately to your own API key, or omit for environment fallback
    thinking: high
    context_window: 1000000
    max_output_tokens: 128000

# 0-based index of the provider selected at startup. Default: 0.
default_provider: 0

# Automatic memory master switch. The starter explicitly sets false; when omitted, true.
# false turns off index injection, recall, background extraction and consolidation.
enable_memory: false

# Coordinator mode defaults to false. When enabled, creating or restoring a team
# limits the leader to orchestration. Deleting the last team restores direct tools
# subject to the session's existing permissions.
# Only trusted projects restore teams automatically. Reloading the setting
# updates the leader's tools and leaves pending plan reviews in place.
enable_coordinator_mode: false

# Tool presentation: off (direct), on (direct + CodeMode), only (script first).
# Script-excluded control tools remain direct in only mode. Authorization is unchanged.
code_mode:
  mode: off
  inline_budget: 12000 # characters of inline tool declarations; 0 uses discovery only

# Live runtime and terminal preferences; also available in /settings.
auto_compaction: true
auto_retry: true
steering_mode: all # all | one-at-a-time
follow_up_mode: one-at-a-time # all | one-at-a-time
display:
  show_thinking: true
  expanded_tools: false
  editor_padding: 1 # 0..3 columns on each side
  output_padding: 1 # 0..3 columns on each side
  autocomplete_max_visible: 8 # 3..20 rows, bounded by terminal height

# Shared by the model Bash tool and user !/!! commands. Use a Bash-compatible shell.
# shell_path: /opt/custom/bash # executable path (spaces supported), or a command on PATH
# shell_command_prefix: |
#   source ~/.bash_aliases

# Set MCP visibility with per-server exposure and ordered tool_exposure rules.
# Provider wire adaptation does not change the selected exposure policy.

# Terminal theme: auto | dark | light. Default: auto, detected from terminal colors,
# then terminal appearance reports, then COLORFGBG. Auto follows live terminal updates.
# Falls back to dark when detection is unavailable.
theme: auto

# Environment variable defaults. Supported configuration is limited to Yukino-specific
# YUKINO_* test/integration inputs and OTEL_*, LANGFUSE_*, SENTRY_* telemetry settings.
# Product settings use the typed YAML fields above. Other environment
# variables are read-only inputs from the host environment; configure them outside this block.
# Explicit environment always wins, including an explicitly empty string. Scalars are
# stringified (1 → "1"); an empty value becomes ""; a bare `env:` is a no-op. Unset variables
# are filled before telemetry starts and on config loads. A list of single-key mappings
# (`- KEY: value`) is also accepted. See the variable reference below for scope and defaults.
env:
  # ── E2E test settings ────────────────────────────────────────────────────────────
  # YUKINO_TEST_API_KEY: test-key     # Enables the real-provider memory consolidation test
  # YUKINO_TEST_BASE_URL: https://api.deepseek.com # Default test provider endpoint
  # YUKINO_TEST_MODEL: deepseek-flash # Default test model
  # YUKINO_TEST_PROTOCOL: openai-compat # anthropic | openai | openai-compat (default)
  # ── OpenTelemetry — see the Telemetry section; telemetry stays off without exporters ─
  # OTEL_SDK_DISABLED: "true"         # true disables OpenTelemetry and Langfuse tracing
  # OTEL_SERVICE_NAME: yukino         # Service name; defaults to yukino
  # OTEL_RESOURCE_ATTRIBUTES: deployment.environment.name=production
  # OTEL_TRACES_EXPORTER: otlp        # Comma-separated: otlp | console | none
  # OTEL_LOGS_EXPORTER: otlp          # Comma-separated: otlp | console | none
  # OTEL_METRICS_EXPORTER: otlp       # Comma-separated: otlp | console | prometheus | none
  # OTEL_EXPORTER_OTLP_PROTOCOL: http/protobuf # Shared protocol: grpc | http/json | http/protobuf
  # OTEL_EXPORTER_OTLP_TRACES_PROTOCOL: http/protobuf # Per-signal protocol overrides
  # OTEL_EXPORTER_OTLP_LOGS_PROTOCOL: http/protobuf
  # OTEL_EXPORTER_OTLP_METRICS_PROTOCOL: http/protobuf
  # OTEL_EXPORTER_OTLP_ENDPOINT: https://collector.example.com # Shared collector endpoint
  # OTEL_EXPORTER_OTLP_TRACES_ENDPOINT: https://collector.example.com/v1/traces
  # OTEL_EXPORTER_OTLP_LOGS_ENDPOINT: https://collector.example.com/v1/logs
  # OTEL_EXPORTER_OTLP_METRICS_ENDPOINT: https://collector.example.com/v1/metrics
  # OTEL_EXPORTER_OTLP_HEADERS: authorization=Bearer token
  # OTEL_METRIC_EXPORT_INTERVAL: 60000 # Metric export interval in ms; defaults to 60000
  # ── Langfuse — enabled when both keys are set ──────────────────────────────────────
  # LANGFUSE_PUBLIC_KEY: pk-lf-xxx
  # LANGFUSE_SECRET_KEY: sk-lf-xxx
  # LANGFUSE_BASE_URL: https://cloud.langfuse.com # Cloud or self-hosted endpoint
  # LANGFUSE_TRACING_ENVIRONMENT: production      # Environment attached to traces
  # LANGFUSE_RELEASE: 1.0.0                       # Defaults to the Yukino version
  # LANGFUSE_FLUSH_AT: 15                         # Spans accumulated before export
  # LANGFUSE_FLUSH_INTERVAL: 0.5                  # Batch flush interval in seconds
  # LANGFUSE_TIMEOUT: 3                           # Export request timeout in seconds
  # ── Sentry — enabled when SENTRY_DSN is set ────────────────────────────────────────
  # SENTRY_DSN: https://xxx@yyy.ingest.sentry.io/1
  # SENTRY_ENVIRONMENT: production
  # SENTRY_RELEASE: 1.0.0                         # Defaults to the Yukino version
  # SENTRY_DEBUG: "true"                          # true enables Sentry SDK diagnostics

# Optional MCP examples: all disabled. Install/configure a trusted server yourself before
# explicitly setting enabled: true. The starter has mcp_servers: [].
# Trusted project entries replace matching global names; call-level arrays replace both.
mcp_servers:
  - name: local-direct # Server names must be unique
    enabled: false
    command: /absolute/path/to/your/mcp-server # stdio executable, not a shell command
    args: [] # Optional executable arguments
    exposure: direct # Tool schemas are exposed directly to the model
    tool_exposure: # Exact matches win; otherwise the first matching wildcard wins
      - tool: "dangerous_*"
        exposure: hidden
  - name: local-deferred
    enabled: false
    command: /absolute/path/to/your/mcp-server
    exposure: deferred # Discover through ToolSearch; native or McpCall wire adaptation
    # Child environment (stdio only). ${VAR}, ${VAR:-default}, $VAR are expanded only when
    # connecting; an unset variable without a default fails that enabled connection.
    env:
      API_KEY: "${YUKINO_MCP_API_KEY}"
  - name: http-code-mode
    enabled: false
    url: "https://mcp.example.com/mcp" # Authenticated gateway. Choose command or url.
    transport: http # Streamable HTTP; default for URL servers
    exposure: code-mode # CodeMode only; also requires code_mode.mode: on or only
    # Headers use the same expansion as env. HTTP env values are available for substitution.
    headers:
      Authorization: "Bearer ${YUKINO_MCP_API_KEY}"
  - name: http-hidden
    enabled: false
    url: "http://localhost:3300/mcp"
    transport: http
    exposure: hidden # No tool invocation; hidden is not a server-disabling switch

# OS-level sandbox wrapping Bash commands in isolated execution
# (seatbelt on macOS, bubblewrap on Linux; unavailable elsewhere).
sandbox:
  enabled: false # Master switch
  # With the sandbox active, Bash commands skip human confirmation (explicit
  # deny/ask rules still apply; Bash tool only). Default: false.
  auto_allow: false
  enable_network: true # Whether sandboxed commands may access the network

# Hooks are opt-in executable configuration; the starter never installs a command hook.
# Add only actions you have reviewed and intend to run.
hooks: []
```

Run `yukino --yolo` to start in `bypassPermissions` for this invocation only. It leaves the configured permission mode unchanged. Explicit deny and ask rules, project trust, tool restrictions and the OS sandbox still apply. Combining `--yolo` with `--permission-mode` is an error.

Runtime preferences use `permission_mode` and `theme` in `config.yaml` and take effect on startup. The safe initial permission mode is `default`; `bypassPermissions` is an explicit user opt-in, never an implicit print/RPC default. MCP tools use server `exposure` (`direct`, `deferred`, `code-mode`, `hidden`) and ordered `tool_exposure` rules; omitted exposure is `deferred`. These exposure rules do not authorize connections or execution: keep optional servers disabled until explicitly configured and approved. Automatic TUI update checks and background task support are always enabled. Background shell tasks can be started explicitly, created on timeout, or moved from foreground with Ctrl+B when a task manager is attached.

### Environment variables

These variables configure end-to-end tests.

| Variable               | Values / default                                                | Purpose                                                                                               |
| ---------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `YUKINO_TEST_API_KEY`  | Unset                                                           | Enable the E2E memory consolidation test against a real provider; without a key it is skipped.        |
| `YUKINO_TEST_BASE_URL` | `https://api.deepseek.com`                                      | Provider endpoint for that E2E test.                                                                  |
| `YUKINO_TEST_MODEL`    | `deepseek-flash`                                                | Model for that E2E test.                                                                              |
| `YUKINO_TEST_PROTOCOL` | `anthropic`, `openai`, `openai-compat`; default `openai-compat` | Select the matching Anthropic, OpenAI Responses, or OpenAI Chat Completions client for that E2E test. |

The standalone test runner reads `YUKINO_TEST_API_KEY`, `YUKINO_TEST_BASE_URL`, `YUKINO_TEST_MODEL`, and `YUKINO_TEST_PROTOCOL` from its process environment and does not load `config.yaml`; export them before running the E2E test. The protocol must match the provider endpoint; an unsupported value fails validation. CLI environment defaults fill only unset variables. Restart Yukino to change or remove a default that has already been applied.

Yukino also sets the following variables for hooks, native helpers, and test infrastructure. These are internal process inputs, managed by their caller rather than user configuration:

| Variable                   | Set by             | Value                                                                           |
| -------------------------- | ------------------ | ------------------------------------------------------------------------------- |
| `YUKINO_EVENT`             | Hook runner        | Current hook event name.                                                        |
| `YUKINO_TOOL`              | Hook runner        | Current tool name, or an empty string when absent.                              |
| `YUKINO_FILE_PATH`         | Hook runner        | Current file path, or an empty string when absent.                              |
| `YUKINO_COMPUTER_INPUT`    | Computer-use tool  | Base64-encoded JSON action passed to macOS and Windows native helpers.          |
| `YUKINO_COMPUTER_ASSEMBLY` | Computer-use tool  | Temporary Windows helper assembly path for compilation and execution.           |
| `YUKINO_SCREENSHOT_PATH`   | Computer-use tool  | Temporary output path for a Windows screenshot.                                 |
| `YUKINO_CLIPBOARD_PATH`    | Clipboard reader   | Temporary output path for a Windows clipboard image.                            |
| `YUKINO_TEST_HOME`         | Test setup         | A fresh temporary home directory for each test; used by the mocked `homedir()`. |
| `YUKINO_LIB_ENTRY`         | Library entry test | File URL of the built library imported by the child Node.js process.            |

The [TypeScript and Go MCP servers](../mcp/README.md#client-environment-and-headers) support the same `config.json`, dotenv files and process variables. Pass a trusted absolute path with `--config` or `DOTENV_CONFIG_PATH`. Without either, both servers use only process variables and defaults. Both read `YUKINO_DOCS_DIR` (document directory, default `~/.yukino/docs`) and `YUKINO_INDEX_DB` (index database, default `~/.yukino/yukino.db`). They may be supplied through CLI environment defaults when Yukino starts that server as a child process, or through its `mcp_servers[].env`. The examples use `YUKINO_MCP_API_KEY` and the repository's `mcp.json` uses `YUKINO_MCP_AUTH_TOKEN` as credential placeholders expanded in MCP configuration; these names have no built-in CLI behavior.

Other environment variables are read-only inputs to Yukino and belong in the host environment, outside the global `env` block. These include provider key fallbacks (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`) and IDE integration (`CLAUDE_CODE_SSE_PORT`, `CLAUDE_CONFIG_DIR`, default `~/.claude`). Terminal and OS probes include `TERM`, `TERM_PROGRAM`, `TERM_PROGRAM_VERSION`, `COLORTERM`, `TMUX`, `VTE_VERSION`, `KITTY_WINDOW_ID`, `ZED_TERM`, `WT_SESSION`, `COLORFGBG`, `SHELL`, `DISPLAY`, `WAYLAND_DISPLAY`, `CI`, `SSH_CONNECTION`, `SSH_CLIENT`, and `SSH_TTY`; color and hyperlink controls such as `FORCE_COLOR`, `NO_COLOR`, and `FORCE_HYPERLINK` are also host inputs.

### Path and shell restrictions

Main agents, subagents, and teammates use the same path sandbox policy: read-only tools can access paths outside the working directory without path approval. Writes outside the agent's working directory, the system temp directory, or an explicitly allowed root require approval unless an explicit allow rule applies. `bypassPermissions` disables this path sandbox; switching back restores it. Explicit deny/ask rules and an agent's own plan approval lock still apply. The OS-level Bash sandbox is separate and remains controlled by the `sandbox` configuration or the TUI's `/sandbox` command. Isolated worktree agents instead receive their own worktree write root, without the parent workspace or a shared system-temp write grant; per-command output directories remain writable. Explicit OS deny-write entries still take precedence.

Sandboxed worktree agents can stage and commit through their own Git metadata and branch directory, plus Git's shared object store. Parent and sibling working trees, indexes and branch refs remain outside those grants. New worktree branches use `worktree/<slug>/work` so ref locks stay in an independently writable directory. Each isolated agent uses a private temporary directory inside its Git metadata, exposed through `TMPDIR`, `TMP` and `TEMP`.

Shell rules check every executable segment separated by newlines, `;`, `&&`, `||`, `|`, and `&`, respecting literal quotes and escapes. Remembered shell rules retain the first two words plus `*`; a rule for one segment does not authorize later segments. Substitution, redirection, environment assignments (including Bash `+=`), wrappers and unsupported control syntax cannot use remembered prefixes for automatic approval. With applicable explicit restrictions, uninspectable syntax is conservatively denied or requires approval even in bypass mode. Permission dialogs show the scopes they will remember; tools without a stable scope offer one-time approval only. File rules canonicalize relative, home-relative and symlink paths before matching.

Sandbox configuration applies to TUI, print, Remote/A2A, and in-process teammates. Enabling it fails closed when the native backend is unavailable. `bypassPermissions` does not disable it. Relative allow/deny write paths resolve against the command's execution directory; home-relative paths use the same resolver as file tools. Each command runs the official `@anthropic-ai/sandbox-runtime` in a separate helper process so concurrent worktrees and background tasks keep independent policies and cleanup. Linux requires bubblewrap, socat and ripgrep; macOS uses sandbox-exec. The policy confines Bash writes; runtime convenience write roots outside the command's grants are denied. With `enable_network: true`, outbound traffic uses the runtime's HTTP/SOCKS proxies with destinations permitted by Yukino; native runtime restrictions still apply to raw sockets and local connections. With `enable_network: false`, outgoing connections are denied. Runtime protections for shell configuration and Git hooks also apply; it does not wrap PowerShell or MCP executables.

### Provider fields and sampling

| Field                             | Required | Description                                                                                                                |
| --------------------------------- | -------- | -------------------------------------------------------------------------------------------------------------------------- |
| name                              | yes      | Display name for the provider                                                                                              |
| protocol                          | yes      | One of: anthropic, openai, openai-compat                                                                                   |
| base_url                          | yes      | API base URL                                                                                                               |
| model                             | yes      | Model identifier                                                                                                           |
| api_key                           | no       | API key (falls back to environment variable)                                                                               |
| thinking                          | no       | Thinking level: off, minimal, low, medium, high, xhigh, max (default: `high` for every protocol).                          |
| reasoning                         | no       | Explicit capability switch: `false` disables reasoning entirely; omitted leaves the provider default in place.             |
| sampling_params                   | no       | JSON object merged into OpenAI Responses / OpenAI-compatible request bodies. Ignored by Anthropic.                         |
| sampling_params_by_thinking_level | no       | Sampling overrides keyed by off/minimal/low/medium/high/xhigh/max, selected after the logical thinking level is clamped.   |
| thinking_level_map                | no       | Per-level overrides mapping a logical level to a provider effort string (or `null` to disable that level).                 |
| thinking_mode                     | no       | Anthropic only: `budget` (default) or `adaptive`; adaptive sends effort-based `output_config` instead of a token budget.   |
| context_window                    | no       | Context window in tokens (default: 1000000; no model-name inference)                                                       |
| max_output_tokens                 | no       | Output cap for the model (default: 128000, never above `context_window`). Set this for models with a smaller output limit. |

The thinking level controls reasoning depth. For `anthropic` in the default `budget` mode it maps to a thinking token budget (minimal 1024, low 2048, medium 8192, high 16384, xhigh 32768, max 65536); with `thinking_mode: adaptive` it maps to an effort-based `output_config` instead (minimal resolves to low, xhigh to high). For `openai` and `openai-compat`, off through high map to the matching provider reasoning effort; xhigh and max collapse to high unless `thinking_level_map` explicitly maps them to a provider-supported value. The budget shares `max_output_tokens` and always leaves at least 1024 answer tokens, so lower `max_output_tokens` shrinks the thinking budget instead of disabling it (below a 2048-token cap no valid budget remains and thinking falls back to disabled). Levels the model does not support are declared through `thinking_level_map` (map to a supported effort, or `null` to disable) and `reasoning: false`; an unsupported request is clamped down to the nearest available level. Use `/thinking <level>` to change it at runtime (the change is applied to the active client and saved to `~/.yukino/config.yaml`), or bare `/thinking` to open a picker of the levels the active provider supports.

The Node and Go harnesses use the same OpenAI sampling settings. In Go, use `llm.WithSamplingParams(ctx, params)` for a single request. Cache warming selects the off level and disables tool selection before applying overrides.

Sampling merge order is `sampling_params` → the effective level in `sampling_params_by_thinking_level` → `LLMStreamOptions.samplingParams`. Trusted project overrides merge with the same provider's global defaults per key and per thinking level; changing the model, protocol, or endpoint clears inherited model metadata. Overrides replace individual keys, including explicit `null`; they do not mutate configuration. These fields pass through as JSON without name translation, so choose parameters supported by your endpoint. As in PI, sampling keys merge last and can override named request fields. Anthropic ignores this OpenAI-specific configuration.

```yaml
sampling_params:
  temperature: 0.6
  top_p: 0.9
  top_k: 40
sampling_params_by_thinking_level:
  off:
    temperature: 0.2
  high:
    temperature: 0.8
    top_k: 60
```

API keys are resolved in this order: explicit api_key field, then environment variables (ANTHROPIC_API_KEY for anthropic, OPENAI_API_KEY for openai and openai-compat).

### Hook conditions

Omit `condition` to run a hook on every matching event.

A condition is a JavaScript expression evaluated against the hook context; a truthy result fires the hook. These variables are in scope:

| Variable   | Type   | Value                                                     |
| ---------- | ------ | --------------------------------------------------------- |
| `event`    | string | Event name, e.g. `pre_tool_use`                           |
| `tool`     | string | Tool name (`""` for non-tool events)                      |
| `filePath` | string | The tool's `file_path`/`path` argument (`""` when absent) |
| `message`  | string | Event message (`""` when absent)                          |
| `args`     | object | The tool's arguments, e.g. `args.command`                 |

Examples: `tool === "EditFile"`, `["EditFile", "WriteFile", "Bash"].includes(tool)`, `/\.ts$/.test(filePath)`, `event.endsWith("tool_use") && !tool.startsWith("Read")`.

Expressions that fail to compile or throw at runtime (syntax errors, misspelled method names, undefined variables) are logged and treated as false, so the hook is skipped.

### Telemetry

Telemetry is disabled by default and is configured only through environment variables. Yukino's OpenTelemetry and Langfuse instrumentation does not send prompts, model output, thinking content, tool arguments, tool results, file paths, API keys, or raw session IDs. Session identifiers included in traces are hashed. Sentry separately sends exception diagnostics as described below.

#### OpenTelemetry

Set at least one exporter variable to enable OpenTelemetry:

| Variable                              | Values / purpose                                                                                                    |
| ------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `OTEL_SDK_DISABLED`                   | Set to `true` to disable OpenTelemetry and Langfuse tracing.                                                        |
| `OTEL_SERVICE_NAME`                   | Service name; defaults to `yukino`.                                                                                 |
| `OTEL_RESOURCE_ATTRIBUTES`            | Comma-separated resource attributes, for example `deployment.environment.name=production`.                          |
| `OTEL_TRACES_EXPORTER`                | Comma-separated `otlp`, `console`, or `none`.                                                                       |
| `OTEL_LOGS_EXPORTER`                  | Comma-separated `otlp`, `console`, or `none`.                                                                       |
| `OTEL_METRICS_EXPORTER`               | Comma-separated `otlp`, `console`, `prometheus`, or `none`.                                                         |
| `OTEL_EXPORTER_OTLP_PROTOCOL`         | Default OTLP protocol: `grpc`, `http/json`, or `http/protobuf`.                                                     |
| `OTEL_EXPORTER_OTLP_TRACES_PROTOCOL`  | Optional trace-specific protocol override.                                                                          |
| `OTEL_EXPORTER_OTLP_LOGS_PROTOCOL`    | Optional log-specific protocol override.                                                                            |
| `OTEL_EXPORTER_OTLP_METRICS_PROTOCOL` | Optional metric-specific protocol override.                                                                         |
| `OTEL_EXPORTER_OTLP_ENDPOINT`         | Shared OTLP collector endpoint.                                                                                     |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`  | Optional trace-specific endpoint.                                                                                   |
| `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT`    | Optional log-specific endpoint.                                                                                     |
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | Optional metric-specific endpoint.                                                                                  |
| `OTEL_EXPORTER_OTLP_HEADERS`          | Shared comma-separated OTLP headers. Signal-specific standard header variables are also supported by the exporters. |
| `OTEL_METRIC_EXPORT_INTERVAL`         | Metric export interval in milliseconds; defaults to `60000`.                                                        |

Example:

```bash
export OTEL_TRACES_EXPORTER=otlp
export OTEL_METRICS_EXPORTER=otlp
export OTEL_LOGS_EXPORTER=otlp
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=https://collector.example.com
export OTEL_EXPORTER_OTLP_HEADERS="authorization=Bearer token"
```

#### Langfuse

Langfuse tracing is enabled when both `LANGFUSE_PUBLIC_KEY` and `LANGFUSE_SECRET_KEY` are set. It shares Yukino's trace hierarchy with OpenTelemetry.

| Variable                       | Purpose                                             |
| ------------------------------ | --------------------------------------------------- |
| `LANGFUSE_PUBLIC_KEY`          | Langfuse project public key.                        |
| `LANGFUSE_SECRET_KEY`          | Langfuse project secret key.                        |
| `LANGFUSE_BASE_URL`            | Langfuse cloud or self-hosted endpoint.             |
| `LANGFUSE_TRACING_ENVIRONMENT` | Environment attached to traces.                     |
| `LANGFUSE_RELEASE`             | Release identifier; defaults to the Yukino version. |
| `LANGFUSE_FLUSH_AT`            | Number of spans accumulated before export.          |
| `LANGFUSE_FLUSH_INTERVAL`      | Batch flush interval in seconds.                    |
| `LANGFUSE_TIMEOUT`             | Export request timeout in seconds.                  |

#### Sentry

Sentry is enabled when `SENTRY_DSN` is set. It reports process-level errors only; performance tracing remains handled by OpenTelemetry.

Before export, Yukino removes request bodies and cookies, redacts credential fields, bearer tokens, and known secret environment values, and replaces home-directory prefixes. Cancellation errors are ignored. Exception messages and stack diagnostics remain available for debugging; this filtering does not classify every possible secret embedded in arbitrary error text.

| Variable             | Purpose                                             |
| -------------------- | --------------------------------------------------- |
| `SENTRY_DSN`         | Sentry project DSN.                                 |
| `SENTRY_ENVIRONMENT` | Deployment environment.                             |
| `SENTRY_RELEASE`     | Release identifier; defaults to the Yukino version. |
| `SENTRY_DEBUG`       | Set to `true` to enable Sentry SDK diagnostics.     |

### Project-level MCP servers (.mcp.json)

Server names must remain unique after each character outside `A-Z`, `a-z`, `0-9` and `_` becomes `_`. For example, `my-server` and `my.server` both produce `my_server`. Yukino rejects the conflicting batch before connecting.

Each published tool also needs a unique `mcp__<server>__<tool>` name. The same character replacement applies to tool names across all discovery pages. Check for double underscores inside either name. For example, tool `b__c` on server `a` and tool `c` on server `a__b` both produce `mcp__a__b__c`. Yukino rejects the conflicting server’s tools and keeps the existing route.

In addition to `mcp_servers` in `config.yaml`, Yukino reads a project-level `.mcp.json` from the working directory, using the following format:

```json
{
  "mcpServers": {
    "yukino-mcp": {
      "enabled": true,
      "command": "npx",
      "args": ["-y", "@yukino.js/mcp@latest"]
    },
    "remote": {
      "type": "http",
      "url": "https://example.com/mcp"
    }
  }
}
```

Use `command` with optional `args` and `env` for stdio, or `url` with optional `headers` for Streamable HTTP. Yukino infers the transport unless you specify `"type": "stdio"` or `"type": "http"`. YAML uses `transport`. Project subprocesses run in the project directory. Set OAuth credentials and custom working directories only in user configuration.

Yukino asks for project trust before starting project servers. A trusted project can replace a same-named user server. If the project declares a name in both `.yukino/config.yaml` and `.mcp.json`, the YAML declaration wins. Set `enabled` to `false` to disable a server before expansion or connection. It defaults to `true`.

- An unreadable file, malformed JSON or invalid top-level structure produces a warning. The agent starts without that file. A file with no valid entries does not request trust by itself.
- With a valid `mcpServers` object, Yukino skips invalid entries individually. Check the server name and field spelling, especially `enabled`. Avoid names that become identical when punctuation is replaced with underscores.
- Use `${VAR}`, `${VAR:-default}` or `$VAR` in commands, arguments, environment values, URLs and headers. Project servers can use explicit project values and a limited set of host variables for paths, temporary directories and locale. An unresolved reference or unsafe URL skips that entry. A server that fails to connect or list tools during startup leaves the agent usable.

After correcting the file, use `/reload` to rediscover project resources. Changes to executable declarations require matching trust. Invalid entries drop out of the active configuration on reload. Errors in `.yukino/config.yaml` still require correction.

Use `/mcp reload` to rebuild the active project's authorized resources. The SDK and RPC can connect and disconnect individual servers. The SDK also supports reloading one named server. Registrations carry host-generated source/owner/scope and are revoked on disposal; borrowed resources are not closed by another session.

## Coordinating work

### Tasks, TODOs, and background work

Task tracking and task execution are separate:

- Every host (terminal, print, Remote and A2A) exposes one `TodoWrite` tool for tracking. Call `TodoWrite({})` to refresh the current board without writing. Without a team it uses the agent's private list; creating or restoring a team routes the leader to the shared board, including coordinator mode. Deleting the team restores the private list. Teammates use the shared board; ordinary subagents and forks keep independent private lists. The tool and schema remain stable across board switches.
- `TodoWrite({todos: [...]})` applies incremental edits in one atomic transaction. Items without `id` create tasks and require `subject`; status defaults to `pending` and description to an empty string. Items with an existing `id` update only submitted fields. Creation and updates both accept `description`, `status`, `owner`, `priority`, `metadata`, `blocks` and `blockedBy`. Omitted tasks and fields are retained. Empty arrays do nothing. Delete tasks explicitly with `TodoWrite({deleteIds: ["1"]})`; deleting removes their reciprocal dependency links. Tracking never launches work; assigning a shared task notifies its owner after commit.
- Results contain `boardId`, the complete `todos` snapshot, and a `progress` string using `DONE completed/total`; only completed items contribute to the numerator. An invalid edit rejects the entire batch without partial writes, consuming IDs, or publishing changes. Unknown fields, unknown task IDs and repeated edits to the same ID are rejected.
- Statuses are `pending`, `in_progress`, `completed`, `blocked`, and `cancelled`. `blocks` and `blockedBy` replace the specified dependency list and maintain reciprocal links; an empty array removes those links. Referenced IDs must exist before the call; forward references, self-dependencies, conflicting link edits and cycles are rejected. Starting blocked work fails atomically. Only completed dependencies unblock work; cancelled dependencies remain unresolved until their links are removed. Shared writes reload and commit under one cross-process lock. Teammates automatically claim tasks when marking them in progress, cannot take another worker's task, and cannot start a second task while one is already in progress. The leader can explicitly reassign work; stop its old worker before reassignment if it is still executing.
- Interactive/Remote/A2A private lists persist per session in `~/.yukino/yukino.db`, with a stored next-ID counter so deleting or clearing items never reuses IDs on resume. Shared boards use project-scoped team storage. Corrupt or inconsistent stores fail explicitly. Print mode's private checklist lasts for that invocation. The terminal's TODO progress follows the same private list or shared board as TodoWrite, including teammate updates, blocked items, and cancelled items. When every item is completed, the progress line hides after five seconds without deleting tasks or resetting IDs. Adding or reopening an unfinished item shows it again and cancels the pending hide. Switching sessions or boards starts a fresh completion countdown.
- `Agent` executes delegated work. Background Agent/Bash/PowerShell invocations return runtime task IDs, distinct from TODO IDs. `TaskOutput` inspects one of these IDs or waits once (`wait: true`, `timeout_ms: 0..60000`). It does not consume automatic completion notifications or stop a task on timeout. Prefer notifications over polling. `TaskStop` remains the explicit cancellation mechanism.

The common built-in registry is used by terminal, print, Remote/A2A, and in-process teammates. Delegation, coordinator, and per-agent tool restrictions still filter that registry.

### File patches

`ApplyPatch({ patch })` accepts standard unified diffs with `---` / `+++` file headers and numbered `@@` hunks. Use `/dev/null` for the old path when creating a file, or the new path when deleting one. Paths are relative to the working directory or absolute; conventional `a/` and `b/` prefixes are removed. Different source and destination paths move a file. Additions require a new path. Binary patches, copies, and mode changes are rejected.

```diff
--- a/src/example.ts
+++ b/src/example.ts
@@ -1,3 +1,3 @@
 function example() {
-  return false;
+  return true;
 }
```

Read existing sources and overwritten move destinations first. Context and deleted lines must match exactly; no whitespace or punctuation normalization is performed. Consistent LF/CRLF conversion and final-newline handling follow the diff format. All files are checked before writing, but a multi-file batch is not a transaction: failures report changes already committed. File permissions, history backups, and stale-state checks still apply.

### Workflows

`Workflow` runs a plain JavaScript script that orchestrates Yukino subagents in the background. Start with `/ultra-code <task>`, invoke a named script with `/<name>`, or call the tool with one of `script`, `name`, or `scriptPath` plus JSON `args`. Named scripts live in `.yukino/workflows/<name>.js`, `.mjs`, or `.ts` in the project. TypeScript syntax is not transpiled.

```js
export const meta = {
  name: "review-files",
  description: "Review files independently, then collect the findings",
  phases: [{ title: "Review" }],
};
phase("Review");
const results = await parallel(
  args.files.map(
    (file) => () =>
      agent("Review " + file, { agentType: "review", label: file }),
  ),
);
return results.filter(Boolean);
```

Save the example under `.yukino/workflows/review-files.js` and invoke it with a `files` array.

```js
Workflow({ name: "review-files", args: { files: ["src/example.ts"] } });
```

Scripts receive `agent(prompt, options)`, `parallel(thunks)`, `pipeline(items, ...stages)`, `phase(title)`, `log(message)`, `workflow(name | {scriptPath}, args)`, `args`, and `budget`. A pipeline runs stages sequentially within each item while items overlap. A nested workflow may invoke agents but cannot nest another workflow. Use top-level `return` for results; imports and extra exports are rejected. Time and randomness must be supplied through args for replay. Scripts run in a QuickJS-WASI worker; metadata is parsed as a static data literal, never evaluated in Node. No host-JavaScript fallback exists. Host services still execute authorized agents and tools, so the VM is not an OS sandbox for their effects.

Agent options include JSON `schema`, `agentType`, `model`, `maxTokens`, `allowedTools`, `label`, `phase`, and `isolation: "worktree"`. Agent roles, tool restrictions, and permissions still apply. Failed agents return `null` or a recorded partial failure; scripts must handle it. A failed or uncertain agent with possible effects is not blindly executed a second time. A script can complete with partial results. Concurrent agents default to 3, with `maxConcurrency` configurable up to 16; the per-run agent-call limit is 1000. Worktree changes remain separate and are not merged automatically.

The tool returns `run_id`, `task_id`, and a saved script path. Results arrive through the normal task-notification channel; `TaskOutput` and `TaskStop` use `task_id`. Print mode waits for workflow tasks before exiting. `/workflows` opens the terminal monitor with phase and agent progress: Tab switches runs, ↑↓ selects agents, x stops one agent, K stops a run, r resumes a finished run, and Esc closes the panel. In every host, `/workflows list`, `/workflows <run_id>`, `/workflows stop <run_id>`, and `/workflows resume <run_id>` provide text controls.

Workflow runs live under `~/.yukino/projects/<project-key>/workflows/<run_id>/`. The editable source snapshot is stored in `script.js`. The replay source, arguments, journal entries, and run state are stored in `~/.yukino/yukino.db`. Resume with `Workflow({resumeFromRunId: "..."})` to reuse the saved source and arguments. Supply a new source or args to override them. Matching completed bridge calls replay from the durable journal. Source divergence preserves verified results and invalidates a suffix; started calls with no recorded outcome block automatic replay of uncertain effects. Ordinary JavaScript runs again during replay. Keep side effects inside agents and keep script control flow deterministic.

### Worker lifecycle

Agent defaults to `kind: "teammate"`, joins the selected team or creates one automatically when none exists, and generates the teammate name from its description. Multiple teams can coexist; pass `team_name` when multiple teams exist. Use `kind: "subagent"` for one-shot runs and `worktree: true` for Git worktree isolation; agent definitions also accept a boolean `worktree` default, which a call can override. The optional `model` field is unnecessary for most tasks. `TeamCreate` adds a team, named via its optional `name` parameter or auto-generated when omitted, and keeps existing teams running. `TeamList` lists all teams. Use `team_name` with Agent, SendMessage, TodoWrite, TaskStop, and TeamDelete to select the target team; when only one team matches, it can be omitted. Teammates always send messages and edit tasks within their own team. The progress display combines tasks from all teams.

`Agent` selects its role and context independently: `subagent_type` defaults to `"general-purpose"`, while `fork` defaults to `true` for every role.

| Parameters                           | Role            | Initial context                 |
| ------------------------------------ | --------------- | ------------------------------- |
| `subagent_type: "plan", fork: true`  | plan            | Copy of the parent conversation |
| `subagent_type: "plan", fork: false` | plan            | Fresh conversation              |
| `fork: true`                         | general-purpose | Copy of the parent conversation |
| `fork: false`                        | general-purpose | Fresh conversation              |

The same combinations work for other built-in and user-defined roles. Role tool restrictions, permissions, models, and `max_turns` apply in either context mode. `run_in_background` separately controls one-shot scheduling. For persistent teammates, `fork` seeds the initial conversation once; later assignments reuse the teammate's own history. Forking copies the conversation without sharing subsequent changes, and closes pending parent tool calls only in the copied transcript.

Ordinary subagents run once. On completion, failure, or interruption, the host waits for their owned background commands to stop and releases their scoped tool registry. Parent-owned MCP tools are borrowed, not shut down by a child. Background task records and subagent transcripts persist in `~/.yukino/yukino.db`. `TaskOutput` includes the transcript session ID and timestamps. Finished results remain queryable from disk after the in-memory retention limit, and delivered notifications are recorded in the leader's session. Resuming restores terminal outcomes and reports abandoned running tasks as interrupted failures. Iteration-limit and model failures preserve partial text alongside the error and transcript. Cancellation callbacks are discarded when runners settle. A fork cannot create or replace teams, or stop parent-owned work.

An explicit `run_in_background: false` overrides a predefined agent's `background: true`; when omitted, the definition supplies the default, independently of `fork`. Role files accept a UTF-8 BOM before frontmatter. Delegated agents cannot manage the main session's persistent goal.

Ordinary subagents have no default model-turn limit. Role files can set a positive `max_turns` to impose one. Fresh and inherited conversations, foreground and background execution all use the selected role's limit. Reaching a configured limit reports failure with partial output and the transcript session ID.

Persistent teammates become idle after each turn. They keep conversation context and access to the shared task board for follow-up assignments, but must send findings with `SendMessage`; final text is not automatically forwarded to the leader. They exit on explicit shutdown, cancellation, failure, or loss of the leader. Exit clears live permission/cancellation references, releases owned tools, and resets unfinished owned tasks to unassigned/pending. Completed and cancelled records remain intact. Teammate task ownership is not released merely because a turn becomes idle.

The team retains at most 200 terminated member summaries; running and idle members are never evicted. Agent generates unique teammate names among retained members.

#### Delegated permission model

Agent definitions support `permission_mode: default | acceptEdits | plan | bypassPermissions`. Subagents and teammates use **rank-based permission composition**, with three distinct values:

- **Own permission mode** (`ownMode`): the child's stored, mutable mode. It is initialized from the agent definition's `permission_mode`, or set to `plan` when an Agent is spawned with `kind: "teammate"` and `subagent_type: "plan"`; omitted values remain unset. Leader approval can replace this value with the approved execution mode, as can automatic plan approval outside coordinator mode. Changes to the parent's mode do not rewrite it.
- **Parent effective mode** (`parentMode`): the current effective mode of the immediate parent agent, such as the main agent or team leader.
- **Effective permission mode** (`effectiveMode`): the mode used for the child's tool permission checks, computed from its own mode and the parent's effective mode.

Permission ranks define the composition order:

| Rank | Modes               |
| ---- | ------------------- |
| 1    | `default`, `plan`   |
| 2    | `acceptEdits`       |
| 3    | `bypassPermissions` |

Subject to the mandatory constraints below, the effective rank is the maximum of the child's own rank and the parent's effective rank. An unset own mode contributes `default`:

```text
rank(effectiveMode) = max(rank(ownMode ?? default), rank(parentMode))
```

The selected rank resolves to `bypassPermissions` at rank 3 and `acceptEdits` at rank 2. At rank 1, the child's own mode determines the result, with `default` used when unset. `default` and `plan` share a rank but retain distinct execution policies; a parent in `plan` does not implicitly place an unspecified child in plan mode.

Resolution is dynamic on each permission check, including during foreground, background, fork, and worktree runs. Parent mode changes recompute the child's effective mode without changing its stored own mode. Child mode changes do not change the parent or sibling agents. The resulting mode matrix is:

| Child's own mode  | Parent default    | Parent acceptEdits | Parent bypassPermissions | Parent plan       |
| ----------------- | ----------------- | ------------------ | ------------------------ | ----------------- |
| Omitted           | default           | acceptEdits        | bypassPermissions        | default           |
| default           | default           | acceptEdits        | bypassPermissions        | default           |
| acceptEdits       | acceptEdits       | acceptEdits        | bypassPermissions        | acceptEdits       |
| bypassPermissions | bypassPermissions | bypassPermissions  | bypassPermissions        | bypassPermissions |
| plan              | plan              | acceptEdits        | bypassPermissions        | plan              |

Mandatory policy constraints take precedence over rank composition:

- **Permanent read-only roles:** built-in `explore` workers and one-shot `plan` subagents always use `plan`, including follow-up assignments. Parent modes and plan approval cannot grant them execution permissions.
- **Coordinator plan approval:** a teammate required to submit a plan for leader review remains in `plan` until approved, even when the leader uses `acceptEdits` or `bypassPermissions`.

Permission composition selects a mode; tool availability, explicit permission rules, and applicable sandbox policies still govern individual operations. An effective `plan` mode blocks mutations, even through allow rules or sandbox auto-allow, except the declared plan file and internal coordination tools. `max_turns` must be a positive integer. Built-in explore uses the selected parent model unless explicitly overridden.

Teammates run only in-process and route permission requests through the main session. Requests identify the agent and working directory; remembered permission patterns apply to all agents in the project. Plan-mode definitions can use `ExitPlanMode` unless explicitly excluded by their tool restrictions; `EnterPlanMode` remains unavailable to delegated agents. One-shot planning subagents return their plans to the parent without changing its mode. In coordinator mode, teammates with `subagent_type: "plan"` stay read-only until the leader reviews the plan and sends `SendMessage(type="plan_approval_response", to=teammate, request_id=requestId, approve=true/false, content=review feedback)`. The built-in `plan` role plans and then executes as a teammate; one-shot `plan` subagents and all built-in `explore` workers remain permanently read-only and return research without entering execution approval. Rejected plans must be revised and resubmitted. Outside coordinator mode, submitted execution plans remain automatically approved. Approval writes the leader's current mode into the teammate's own mode (`default` when the leader remains in `plan`) and resumes execution under rank composition; it does not authorize subsequent tool calls. This stored mode remains available to later permission checks: a teammate approved under `bypassPermissions` retains that own mode when the leader later switches to `default`, `acceptEdits`, or `plan`. Before resuming execution or plan revision, the host includes queued ordinary team messages with the review feedback so scope corrections are applied in that next turn. Stopped teammates release their task ownership; restored sessions mark old runtimes inactive and reclaim unfinished work. Edited worktrees are retained for explicit integration, not deleted as part of runtime cleanup. Agent teammate calls reuse the selected team; an explicit TeamCreate adds another team without stopping or deleting existing teams. TeamDelete stops and removes only the selected team.

Bash and PowerShell commands recognized by `isSafeCommand` can run in parallel. Unrecognized commands and file mutations share a process-wide FIFO queue keyed by canonical working directory, so agents in the same workspace cannot perform these operations simultaneously. Independent worktree directories have independent queues. Queued operations can be cancelled and recheck permissions before starting. Background commands hold their workspace slot until the tracked shell exits; moving a command to the background does not release it.

`WebFetch` uses `lru-cache` with a 15-minute TTL and a 50 MiB byte budget including content, URLs and keys. Reads update recency. It cancels discarded response bodies and honors cancellation even for cached pages. Direct HTTP/HTTPS access, including project intranet endpoints, remains supported.

Common infrastructure uses maintained libraries: `diff` for line comparison and hunks, `acorn` for static Workflow metadata syntax, `p-queue` for task scheduling, `write-file-atomic` for file replacement, `glob` for generic file scanning, `shell-quote` for command tokenization, `semver` for release comparison, and Express for static browser assets. Yukino extracts YAML frontmatter between standalone `---` lines and parses the metadata with `js-yaml`. Terminal Markdown uses `marked-terminal`, with Shiki and `cli-table3` adapters for code and Unicode-aware cell wrapping.

Shell tokenization follows shell-quote syntax. Quote Windows paths in single quotes and use double quotes around text containing apostrophes. Prompt-template arguments preserve variable names without expanding the host environment. Permission analysis uses parsed command segments; expansions, redirects and syntax it cannot resolve still require explicit approval. It does not inspect the contents of shell interpreter arguments or apply an executable blacklist. Explicit allow/deny rules and permission modes remain in force.

File locks retain the in-house ticket-based implementation with process-liveness checks. Live owners are not evicted solely because their tickets are old; Code Mode and Workflow execution locks reclaim dead owners immediately. Atomic writes preserve file modes, and private state stays restricted to its owner. Cancellation is checked before write admission and temporary-file creation; an admitted atomic commit may finish after cancellation. Git directory, HEAD and branch queries use Git's `rev-parse` and `symbolic-ref` commands, including support for Git-managed reference storage. Diff calculation has a one-second budget; exceeding it omits the preview and reports that line counts are unavailable.

### Persistent goals

`/goal <objective>` sets a goal and starts work. `/goal` or `/goal status` reports its state. The goal is stored with the session in SQLite, survives compaction and `/resume`, and follows conversation checkpoint rewind. `/clear` starts a separate session. Merely reopening a session does not start unattended work.

```text
/goal --budget 100000 Implement the feature and verify every acceptance criterion
/goal pause
/goal resume
/goal replace --budget 150000 Finish the revised objective
/goal complete
/goal clear
```

| State or event   | What happens next                                                                                                                           |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| Active goal      | A normal turn starts another turn. Pending input goes first. Plan mode, interruptions and provider failures suspend automatic continuation. |
| Pause or clear   | The control takes effect during streaming. The current request can still finish.                                                            |
| Repeated blocker | The same blocker on three consecutive goal turns stops continuation. Each turn counts once. Resuming starts a fresh audit.                  |
| 150 turns        | Use `/goal continue` to reset the turn limit.                                                                                               |
| `budget_limited` | Replace the goal with a new budget to continue. An in-flight request can exceed the limit.                                                  |

Only the user can set, replace, pause, resume or clear a goal. The model can inspect it and report `in_progress`, `complete` or `blocked` with a reason. Progress resets the blocker audit for an active goal. A stopped or paused goal stays inactive. Completion requires evidence for the entire objective.

**The budget covers main conversation requests.** It counts input, output, cache reads and cache creation, including the final response. Delegated agents, memory selection and compaction summaries fall outside this counter. Active time excludes idle, paused and restart intervals.

At the budget limit, substantive work stops. Yukino can make one final tool-free request to summarize verified progress, remaining work and blockers. A failed or truncated summary gets no retry. Pending input, plan mode or interruption can defer delivery across session resume.

TUI, Remote/A2A, and print mode share this goal loop. `yukino -p "/goal <objective>"` creates a goal for that invocation's new session. Print mode control queries finish without a model call; invalid commands return a nonzero exit code, and stream JSON retains its final `result` event.

## MCP commands and resources

MCP servers can run over stdio or Streamable HTTP. Server exposure can be `direct`, `deferred` (the default), `code-mode`, or `hidden`. Ordered `tool_exposure` rules refine exposure per tool. A discovery or exposure choice affects presentation only. Server trust, tool policy and pre-tool hooks still govern execution. MCP servers can supply instructions, resource listings, resource templates, and MCP Apps in addition to tools.

| Command                                              | Behavior                                                                                |
| ---------------------------------------------------- | --------------------------------------------------------------------------------------- |
| `/mcp [status [server]]`, `/mcp help`                | Inspect server state or show MCP command syntax.                                        |
| `/mcp connect [server]`, `/mcp disconnect [server]`  | Open or close a configured server connection.                                           |
| `/mcp reload [server]`                               | Reload one server, or re-read config and reconnect servers when the name is omitted.    |
| `/mcp login [server]`, `/mcp logout [server]`        | Authorize an OAuth-enabled Streamable HTTP server or clear its authorization.           |
| `/mcp resources [server]`, `/mcp templates [server]` | Browse advertised resources or expand a resource template and confirm an explicit read. |
| `/mcp read [server] <uri>`                           | Read a URI and return the result to the host.                                           |
| `/mcp exposure [server] <mode> [tool-rule]`          | Preview and confirm a session exposure change.                                          |

Quote server names containing spaces. Omitting a server where selection is needed opens a picker. Configure `oauth.issuer` on a Streamable HTTP entry in the user configuration's `mcp_servers` list. Project YAML and `.mcp.json` cannot declare OAuth clients or tokens. Supply a registered `client_id` and, if required, a `client_secret`, or explicitly set `registration: dynamic` for a server that supports dynamic registration. Optional `resource` and `scope` select the target or requested scope. The default callback is a local loopback listener. Use `callback: { mode: loopback, port: 0 }` for a dynamically assigned port or `callback: { mode: headless, redirect_uri: "https://client.example.com/callback" }` for a host-managed URL. OAuth tokens are stored privately by server binding. An OAuth server configuration cannot also supply credential headers. On login, open the displayed authorization URL yourself, then wait for the local callback or submit the full callback URL via **Other**. For a server that supports dynamic registration, a user config entry can look like this:

```yaml
mcp_servers:
  - name: example
    url: https://mcp.example.com/mcp
    transport: http
    oauth:
      issuer: https://login.example.com/
      registration: dynamic
      callback:
        mode: loopback
```

Resource reads in the command UI remain host-facing. Model tool calls use `McpResources` and `McpReadResource`. The SDK and RPC expose named server lifecycle, OAuth, exposure and resource operations. See also [MCP configuration](#project-level-mcp-servers-mcpjson) and [MCP Apps](#remote-mode-browser-and-mobile).

## Built-in tool reference

Tool availability depends on the host, active role, installed resources, and tool presentation settings. Use `/status` for session status and `ToolSearch` to discover available deferred schemas. Host policy checks the actual call even when it was discovered or composed indirectly.

| Tools                                                              | Purpose                                                                                                                                                                                                                   |
| ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ReadFile`, `Glob`, `Grep`, `WebFetch`                             | Read text or images, find paths, search approved file contents, and fetch web content as model-readable text or Markdown.                                                                                                 |
| `WriteFile`, `EditFile`, `ApplyPatch`                              | Write a file, make batched exact replacements, or apply a patch spanning multiple operations.                                                                                                                             |
| `Bash`, `PowerShell`, `TaskOutput`, `TaskStop`                     | Run shell commands, inspect background task progress or output, or cancel a task. Shells support streamed output, explicit background execution, and timeouts.                                                            |
| `ComputerUse`                                                      | Capture screenshots, inspect cursor position, click, drag, scroll, and send keyboard input on the host desktop. Available actions and desktop permissions depend on macOS, Windows, or Linux and the display environment. |
| `Agent`, `Workflow`, `CodeMode`                                    | Delegate to workers, coordinate agents in a script, or compose tool calls inside a script.                                                                                                                                |
| `TeamCreate`, `TeamList`, `TeamDelete`, `SendMessage`, `TodoWrite` | Manage teams, send assignments and findings, and update private or shared tracking boards.                                                                                                                                |
| `Goal`, `AskUserQuestion`, `EnterPlanMode`, `ExitPlanMode`         | Inspect and report persistent goal progress, present host questions, or plan and request approval through an interactive host.                                                                                            |
| `EnterWorktree`, `ExitWorktree`                                    | Create and enter an isolated Git worktree, then leave it while keeping it or requesting cleanup.                                                                                                                          |
| `LoadSkill`, `InstallSkill`                                        | Activate a skill for the conversation or install one from an authorized local path or raw Markdown URL.                                                                                                                   |
| `ToolSearch`, `McpCall`, `McpResources`, `McpReadResource`         | Discover tools, dispatch an eligible MCP tool, list resources and templates, or read an explicit URI.                                                                                                                     |
| `SyntheticOutput`                                                  | Supply structured output and optionally validate it against a host-provided schema.                                                                                                                                       |

Large tool results can be trimmed in context with a saved artifact available for later inspection. Tool progress can stream as individual calls finish. Stored tool results preserve call order. Cancellable parallel reads and serialized overlapping mutations preserve the relevant file and permission checks. For exact edit and patch input examples, see [Core capabilities](#core-capabilities) and [File patches](#file-patches).

### CodeMode

Set `code_mode.mode` to `on` for scripts alongside direct tools or `only` to route eligible tools through scripts. The default is `off`. Agent, [Workflow](#workflows), TaskOutput, LoadSkill and plan or worktree transitions remain direct.

Pass an async JavaScript function body in `code`. This example selects twelve lines from a search.

```js
const locations = await tools.Glob({ pattern: "src/**/*.ts" });
if (locations.isError) return locations.output;
return locations.output.split("\n").slice(0, 12).join("\n");
```

- **Discovery.** `inline_budget` allows 12,000 characters of declarations by default. Set it to zero for discovery via `ALL_TOOLS`, `searchTools(query, options)` and `describeTool(name)`.
- **Calls.** The QuickJS WASM worker accesses files, networks and processes through authorized tools. Call `tools.<exactName>(args)` or `namespaces.<namespace>[name](args)`. Tool errors set `isError`. Bridge errors reject the promise.
- **Output.** Use `text()`, `console.log()`, `image(block)` or `return`. `max_output_tokens` defaults to 10,000 (1–100,000). Larger text goes to a file.
- **State.** `store(key, value)` and `load(key)` share JSON across successful runs on the active branch. `store(key, undefined)` deletes a key. Script failure discards store changes. Tool effects persist.

`timeout_ms` defaults to 300,000 (1–3,600,000), including queue time and tool calls. Two scripts can run at once. Each has a 256 MiB heap, a 256 KiB stack and up to 1,000 calls, 64 pending at once.

**Interruption and recovery**

Closing the host suspends a script. Cancelling it ends the run. Before the next message, Node or Go can resume the saved branch within the original deadline. Changes to the script, runtime fingerprint or original tool declarations block recovery.

| Nested call                    | Recovery                                                            |
| ------------------------------ | ------------------------------------------------------------------- |
| Result saved                   | Replay in completion order with the original clock and random seed. |
| Never started                  | Run under current permissions and hooks.                            |
| Started without a saved result | Stop. Verify external state before retrying a write.                |

## Project resources and extensions

### Skills and prompts

User prompts live in `~/.yukino/prompts/`. Trusted projects can supply `.yukino/prompts/`. Run a Markdown prompt template as `/<name> [args]`. User skills come from `~/.agents/skills/` and `~/.yukino/skills/`; project skills come from `.agents/skills/` at the Git root and down to the working directory. A skill root contains a `SKILL.md` with YAML frontmatter and a Markdown body. The `name` identifies the command; `description` advertises when it applies. Use `mode: inline` for instructions in the current conversation or `mode: fork` for a delegated run. Fork metadata supports a `model` override and `fork_context: full | recent | none`.

`/skills` lists the catalog. `/skill <name> [args]` or the skill's own slash command runs it, and `/skills reload` refreshes the catalog. The catalog checks changed files on access. Approved project declarations and changes are governed by [project trust](#project-trust-and-session-trees). Automatic memory is independent of instructions and skills. `/memory` inspects saved entries and `/memory clear` clears them. Memory storage and scopes are documented under [Storage](#storage).

### Custom agent roles

Built-in roles are `general-purpose`, `plan`, `explore`, and `review`. Add a Markdown definition under `~/.yukino/agents/`. A role with the same `name` overrides a built-in role. The Markdown body becomes its initial instructions.

```markdown
---
name: docs-check
description: Check command examples and links
tools: [ReadFile, Glob, Grep]
max_turns: 8
---

Verify references and return a short list of findings.
```

Frontmatter can also set `disallowed_tools`, `system_prompt`, `model`, `permission_mode`, `background`, and `worktree`. Select a role with `Agent.subagent_type`. Context inheritance, scheduling, and teammate lifetime are described under [Worker lifecycle](#worker-lifecycle). `/review [PR number or URL]` runs a foreground review of a pull request. Running it without an argument lists open pull requests.

### Trusted project configuration

A project can configure provider and model selection, thinking, turn/context/output limits, shell preferences, memory, agent coordination, resource paths, hooks, and named MCP servers in `.yukino/config.yaml`. Resource selectors `prompts`, `skills`, and `workflow` accept `paths` and `disabled` lists. Hooks are merged by `id`, with `enabled: false` available to disable a same-ID hook. Project subprocess environment values are scoped to those processes. User credentials and mandatory permission policy remain user-owned.

Trusted ESM extensions are declared under `extensions` as entries with a `name`, local `.js` or `.mjs` `path`, and optional `enabled`. An enabled module exports `activate(context)` and returns a disposer function or an object with `dispose()`. The extension context exposes `registerMcpServer(config)` and `unregisterMcpServer(name)` for resources owned by that extension. Reload, revocation or disposal tears down its registrations. Files, including local imported modules, are checked against the approved resource manifest. Extensions execute in Node with host privileges.

## Storage

Yukino stores its configuration and runtime state under `~/.yukino`. The current directory (`cwd`) determines where tools execute and which project `/resume` opens. It does not determine the storage root. Directories are created when their features are used. On POSIX, Yukino state directories use `0700` and state files use `0600`, including existing files reopened for reading or appending and temporary files used for atomic replacement. This policy covers runtime state, configuration and memory; it does not chmod working-tree source files. State writes reject symbolic links. These mode bits do not establish a Windows ACL policy.

SQLite uses write-ahead logging. It manages `yukino.db-wal` and the shared-memory index `yukino.db-shm` while the database is open.

```text
~/.yukino/                                 # Per-user storage root for global configuration, reusable definitions, project/session state and diagnostics.
├── config.yaml                            # Provider endpoints, credentials and models; default provider, permission mode, hooks, MCP and runtime settings.
├── AGENTS.md                              # Global Markdown instructions and coding/workflow rules supplied to sessions in every project.
├── permissions.yaml                       # User-wide Tool(pattern) permission rules and their effects, evaluated alongside project-specific rules.
├── yukino.db                              # Transcripts, session and team state, activity, trust, remembered project approvals, workflows, credentials and the default MCP docs index.
├── prompts/                               # Global reusable slash-command templates; nested directories provide command namespaces.
│   └── <command>.md                       # Markdown prompt body and optional YAML metadata; its relative path determines the slash-command name.
├── agents/                                # User-defined agent profiles that add agents or override built-in agent definitions by name.
│   └── <agent>.md                         # YAML model/tool/permission/turn-limit settings plus Markdown task instructions and optional system-prompt override.
├── skills/                                # Yukino-specific global skill catalog, including skills installed through InstallSkill.
│   └── <skill>/                           # One reusable skill package, with its entrypoint and any accompanying scripts, references or assets.
│       └── SKILL.md                       # Skill name, description and execution metadata in YAML frontmatter, followed by Markdown workflow instructions.
├── memory/                                # User-scoped long-term memory shared across projects, including preferences and feedback about assistant behavior.
│   ├── MEMORY.md                          # Global memory entrypoint containing concise topic links and summaries for inclusion in model context.
│   └── <memory>.md                        # Individual user/feedback memory: YAML name, description and type, followed by detailed Markdown content.
├── projects/                              # Project-scoped permission and memory state, isolated by canonical working-directory identity.
│   └── <project-key>/                     # One project namespace; the key is the SHA-256 hash of its canonical absolute cwd.
│       ├── permissions.yaml               # User-authored project Tool(pattern) rules.
│       ├── workflows/<run-id>/            # Editable script.js snapshot.
│       └── memory/                        # Long-term knowledge about this project, such as architecture, conventions, decisions and reference material.
│           ├── MEMORY.md                  # Project memory entrypoint with concise links to project topics and shared global memories.
│           └── <memory>.md                # Project/reference memory with YAML name, description and type plus detailed Markdown facts or guidance.
├── sessions/                              # Session locks, leases and artifacts.
│   ├── <project-key>/                     # Locks and run leases for sessions in this project.
│   └── artifacts/                         # Session-owned supporting data, keyed by session ID independently of the executing agent's current directory.
│       └── <session-id>/                  # File backups, clipboard images, MCP resources and tool/shell output.
│           ├── file-history/              # File-rewind checkpoints and original file bytes, together with clipboard image attachments for this session.
│           │   ├── <file-backup>          # Original file bytes for first-tracked baselines and per-checkpoint versions used to restore workspace files.
│           │   └── <clipboard-image>.png  # Clipboard image bytes; prompt @ references load these PNGs as image attachments in user messages.
│           └── tool-results/              # Full tool responses and shell capture files that remain accessible beyond shortened context/UI previews.
│               ├── <tool-call-id>.txt     # Full text of a spilled tool result, addressed by the encoded tool-call ID and referenced from shortened results.
│               └── shell-<random>.output  # Captured shell stdout/stderr, including complete command output beyond the in-memory preview.
├── plans/                                 # Markdown plan documents shared through explicit per-session plan-file references.
│   └── <slug>.md                          # One plan's Markdown content, used by plan-mode editing, user approval and subsequent plan execution.
├── logs/                                  # Structured Pino logs.
│   └── <session-id>.jsonl                 # Warnings and errors for one logger session.
├── crash.log                              # Timestamped process starts/exits, terminal disconnections and crash stack traces for post-mortem diagnosis.
├── teams/                                 # Persistent team coordination state, isolated by project and team identity.
│   └── <project-key>/                     # Teams belonging to one canonical cwd; prevents unrelated projects from sharing rosters, tasks or mailboxes.
│       └── <team>/                        # Directory identifying a team within this project.
└── worktrees/                             # Git worktrees used to isolate agent changes from the original checkout.
    └── <repository-key>/                  # Repository namespace keyed by the canonical Git repository root; shared across its subdirectories.
        └── <slug>/                        # Named worktree location for an EnterWorktree invocation or a worktree-enabled agent.
            └── <Git working tree>         # Checked-out source files on the worktree branch, the .git link file and copied project .agents resources.
```

Drizzle ORM defines the SQLite tables and runs synchronous queries and transactions through Node.js's built-in `node:sqlite`. Yukino reuses one connection per process and uses WAL so readers can continue while another process commits. Store initialization SQL lives alongside the table definitions in `src/storage/`. JSONL remains the session interchange format for `/export`, `/import`, and the corresponding SDK and RPC APIs.

Yukino creates the unified database on first use and upgrades its schema transactionally.

### Global resources

`config.yaml` contains provider and application settings. `AGENTS.md` supplies global instructions. `permissions.yaml` supplies global permission rules; project rules are stored separately under `projects/`.

`prompts/` contains user slash-command templates, `agents/` contains agent definitions that can override built-in definitions, and `skills/` contains skills installed by `InstallSkill`. Skill discovery also reads standard `~/.agents/skills/` and project `.agents/skills/`, in this order: global standard skills, global Yukino skills, then project standard skills. Later entries override earlier names. Project `AGENTS.md` and `.mcp.json` remain ordinary project resources.

`yukino.db` records user input, canonical project directories, and resolved command names across CLI, WebSocket and print mode. It preserves separate events for identical submissions; input recall merges consecutive duplicate texts and retains the latest 10,000 events. Each input transaction updates cumulative command usage and the project registry while trimming recall to its limit. `memory/` stores user memories shared across projects, while `plans/` stores plan documents; each live session tracks its active plan path.

Pino writes warnings and errors to `logs/<session-id>.jsonl`. Logger startup removes log files older than 30 days. The TUI started with `pnpm dev` also mirrors logs to stderr, and remote mode mirrors them to stdout. `crash.log` records process exits and failures.

### Project namespaces and resume

A project key is the lowercase hexadecimal SHA-256 of the canonical absolute `cwd`. Canonicalization resolves symlinks, so aliases of the same directory share a namespace. Distinct directories, including subdirectories and worktree directories, have distinct namespaces. Renaming or moving a project changes its key.

The database stores conversation transcripts, compaction records and goal state by project. Session locks and run leases live under `sessions/<project-key>/`. `/resume` lists sessions only from the current directory's namespace. `projects/<project-key>/memory/` stores project memories, and `projects/<project-key>/permissions.yaml` defines manually configured project permission rules. Remembered approvals are stored in SQLite by canonical project key. Teams use the same directory-based project key under `teams/`.

For example, starting Yukino in `/workspace/repo/app` and in `/workspace/other` produces different session lists and project memories, while both use the same input history and global prompt templates.

### Session artifacts and teams

`sessions/artifacts/<session-id>/` groups data owned by one session. The database stores each session’s private task list and next-ID counter, background tasks and rewind index. `file-history/` stores original file backups and clipboard images. `tool-results/` stores complete tool output and shell capture files. Session IDs are generated independently of the current directory, so artifacts keep their path when the executing agent switches directories.

Sessions and branch-referenced artifacts are not deleted automatically by an inactivity deadline. Archive and clean up sessions deliberately; reads do not refresh their user activity timestamps. Logs older than 30 days are cleaned separately. Shell output falls back to an operating-system temporary file if session storage is unavailable.

The database scopes rosters, shared task boards and mailboxes by team. In-process teammates use `teams/<project-key>/<team>/` as the team identity.

Both task boards store `{ nextId, tasks }`. `nextId` is the positive integer allocated to the next new task; task IDs are positive decimal strings such as `"1"`. Deleting tasks preserves the counter, so later tasks do not reuse deleted IDs. TodoWrite reads and edits the complete task model, including structured `metadata`. Metadata edits merge top-level keys, with `null` deleting a key and nested values replaced as a whole; omitted fields retain their values.

### Git worktrees

Every Yukino-created worktree is stored at `~/.yukino/worktrees/<repository-key>/<slug>/`. The repository key uses the same SHA-256 algorithm as project keys, applied to the canonical Git repository root rather than the caller's subdirectory. Calls from different subdirectories of the same repository therefore place worktrees together. Different repositories have separate directories even when they use the same slug.

For example, a worktree named `fix-login` created from `/workspace/repo/app` is placed in `~/.yukino/worktrees/<SHA-256 of /workspace/repo>/fix-login/`, with branch `worktree/fix-login/work`. Yukino returns the absolute worktree path to the caller. Git's own worktree metadata remains in the repository's Git directory; `git worktree list` shows the registered paths.

Global configuration, prompts, agent definitions, and installed skills are shared directly with the worktree. Standard project `.agents` resources are copied into it; direct skill links are materialized so they keep resolving inside the worktree. No project `.yukino` settings are copied. `EnterWorktree` accepts an optional `slug` (randomly generated when omitted) and switches the agent's working directory into the worktree. `ExitWorktree` operates on that agent's active session with `{ action: "keep" | "remove", discard_changes?: boolean }` and restores the original working directory. `keep` preserves the directory and branch; `remove` deletes both, using the runtime's recorded repository, branch, Git identity and initial HEAD. Removal refuses changed files, new commits, or unverifiable state unless the user confirms discarding work and `discard_changes` is true. With no active session, exit is a no-op. Existing trees from another runtime are never adopted. Project identity for resume, memory, and permissions stays anchored to the original project; starting a separate session directly in a worktree uses that directory's own project namespace.

Project `.yukino/workflows/` contains named workflow scripts. Configuration and runtime state use the global storage paths above.

Session lists order by the last persisted real user input on the active tree path, excluding tool results and internal reminders. Read-only transcript loads do not refresh modification time, and resume does not renew an expiry deadline: sessions are not automatically deleted for inactivity. Branch navigation changes the active path and its ordering time without deleting the departed branch. `/rewind` file restoration is a separate confirmed action, not destructive transcript truncation. `Session.listAllSessions()` returns globally ordered sessions with their canonical `cwd` and `projectKey`, using the activity log project registry. Projects without recoverable directory metadata are discovered when their known cwd is registered; older messages without user-input provenance have no last-user-message time.

## Project trust and session trees

Project preferences live in `.yukino/config.yaml`; prompts, skills, MCP and workflows retain their dedicated directories/files. Startup first discovers a bounded manifest, then applies trusted preferences. Invocation settings win over trusted project preferences, user configuration and defaults. User deny rules, mandatory sandbox policy and credential storage are not project preferences. New endpoints do not inherit global provider/MCP secrets.

Node and Go use the same canonical JSON representation for project trust. Reordering configuration keys preserves approval. Changing executable resources or sampling settings requires a new review.

Trust can be granted once or persisted for the exact canonical path and manifest, denied or revoked. Without an interaction callback, untrusted executable resources are skipped. `--trust-project` authorizes only the current invocation; `--no-project-resources` disables them. Trust is not an OS sandbox: an explicitly loaded Node extension, hook or MCP executable has its host privileges.

Session storage is a versioned append-only tree with stable entry/parent IDs and an active leaf. `/tree` selects a branch without deleting the departed path. Selecting a user message returns to its parent and refills that input; tool batches stay paired. `/tree --summary [description]` explicitly requests a paid, cancellable summary of only the departed divergent path. Files are not restored by navigation: `/rewind` file restoration remains a separate confirmed action.

Resuming a session restores the saved tools whose schemas and sources still match the current workspace. Changing the model or reasoning level keeps that restriction. Temporary filters used during a turn do not change the saved tool list. To choose a different tool set, start a new session or specify `--tools` or `--exclude-tools` explicitly.

Inside `/resume`, `Ctrl+R` renames the focused session and `Ctrl+D` opens deletion confirmation (`Y` confirms; `N`/Escape cancels). The active session cannot be deleted, and leased sessions retain the maintenance service's protection. `Ctrl+S` cycles recent activity / modified time / name sorting, including during search; `Ctrl+A` toggles this project / all projects, `Ctrl+N` toggles named sessions, `Ctrl+P` toggles paths, and `Ctrl+X` includes archived sessions. `Ctrl+K` shows the available controls. Rename preserves tags and archive state. In `/tree`, `Ctrl+F` cycles all / no-tools / user-only / labeled-only, `Ctrl+L` shows labels plus the active branch, arrows fold individual branches, and `Ctrl+E` / `Ctrl+O` fold / unfold all. The no-tools view retains assistant explanations alongside tool calls while hiding results, tool-only calls and bookkeeping; user-only excludes user shell executions. The terminal and browser cap indentation so deep branch titles stay readable. An ellipsis before a branch marker indicates extra depth. Filters change the display and navigation preserves complete tool batches.

Compaction and branch summary payloads include structured `details: { readFiles, modifiedFiles }`. Successful ReadFile, WriteFile, EditFile and ApplyPatch operations declare normalized absolute paths; moves include both source and destination, and patch failures retain paths already committed. Modified files take precedence over read files. The sets accumulate across summaries and appear deterministically in model-visible context; branch summary details remain separate from the model's prose limit. CodeMode preserves nested declarations even when a later script step fails, output exceeds its bridge limit, or recovery refuses to resume. Custom tools can declare completed operations through `structuredContent.fileOperations` using the same two arrays and absolute paths; undeclared Bash/custom-tool side effects and failed operations without declarations are not guessed from output text. Export/import preserves this metadata, including Windows paths on other hosts, `[workspace]` and `[local-path]` references in portable/redacted records. These are historical references, never execution paths or file restoration instructions.

`/name`, `/fork`, `/clone`, `/import`, `/export` and `/diagnostics` expose local session organization. Fork copies the path before a selected user message; clone copies the active path. Imports and copied control history never start old Goals, scripts, tools or processes. Old session/journal formats fail explicitly and are retained, not silently converted or erased.

JSONL exports can contain the active path or full tree and verified portable artifacts. HTML is self-contained and offline, with content escaped and scripts from messages never executed. Export and overwrite use the file permission pipeline; review redaction because arbitrary text can still contain secrets. Diagnostics omit transcript unless explicitly requested. This release provides local export only, not external sharing/upload.

## Session organization and maintenance

| Command                                                                                           | Behavior                                                                                                                                                                                                |
| ------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `/name <name>`, `/name suggest`                                                                   | Set a session name or preview and confirm a local suggestion from the first user prompt.                                                                                                                |
| `/tags [tag, ...]`, `/tags clear`                                                                 | Display, replace or clear session tags.                                                                                                                                                                 |
| `/tree [show] [query] [--summary [description]]`                                                  | Browse branches. `/tree go <entry-id> [--summary [description]]` navigates directly. `/tree label <entry-id> [label]` sets or removes a label. `/tree fold\|unfold <entry-id\|--all>` changes the view. |
| `/fork`, `/clone`                                                                                 | Start a new session from a selected user-message boundary or copy the active path.                                                                                                                      |
| `/import <file>`, `/export <file> [--html] [--all]`, `/diagnostics [file] [--include-transcript]` | Import JSONL, export the active branch or full tree, or show and optionally save local diagnostics.                                                                                                     |
| `/archive`, `/unarchive`                                                                          | Toggle archive status while preserving the session data.                                                                                                                                                |
| `/maintenance [preview\|cleanup\|delete] [JSON target]`                                           | Inspect cleanup candidates or confirm a plan for a specific session. The target accepts `id` and optional absolute `cwd`.                                                                               |
| `/warming [status\|stop\|resume]`                                                                 | Inspect, stop or resume cache warming. Use `/status` for session usage.                                                                                                                                 |

In the rewind dialog, choose **Code and conversation**, **Conversation only**, or **Code only**. File restoration operates on tracked changes from file tools, including ApplyPatch. Arbitrary writes by shell commands or external tools are outside that history.

In `/resume`, use plain search terms or `name:`, `tag:`, and `project:` filters. Maintenance plans are revision-bound and show owned paths, bytes, and references before confirmation. Live process leases protect active work. Cleanup respects shared artifact references and deletion requires switching away from the current session. Use [session trees](#project-trust-and-session-trees) for the distinction between history navigation and file restoration.

## Cache warming

Cache warming is off by default. To enable it, choose `idle` or `streaming` in a provider entry. Each refresh sends an additional request that the provider may bill. Yukino does not estimate costs before replaying a request.

```yaml
warming:
  mode: "off" # off | idle | streaming
  frequency_ms: 60000
  max_idle_ms: 300000
```

Set `cache.mode` to `short` or `long` only after confirming support for that window. Set `cache.capabilities.verified: true`, choose the matching `mapping` (`anthropic_ephemeral` or `openai_retention`), and provide `ttl_seconds` and `min_tokens` for the selected window. Warming also requires `replayable: true` and a client that supports replay.

Yukino checks the minimum prefix length, cache expiry and idle limit before replaying the latest confirmed request. It requests at most one output token, skips retries and never executes tools during a refresh. Foreground requests take priority. Pausing, reaching a budget limit, changing the model, branch, context or tool registry, revoking access or disposing of the session cancels warming.

## Stdio RPC

`yukino --rpc` is the local bidirectional JSONL interface. Stdout contains protocol messages only; logs/errors use stderr. It shares the session SDK, permissions, tree, queues and MCP/VM services. Frames, pending requests, output backlog and queue growth are bounded.

1. Start reading stdout immediately. Answer any `project_trust` interaction before waiting for the `initialized` event.
2. Wait for `initialized` before sending the requests below. An early `get_state` can return `initialized: false` while session creation is still in progress.
3. Send one request per line. Give each a distinct `commandId` and match responses by ID. Replies may arrive out of order with session events between them.
4. Keep stdin open until the required responses and run events arrive. Closing the pipe stops owned work, including initialization.

```jsonl
{"version":1,"type":"request","commandId":"list","command":"get_commands"}
{"version":1,"type":"request","commandId":"hello","command":"prompt","args":{"text":"Explain this project"}}
{"version":1,"type":"request","commandId":"state","command":"get_state","args":{}}
```

A prompt acknowledgement is not its completed run. Observe typed session events and `command_completed`/`command_failed`; `run_settled` differs from background task completion. Interaction messages bind permission, trust, questions, plan and OAuth replies to an interaction ID, session and deadline. Return them with `interaction_response`; stale or mismatched replies are rejected. `get_commands` lists supported controls, including model/thinking, session/tree/import/export, compaction, tasks, VM state and MCP resources/lifecycle. Abort scope and `clear_queue` are separate operations. EOF/signals/broken output stop owned work without granting new execution.

## Library Build

Install `@yukino.js/yukino` as a dependency of the host application. Import `createAgentSession` and the types `AgentSession` and `AgentSessionOptions` from the package root. The factory returns the session directly. Access its current manager through `session.sessionManager`. For a custom loop, import the modules you need. The [Go library](../../apps/yukino/README.md#go-library) exposes matching modules such as `/agent`, `/conversation`, `/llm`, `/tools` and `/rpc`. Public module paths have a single segment. Multiword names use kebab-case in TypeScript (`/file-history`) and underscores in Go (`/file_history`).

To verify the session lifecycle without credentials or network requests to a model, run the [mock client example](./examples/sdk.ts) from a checkout.

```sh
pnpm build:cli
node packages/yukino/examples/sdk.ts
```

### Stream a model response

Set `OPENAI_API_KEY` in the host environment and replace `your-model-id` with an available model. This example persists the conversation, limits model tools to file inspection and denies requests for additional approval.

```ts
import { createAgentSession } from "@yukino.js/yukino";
import { ProviderConfigSchema } from "@yukino.js/yukino/config";

const provider = ProviderConfigSchema.parse({
  name: "openai",
  protocol: "openai",
  base_url: "https://api.openai.com/v1",
  model: "your-model-id",
});

const session = await createAgentSession({
  cwd: process.cwd(),
  provider,
  persist: true,
  tools: ["ReadFile", "Glob", "Grep"],
  onPermissionRequest: async () => "deny",
});
const unsubscribe = session.subscribe((event) => {
  if (event.type === "stream_text") process.stdout.write(event.payload.text);
});
try {
  const result = await session.prompt("Explain the current project");
  console.log(result.status, result.usage);
  session.sessionManager.refresh();
} finally {
  unsubscribe();
  await session.dispose();
}
```

`provider` is an explicit `ProviderConfig` with protocol, endpoint and model. A custom `LLMClient` can replace it; [The SDK example](./examples/sdk.ts) demonstrates an offline mock through the published package entry. `persist: false` keeps conversation records in memory and cleans owned temporary artifacts. Importing the SDK neither requires a TTY nor installs process exit/crash handlers; it is a Node API, not a browser bundle.

### Queues and session lifetime

Use `session.getMessages()`, `PromptResult.messages` or RPC `get_messages` for replay. These snapshots and the in-memory session tree omit the runtime-injected prefix containing instructions, memory and skills. The model still receives that prefix. User input and other reminders stay in order, including literal text that looks like a reminder. The low-level `runtime.conv.getMessages()` includes the prefix.

`steer()` accepts the same `string | PromptInput` as `followUp()`, including image-only input (`text: ""` plus `attachments`). RPC `prompt`, `steer` and `follow_up` accept `attachments` content blocks as well. Receipts, queue inspection, cancellation and persisted messages retain attachments. Steering delivers after the current tool batch and before the next model call. In the TUI, paste an image or enter an `@image` reference while a run is active; queued-message recall returns its original reference to the editor.

`AgentSession` is a stable facade: `subscribe()` returns an unsubscribe function, and `newSession()`, `resume()`, `fork()`, `clone()` and `import()` publish `session_changed` without discarding subscriptions. `steer()` and `followUp()` return receipts with a completion promise; queue delivery supports `all` and `one-at-a-time`. Use `waitForIdle()` rather than treating one text delta or `turn_complete` as completion. Background tasks report their own states. `abort()` has explicit foreground/background/queue/all scopes; clearing queued input is separate. `dispose()` is idempotent and waits for owned work, but does not destroy injected clients, registries or unrelated borrowed MCP resources.

The session API also provides tree navigation and labels, metadata/naming, compaction, model/thinking controls, user Bash, Workflow/CodeMode state, and MCP lifecycle/resources/exposure. Missing permission, question, plan or project-trust callbacks never grant implicit permission. Model changes do not update global defaults; unknown model metadata does not inherit the previous model's cache capabilities.

The telemetry APIs `parseExporterTypes` and `createTelemetryRuntime` are available from `@yukino.js/yukino/telemetry`. Creating a telemetry runtime loads the optional provider dependencies on demand and rejects if they are unavailable. `initializeTelemetry` manages the shared runtime and falls back to a no-op runtime when initialization fails.

### Package entry points and workers

The [package manifest](./package.json) defines the public imports. The [build configuration](./tsup.config.ts) produces these entry points and the chunks they depend on.

| Entry                       | Output                | Purpose                                     |
| --------------------------- | --------------------- | ------------------------------------------- |
| `yukino`                    | `dist/main.js`        | CLI with the Remote UI in `dist/browser/`   |
| `@yukino.js/yukino`         | `dist/lib/index.js`   | Managed sessions, errors, types and version |
| `@yukino.js/yukino/config`  | `dist/lib/config.js`  | Provider and preference schemas             |
| `@yukino.js/yukino/llm`     | `dist/lib/llm.js`     | Provider clients and stream events          |
| `@yukino.js/yukino/tools`   | `dist/lib/tools.js`   | Tool contracts, registry and built-ins      |
| `@yukino.js/yukino/session` | `dist/lib/session.js` | Session manager and transcript records      |
| `@yukino.js/yukino/rpc`     | `dist/lib/rpc.js`     | RPC types, schemas and constants            |

Import chat display helpers from `@yukino.js/yukino/utils`. Use `displayMessage(text)` for a transcript or branch preview, `withoutInternalBlocks(text)` for streaming text, and `hasMessageText(text)` to check a draft for visible characters. Keep the original message in session history and model input.

The library entries include TypeScript declarations. Both `dist/` and `dist/lib/` contain `image-worker.js`, `grep-worker.js`, `bash-worker.js`, `code-mode-worker.js` and `sandbox-worker.js`. Keep the complete output tree when packaging Yukino.

Image jobs run through a serial queue. The 120-second deadline starts when a job begins and covers worker startup and every encoding attempt. Each sharp operation receives the remaining time rounded up to whole seconds. The caller receives a timeout at the deadline, even if native cleanup is still running. One worker can finish cleanup alongside the next job. Pass an `AbortSignal` to `processImage(request, signal)` or `processScreenshot(bytes, options, signal)` to cancel queued or active work. The worker receives a copy of the input, so the caller retains its buffer.

Both builds leave `sharp` external. Deploy the package with its production dependencies, including `@img/sharp-wasm32`, its dependencies and the platform-specific `@img` packages with their shared libraries. Keep the worker beside its entry chunks when repackaging. Run the [image installation check](#verify-an-image-installation) against the deployed tree. A version check alone does not load the image worker.

The library entry is terminal-independent by contract: it must never reach `src/ui/**` or a ui-only dependency, so a host without a TTY (a server, an editor extension, a test harness) can import it. `pnpm build` enforces that contract:

- **ui-only dependency ban** — the `ban-ui-only-deps` plugin in `tsup.config.ts` fails the build when a bundle-reachable module imports one of the ui-only packages (`ink`, `react`, `chalk`, `ansi-escapes`, …) or a path inside `src/ui`. The list is declared once in `tsup.config.ts` and re-derived from the actual import sites by `tests/build-guards.test.ts`, which fails if the two drift apart.
- **`react` is banned, `react-dom` never appears** — the library entries exclude `src/ui/**`, so `react` is reached exclusively from the terminal layer; `react-dom` is imported only by the standalone browser bundle (`src/remote/browser`, built separately via `pnpm build:browser`), which is not part of the library graph.
- **Ambiguous export scan** — once the bundle is written, the build runs the TypeScript ambiguous-export check (`TS2308`) over the library graph. A name exported by two `export *` sources is dropped by the bundler without any warning; the scan turns that into a build failure instead of a quietly smaller public API.

In a long-lived host, use `createAgentSession()` and its explicit lifecycle rather than process entry points. `recover` owns CLI crash logging and process exit; print/RPC runners own their stdio and signal handling. SDK import and session operations do not install those process-level handlers.

## SDK and RPC controls

The `@yukino.js/yukino` entry exposes the Node session API. The `@yukino.js/yukino/rpc` entry exports the protocol types, schemas, and constants for a stdio client. In `createAgentSession(options)`, supply a provider or a custom client, and optionally inject a registry, permission checker, MCP manager or session manager. `tools` accepts built-in names and custom `Tool` objects together. For example, `tools: ["ReadFile", echo]` exposes only those two tools, and `exclude` takes precedence. The host owns custom tools and disposes them after session shutdown. Import `Tool` from `/tools`, `LLMClient` from `/llm`, `PermissionChecker` from `/permissions` and `MCPManager` from `/mcp`. `trackFileChanges` enables tracked file edits and `onBeforeFileEdit` observes them. Wire `onPermissionRequest`, `onTrustRequest`, `askUser`, and `planApproval` for interactive decisions. Check [the SDK types](./src/sdk/types.ts) for options, event envelopes, and result types.

| Area                   | SDK operations                                                                                                                                                                                                                                                          | Stdio RPC commands                                                                                                                                                                                                           |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Runs and queues        | `prompt`, `steer`, `followUp`, `continueRun`, `waitForIdle`, `waitForBackground`, `abort`, `getQueue`, `getQueueModes`, `setQueueMode`, `clearQueue`                                                                                                                    | `prompt`, `steer`, `follow_up`, `abort`, `get_queue`, `get_queue_modes`, `set_queue_mode`, `clear_queue`                                                                                                                     |
| State and history      | `getStatus`, `getMessages`, `getEntries`, `getTree`, `listSessions`, `newSession`, `switchSession`, `resume`, `getMetadata`, `setMetadata`, `setName`, `navigate`, `setLabel`, `fork`, `clone`                                                                          | `get_state`, `get_messages`, `get_entries`, `get_tree`, `new_session`, `switch_session`, `resume_session`, `name_session`, `set_metadata`, `navigate`, `label`, `fork`, `clone`                                              |
| Import and export      | `import`, `importFile`, `importStream`, `export`, `exportFile`, `exportStream`, `diagnostics`                                                                                                                                                                           | `import_session`, `export_session`, `import_session_begin`, `export_session_begin`, `read_transfer_chunk`, `write_transfer_chunk`, `finish_transfer`, `cancel_transfer`, `diagnostics`                                       |
| Models and preferences | `getModel`, `setModel`, `getAvailableModels`, `cycleModel`, `getThinking`, `setThinking`, `cycleThinkingLevel`, `getSettings`, `setSettings`, `setAutoCompaction`, `setAutoRetry`, `getRetryState`, `abortRetry`                                                        | `get_model`, `set_model`, `get_available_models`, `cycle_model`, `get_thinking`, `set_thinking`, `cycle_thinking`, `get_settings`, `set_settings`, `set_auto_compaction`, `set_auto_retry`, `get_retry_state`, `abort_retry` |
| Runtime and tasks      | `compact`, `userBash`, `getTasks`, `stopTask`, `waitTask`, `getWorkflowState`, `runWorkflow`, `stopWorkflow`, `getCodeModeState`, `stopCodeMode`                                                                                                                        | `compact`, `bash`, `get_tasks`, `stop_task`, `get_workflows`, `stop_workflow`, `get_code_mode`, `stop_code_mode`                                                                                                             |
| Cache warming          | `getWarmingState`, `stopWarming`, `resumeWarming`                                                                                                                                                                                                                       | `get_warming_state`, `stop_warming`, `resume_warming`                                                                                                                                                                        |
| Project and MCP        | `getProjectSources`, `revokeProjectTrust`, `reloadResources`, `getMCPState`, `registerMCPServer`, `unregisterMCPServer`, `connectMCPServer`, `disconnectMCPServer`, `reloadMCPServer`, `loginMCP`, `logoutMCP`, `setMCPExposure`, `listMCPResources`, `readMCPResource` | `reload`, `get_mcp`, `mcp_register`, `mcp_unregister`, `mcp_connect`, `mcp_disconnect`, `mcp_login`, `mcp_logout`, `mcp_exposure`, `mcp_resources`, `mcp_templates`, `mcp_read`                                              |

Use `get_commands` to discover the installed RPC commands, and `interaction_response` for user decisions. The RPC abort scopes are `run`, `session`, and `task` (with `taskId`). For large session transfers, begin a transfer, read or write its chunks at the next byte offset, and finish it so the host can validate lengths and hashes. See the [RPC request schemas](./src/rpc/protocol.ts) and [SDK option and event types](./src/sdk/types.ts) for the precise payloads.

## Terminal Rendering Tests

`tests/helpers/virtual-terminal.ts` connects real Ink input/output streams to `@xterm/headless`. The Unicode 11 addon matches VS Code's default terminal width policy. Output bytes go directly to the emulator, and write callbacks complete after parsing; await `waitUntilRenderFlush()` for Ink renders or the fixture's `flush()` for direct writes before inspecting the buffer.

Run `pnpm --filter @yukino.js/yukino exec vitest run tests/ui-cursor.test.ts tests/ui-terminal-resize.test.ts tests/terminal-output.test.ts tests/ui-rendering.test.ts` to check terminal cells, CJK and emoji widths, combining characters, cursor placement, ANSI colors, fragmented UTF-8 output, native scrollback anchors, resize redraws, and table layouts. The Apple Terminal resize fixture preserves rows below the caret when shrinking height, matching its behavior rather than xterm's deletion of those rows. These tests exercise the primary screen without mouse capture. The emulator does not validate font rendering, pixel appearance, native selection, or OS clipboard behavior; those still need testing in the target terminal. Unicode width policies, especially for complex emoji sequences, can differ between terminals.

Runtime text measurement stays on `string-width`, which already uses `get-east-asian-width` and handles ANSI stripping and grapheme clusters. The xterm packages are development dependencies.

## Live resources, settings and shell preferences

`/reload` updates Yukino's existing resources in place. It disposes old project extensions and MCP ownership, checks changed executable resources for project trust, reloads local extension dependencies, rebuilds resource commands, and reports MCP connection errors. Session history, model selection, permission mode and queues remain attached to the current runtime; background work must finish first. If project initialization fails, project commands, skills and hooks are removed and safe user resources remain available. Custom keybindings, resource packages and fullscreen mode are separate capabilities.

### Session preferences

`/settings` shows effective values and their default/user/project/override source. Changes apply immediately to the session. Ctrl+S enables saving subsequent preference changes to the user configuration selected by `--config` (otherwise `~/.yukino/config.yaml`); provider credentials and unrelated YAML keys are preserved. Model/thinking choices use the existing session state. A project value can still take precedence in a new session; the active session keeps its explicit overrides. Showing thinking controls rendering without deleting model history. Tool presentation and inline declaration budgets change model visibility; allowlists, exclusions, MCP exposure, permissions and hooks continue to apply. Control tools that cannot execute inside CodeMode remain directly callable in `only` mode. Explicit user shell commands and host resource controls remain usable.

### Discovery and instruction order

Skills are discovered in user directories and `.agents/skills` from the nearest Git root down to the launch directory. Local names override ancestors; a nested repository or worktree `.git` file stops traversal. Without a repository, only the launch directory is scanned. Direct skill directory links (including pnpm-installed skills) are resolved and fingerprinted at their targets within the repository. Broken links, links outside the repository, and links nested inside a skill tree are skipped. Linked target trees follow Git: tracked directories are scanned fully and untracked directories only one level deep. `.agents` trees are always scanned, even when Git ignores them. Ancestor skills are included in project trust fingerprints; changed project skill bodies become available after an approved `/reload`. Skill installation keeps this trust policy. This does not add `disable-model-invocation`.

Instructions use the first readable file in each directory, in this order: `AGENTS.override.md`, `AGENTS.md`, `AGENTS.MD`. An empty override also suppresses that directory's other candidates. User instructions load first, followed by Git-root-to-current-directory instructions; a child override does not erase ancestor instructions. Directory-level `SYSTEM.md` overrides are not implemented.

### Shell selection and fallback

The Node Bash tool and `!`/`!!` search absolute PATH entries for Bash, then `sh`. Use POSIX syntax under `sh`. If neither can start, [just-bash](https://github.com/vercel-labs/just-bash) runs built-in commands, pipes and redirects. Once a shell starts, its result is final, including exits 126 and 127. Explicit shells, OS sandboxes and command hooks require a system shell.

The JavaScript fallback identifies itself in the output. It checks file permissions under the working directory and blocks symlinks, network access and host environment variables. It supports timeouts, cancellation and background tasks, buffering output until completion. External programs such as Git require a system shell. For `.tar.xz` archives, install the optional [node-liblzma addon](../../CONTRIBUTING.md#native-dependencies-and-cross-compilation).

`shell_path` and `shell_command_prefix` apply to the built-in Bash tool and `!`/`!!` in TUI, SDK, RPC and remote mode. A shell path is passed as one executable argument, including inside native sandboxes; on Windows use a Bash-compatible executable such as Git Bash, rather than PowerShell. The prefix and requested command form one shell process, so exported variables/functions are shared, the complete command participates in model/SDK permission checks and hooks, and cancellation terminates initialization too. PowerShell and custom shell tools retain their own configuration.

### Changing preferences from a host

The SDK exposes `getSettings()`, `setSettings(patch, {persist})`, `reloadResources()`, `getAvailableModels()`, `cycleModel(direction)`, `cycleThinkingLevel(direction)`, `setAutoCompaction(enabled)`, `setAutoRetry(enabled)` and `abortRetry()`. `configPath` selects a file for initial loading, reload and preference persistence. Available models are configured provider/model entries, with credentials omitted; this does not fetch a remote catalog. Retry cancellation returns whether a wait was pending and preserves queued inputs. Resource/settings mutations require an idle foreground session; automatic retry/compaction toggles and retry cancellation can operate during a run. Existing queue mode controls share these settings.

RPC equivalents are `get_settings`, `set_settings {values, persist?}`, `reload`, `get_available_models`, `cycle_model {direction?:1|-1}`, `cycle_thinking {direction?:1|-1}`, `set_auto_compaction {enabled}`, `set_auto_retry {enabled}` and `abort_retry`. In remote chat, `/settings` prints safe effective preferences and `/settings <JSON patch>` applies a session override; `/reload` and `/retry` use the same runtime services.

## Troubleshooting

| Symptom                                    | What to check                                                                                                                                                      |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| An automated run needs a login or approval | Configure the provider interactively first. Check `--config`, the selected provider and its credentials. Review the requested tool and policy before retrying.     |
| A project command is missing               | Check the launch directory, trust decision and `--no-project-resources`. Review changed files before `/reload`.                                                    |
| An MCP tool is missing                     | Inspect `/mcp`, server startup logs, name collisions and exposure settings. After fixing configuration, use `/mcp reload`.                                         |
| The phone cannot connect                   | Loopback on the phone points to the phone. Use a reachable [Remote address](#remote-mode-browser-and-mobile) and the newest complete invitation.                   |
| A previous turn needs revision             | Use `/tree` for a conversation branch. To restore tracked files too, inspect the checkpoint in `/rewind`. Check Git separately for changes outside the checkpoint. |
| A workflow appears stuck                   | Use `/workflows list` to find the run ID. `TaskOutput` expects the background task ID. [Check the journal](#workflows) before resuming.                            |
