# Yukino for Go

Run Yukino as a native executable or embed a managed session in Go. The CLI supports terminal and print sessions, Remote for browsers and phones, JSONL RPC and a loopback A2A server. The [Android ARM64 client](../../packages/mobile/README.md#work-locally-on-android) also runs this host on the device.

[Install](#install-the-go-cli) · [Build](#build-the-go-cli) · [First run](#first-run) · [Node differences](#differences-from-the-node-harness) · [Commands](#slash-commands) · [Configuration](#configuration) · [Go SDK](#go-sdk) · [Go library](#go-library) · [Tests](#testing)

## Install the Go CLI

Use Go 1.27.3 or newer. The released module includes the browser assets.

```sh
go install github.com/hangtiancheng/yukino-code/apps/yukino/cmd/yukino@latest
yukino --version
```

If your shell cannot find `yukino`, run `go env GOBIN` and add that directory to `PATH`. When it is empty, use the `bin` directory under `go env GOPATH`. Both the Node and Go CLIs use the executable name `yukino`. Run the same `go install` command to update, or replace `@latest` with a release version such as `@v0.0.31`.

Maintainers can follow the [Go release procedure](../../CONTRIBUTING.md#publish-the-go-module).

## Build the Go CLI

The repository includes the browser bundle and [release version](LATEST). With Go 1.27.3+ and Make, build from the repository root.

```sh
make -C apps/yukino build
./apps/yukino/dist/yukino --version
./apps/yukino/dist/yukino --help
```

After changing the browser, [install workspace dependencies](../../CONTRIBUTING.md#set-up-a-checkout) and run `pnpm sync:browser` before rebuilding. Make runs this step automatically if the browser entry is missing. Use `pnpm sync:go` for version and contract changes.

| Command from the repository root        | Result                                                                                              |
| --------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `make -C apps/yukino help`              | List all targets and platform names                                                                 |
| `pnpm build:go`                         | Same native CLI as `make -C apps/yukino build`                                                      |
| `pnpm dev:go`                           | Rebuild and restart the [Remote server](../../CONTRIBUTING.md#reload-the-go-remote-server) on edits |
| `make -C apps/yukino build-linux-arm64` | Write `apps/yukino/dist/linux-arm64/yukino`                                                         |
| `make -C apps/yukino build-all`         | Build for Darwin, Linux and Windows on amd64 and arm64                                              |

Individual targets use `build-<GOOS>-<GOARCH>`, for example `build-windows-amd64` writes `dist/windows-amd64/yukino.exe`. Override `BUILD_DIR` to change the output directory. The Makefile inherits `CGO_ENABLED`, `CC` and `CXX`. Check `go env GOOS GOARCH CGO_ENABLED CC CXX` and follow the [cross-compilation guide](../../CONTRIBUTING.md#native-dependencies-and-cross-compilation) for target-specific compilers.

With Nix flakes enabled, run `nix build .#yukino-go` or `nix run .#yukino-go -- --help` from the repository root. The [Nix build](../../nix/README.md) embeds the shared browser client automatically.

### First run

The commands above verify the executable without a model account. Start a session with `yukino --cwd /absolute/path/to/project`. For a source build, use `./apps/yukino/dist/yukino` from the repository root.

1. Review project resources and grant trust once, persist it for the current declarations, or skip those resources. You can also start with `--no-project-resources`.
2. Configure an Anthropic Messages, OpenAI Responses or OpenAI-compatible Chat Completions endpoint. The login form opens when no provider is available.
3. Try `/plan Find where the application reads environment variables and propose a focused test`. Review the plan and the requested changes. Use `/settings` to inspect session preferences.
4. Use `yukino --cwd /absolute/path/to/project --continue` to resume the same project. Use `/tree` to explore alternative branches and `/rewind` to review checkpoint restoration.

## Usage

| Choose                                    | When you need                                                    |
| ----------------------------------------- | ---------------------------------------------------------------- |
| [Terminal](#interactive-ui-mode)          | Interactive planning, edits and approvals                        |
| [Print](#print-mode-non-interactive)      | A single prompt with text or JSONL output                        |
| [Remote](#remote-mode-browser-and-mobile) | A browser or phone connected to the host workspace               |
| [RPC](#stdio-rpc)                         | A long-lived child process with events and interaction responses |
| [A2A](#a2a-mode-agent2agent-server)       | A loopback Agent2Agent server                                    |

Run `yukino --help` (or `-h`) for a summary of all command-line options; type `/help` inside a session for the list of slash commands.

### Interactive UI Mode

When a project requests trust, the terminal shows its path, a count of each resource type and three choices. Use ↑ and ↓ with Enter, or press 1 for this run, 2 to trust until the execution fingerprint changes, or 3 to skip project resources. Esc skips them. Use `--trust-project` to approve the current project for this invocation or `--no-project-resources` to disable project resources.

Node and Go use the same canonical JSON representation for project trust. Reordering configuration keys preserves approval. Changing executable resources or sampling settings requires a new review.

```bash
yukino
yukino --resume              # open the session picker at startup
yukino --resume SESSION_ID   # restore a specific session at startup
yukino --continue            # continue the most recent session in this directory
yukino --cwd ./project --permission-mode plan
yukino --yolo
```

The terminal starts with the provider recorded as `default_provider` in `~/.yukino/config.yaml` (the one last selected via `/provider` or `/login`; the first provider by default). Use `/provider` to switch providers at runtime. When no provider is configured, the login form opens automatically.

Use `/login` to configure and activate a provider from the UI. Name, protocol, base URL, API key, and model are required in the form. Use ↑↓ or Tab to move between fields, ←→ to select protocol or cycle the thinking level, Enter to save, and Esc to cancel. Changing the protocol keeps the thinking level; levels the new protocol cannot support display clamped to the nearest available level.

The form saves to `~/.yukino/config.yaml`, retaining existing providers and other settings. `base_url` is the provider identity: saving a provider whose `base_url` already exists replaces that entry in place instead of adding another one, and names may repeat freely. Context window accepts integers from 1000 to 10000000; max output accepts integers from 1 to 1000000 and must not exceed the context window. Leave optional fields empty to use the provider defaults.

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
yukino -- "--flag-like prompt text"
git diff --cached | yukino -p "Review the staged changes" --stdin --no-tools --no-project-resources --no-persist
yukino --cwd ./project --continue -p "summarize progress"
```

Print mode accepts a positional prompt or `-p <prompt>`. Use `-p -` to read stdin, `--stdin` to append it, and repeated `--attachment <path>` options for local files. Select a provider and model with `--provider` and `--model`. Use `--tools`, `--exclude-tools` or `--no-tools` to limit tool access.

The terminal and Remote CLI accept `--tools`, `--exclude-tools`, `--no-tools`, `--system-prompt`, `--system-prompt-file`, `--append-system-prompt-file` and `--name`. With `--no-persist`, these two hosts use an isolated in-memory database for the invocation. Existing SQLite history, credentials and trust grants are unavailable in this mode. Configuration files, tool output and diagnostics may still be written.

Print mode honors the configured permission mode and `--permission-mode`. An action requiring interactive approval is denied and the command exits with a failure. Use `--name <name>` to label a session. Use `--trust-project` to enable project MCP servers, instructions and workflows, or `--no-project-resources` to skip project resources. With `--no-persist`, the main conversation, input history, goals, Workflow runs and private checklist stay in memory. Tools, secondary runtimes and diagnostics can still write files or state.

The default output is text. With `--output-format stream-json`, each event includes a sequence number, session ID, run ID, source, type and payload. A final `result` line reports completion status, tool calls and usage. SIGINT and SIGTERM cancel owned background tasks and retain exit codes 130 and 143.

### Stdio RPC

Run the CLI as a child process. Send one JSON request per line on stdin and read newline-delimited messages from stdout. The server emits an `initialized` event with the session ID and working directory.

```sh
yukino --rpc --cwd ./project
yukino --rpc --session SESSION_ID
yukino --rpc --continue
```

Read stdout immediately. After handling any startup interaction and receiving `initialized`, send each request as a single line. This example discovers the available commands and requests the session state.

```jsonl
{"version":1,"type":"request","commandId":"list","command":"get_commands"}
{"version":1,"type":"request","commandId":"state","command":"get_state","args":{}}
```

A `project_trust` interaction can arrive before the `initialized` event. Respond with `once`, `persistent` or `deny` using the supplied `sessionId` and `interactionId`. Each interaction accepts one valid answer.

Match responses by `commandId`. Replies can arrive in either order. Keep stdin open until all expected responses arrive. Continue reading events after a prompt is acknowledged. Reply to interaction requests with `interaction_response` before they expire. To resume, supply `--session <id>`, `--resume <id>` or `--continue`. Bare `--resume` requires the terminal picker. Send prompts through the protocol because RPC owns stdin. See the [request and response definitions](rpc/protocol.go).

### Differences from the Node harness

| Capability                         | Go harness                                                                                                          | TypeScript harness on Node.js                                                                                                     |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| ACP                                | No ACP transport. Use stdio RPC for local automation.                                                               | ACP v1 over stdio (`--acp`) or WebSocket (`--acp-ws`).                                                                            |
| Built-in Grep                      | Searches in Go without ripgrep or a JavaScript runtime.                                                             | Tries bundled ripgrep, system `rg`, then the bundled `just-bash` implementation of `rg`.                                          |
| Bash tool and `!` commands on Unix | Uses Bash, then system `sh`. If neither is available, execution fails. This also applies to local Android sessions. | Tries Bash, system `sh`, then [`just-bash`](../../CONTRIBUTING.md#node-shell-fallback) for workspace files and built-in commands. |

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

| In the browser        | Controls                                                                                                                                     |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| Follow a run          | Inspect streamed text, reasoning, live tool output, TODO progress and context usage. Review questions, permissions and plans as they arrive. |
| Change direction      | Send steering input or queue a follow-up. Esc cancels a turn. Ctrl+B moves a foreground shell to the background.                             |
| Inspect parallel work | Open the Agents panel for subagents, tasks and teammates. Completions and notifications can wake an idle server.                             |
| Compose a request     | Use ↑ and ↓ for history, `@file` for completion, `!` or `!!` for commands, and `/review` or a forked skill for focused work.                 |
| Manage the session    | Use `/resume`, `/rewind`, `/worktree`, `/sandbox` or `/mcp reload`. **`/quit` shuts down the server.**                                       |
| Adjust preferences    | Switch themes or use `/login`, `/provider`, `/model` and `/thinking`.                                                                        |

When resuming a saved session, Remote checks the provider endpoint and restores the model, thinking level and matching tool declarations. Explicit provider or tool options take precedence. Cross-project resume in Remote requires confirmation to copy into the current project. The original session stays in its own project.

Remote mode also hosts [MCP Apps](https://modelcontextprotocol.io/extensions/apps/build). Tools that declare `_meta.ui.resourceUri`, including yukino-mcp's `create_app`, display their UI below the tool card in a sandboxed iframe. The host forwards the tool input and full result (including `structuredContent` and UI-only `_meta`), applies the resource's CSP domains, and synchronizes theme and content height. Apps can load their declared `ui://` view and read ordinary resources on their originating MCP server through `McpReadResource`. A model-only tool can open a view without letting the App invoke that tool. Resource reads and app-visible tool calls use Yukino's permissions and pre-tool hooks. Open links and text messages back to the agent are supported. Apps are restored after browser refresh while the remote session remains active; clearing the transcript removes them. Saved-session resume does not restore App views.

### A2A Mode (Agent2Agent Server)

```bash
yukino --a2a                 # A2A server, listens on 127.0.0.1:18890
yukino --a2a 9000            # custom loopback port (host:port also works)
```

Serves Yukino as an Agent2Agent (`a2a-go`) agent so other agents and orchestrators can call it. The agent card is at `/.well-known/agent-card.json`; JSON-RPC is served at `POST /` and HTTP+JSON/REST under `/v1/...`. Only A2A 1.0 is supported. Send `A2A-Version: 1.0` on every protocol request. JSON-RPC uses names such as `SendMessage`, `SendStreamingMessage`, `GetTask`, and `ListTasks`. The server only binds loopback addresses.

Each context maps to one Yukino session. Assistant text streams as artifact updates with one stable artifact ID per assistant turn; the final update replaces its deltas with the complete text. Completed tasks expose the full final reply in `status.message` and in the corresponding artifact. History contains complete assistant messages, rather than individual tokens. Thinking and tool events appear only in streaming status-update `metadata.yukino`, using the `yukino` discriminator (`thinking`, `tool-call`, `tool-result`).

`SendMessage.configuration.historyLength`, `GetTask.historyLength`, and `ListTasks.historyLength` default to 10 recent messages. REST uses the same field on send and the `historyLength` query parameter on task queries. Set it to 0 to omit history; `status.message` and artifacts still carry the answer. Request a larger value to retrieve more history. The JSON request-body limit is 100 KiB; oversized requests return a structured HTTP 413 error.

#### Yukino A2A permissions v1

The agent card declares the permission handshake as an extension, including the supported decisions. The server applies its local `permission_mode` configuration and project permission rules. Client metadata cannot elevate that policy. `default` asks before edits and commands; `acceptEdits` permits edits while commands remain subject to approval; `bypassPermissions` permits operations subject to explicit rules.

Tool permission requests surface as `TASK_STATE_INPUT_REQUIRED` status updates. `status.message.parts` contains data parts with `{ yukino: "permission-request", permissionId, toolCallId, toolName, reason, args, source? }`. `source`, when present, contains `agentName` and `cwd`; `reason` contains only the approval reason. Send a data part `{ yukino: "permission-response", permissionId, decision: "allow" | "deny" | "allowAlways" }` on the same task and context. `allowAlways` persists matching project rules for future calls, while explicit denials still apply. Answer one pending permission per message; when several tools await approval, the server re-emits the remaining requests after each decision.

### Slash Commands

Use `/help` to list commands in your active session. Trusted resources can add more commands.

| Command                      | Description                                                                                                                                                                                 |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `/login`                     | Configure, save, and activate an LLM provider                                                                                                                                               |
| `/provider`                  | Switch the active provider                                                                                                                                                                  |
| `/model [model]`             | Switch the model of the current provider; without an argument, open the model picker                                                                                                        |
| `/help [command]`            | Show available commands, or details for a single command                                                                                                                                    |
| `/settings`                  | Filter settings by name or value. Use ← and → to change a value. Ctrl+S switches between session and global save scope.                                                                     |
| `/retry [action]`            | Show retry status, turn automatic retries on or off, or abort the pending retry.                                                                                                            |
| `/warming [action]`          | Inspect, stop or resume [cache warming](../../packages/yukino/README.md#cache-warming).                                                                                                     |
| `/reload`                    | Reload project settings, prompts, skills, hooks and MCP servers. Changes to executable declarations require a new trust decision.                                                           |
| `/tree`                      | Navigate the session tree.                                                                                                                                                                  |
| `/mcp login <server>`        | Sign in to an MCP server with OAuth.                                                                                                                                                        |
| `/mcp logout <server>`       | Remove the saved credentials for an MCP server.                                                                                                                                             |
| `/status`                    | Show current session status (mode, model, provider, tokens, tools, sandbox, memories, skills, MCP, session, directory)                                                                      |
| `/session`                   | Confirm the session is active; use /resume to list past sessions                                                                                                                            |
| `/memory`                    | List stored memories                                                                                                                                                                        |
| `/memory clear`              | Clear all memories                                                                                                                                                                          |
| `/skills`                    | List available skills                                                                                                                                                                       |
| `/skills reload`             | Hot-reload skills from disk                                                                                                                                                                 |
| `/skill <name> [args]`       | Run a skill by name (shorthand for `/<name> [args]`; `/skill reload` routes to `/skills reload`)                                                                                            |
| `/plan [task]`               | Run the built-in read-only plan agent synchronously with the main conversation context                                                                                                      |
| `/goal [args]`               | Set or view a persistent goal; pause, resume, replace, complete, clear, or continue after the turn limit                                                                                    |
| `/compact`                   | Force conversation compaction                                                                                                                                                               |
| `/clear`                     | Reset the session and clear the terminal                                                                                                                                                    |
| `/name <name>`               | Set the session name                                                                                                                                                                        |
| `/tags [list]`               | Show tags, set a comma-separated list or clear them with `/tags clear`                                                                                                                      |
| `/archive, /unarchive`       | Change archive status while retaining the transcript                                                                                                                                        |
| `/resume [id]`               | Restore a session or filter the current project with `name:`, `tag:` and `--archived`                                                                                                       |
| `/rewind`                    | Open checkpoint rewind dialog                                                                                                                                                               |
| `/sandbox [mode]`            | Configure sandbox (auto=on+auto, manual=on+manual, off)                                                                                                                                     |
| `/ultra-code <task>`         | Ask the main agent to create and execute a multi-agent workflow for the task                                                                                                                |
| `/workflows`                 | Open the terminal workflow monitor; in other hosts, list workflow runs                                                                                                                      |
| `/workflows list`            | List workflow run IDs, names, statuses, agent counts, and task IDs                                                                                                                          |
| `/workflows <run_id>`        | Show a workflow run's status, result, or error                                                                                                                                              |
| `/workflows stop <run_id>`   | Stop a running workflow and cancel its agents                                                                                                                                               |
| `/workflows resume <run_id>` | Resume a saved workflow using its script, JSON arguments, and journal                                                                                                                       |
| `/worktree`                  | List git worktrees                                                                                                                                                                          |
| `/mcp [status [server]]`     | Show server state, configuration source, tool count and available commands                                                                                                                  |
| `/mcp connect / disconnect`  | Connect or disconnect a selected server                                                                                                                                                     |
| `/mcp resources / templates` | Browse resources or enter template parameters and confirm the URI                                                                                                                           |
| `/mcp read [server] <uri>`   | Read a resource by URI                                                                                                                                                                      |
| `/mcp exposure`              | Confirm a server default or individual tool rule for this session                                                                                                                           |
| `/mcp reload`                | Re-read MCP config; disconnect every server and reconnect the freshly read list                                                                                                             |
| `/thinking [level]`          | Without an argument, open a picker of the supported thinking levels; with one, set the level (off, minimal, low, medium, high, xhigh, max). The setting persists to `~/.yukino/config.yaml` |
| `/review [PR or URL]`        | Review a pull request in a foreground subagent; without arguments, list open PRs                                                                                                            |
| `/quit`                      | Exit the application                                                                                                                                                                        |

`/ultra-code` gives the main agent workflow orchestration instructions. The agent scopes the task, writes a JavaScript workflow, and invokes the `Workflow` tool. Agents run in the background with a default concurrency of 3; their final result returns through a task notification.

```text
/ultra-code Review the current changes for correctness, security, and test coverage; verify the findings and summarize.
/workflows
/workflows list
/workflows <run_id>
/workflows stop <run_id>
/workflows resume <run_id>
```

Replace `<run_id>` with the `run_id` returned by `Workflow` or listed by `/workflows list`. These commands use workflow run IDs; `TaskOutput` and `TaskStop` use the separate `task_id`. Resume reuses matching completed calls and stops if an agent started without a recorded outcome.

In the terminal monitor, Tab/Shift+Tab switches runs, ↑/↓ selects agents, x stops the selected agent, K stops the whole workflow, r resumes a finished run, and Esc/q closes the monitor. Stopping work requires confirmation in the monitor. See [Workflows](#workflows) for script primitives, named workflows, and persistence details.

### User Bash Commands

On POSIX systems, the Bash tool and command hooks prefer Bash and fall back to `sh` when Bash is unavailable. Commands run once. Bash-specific syntax may fail under `sh`.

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

Terminal and browser UI share Catppuccin Mocha (dark) and Latte (light) palettes. Named foundation colors feed shared semantic tokens for both interfaces. Teal identifies focus and progress, blue and mauve separate user and system messages, and tool cards use blue while running, green on success, and red on failure. Stopped terminal tool cards use yellow. Tinted surfaces and readable foreground shades are derived from the same palette. Messages, tool cards, Markdown, and dialogs retain generous spacing, with layouts adapting to smaller terminals and screens.

The terminal uses native scrollback. Scroll with the mouse wheel or trackpad, drag to select, and use the terminal's copy/paste shortcuts. The input and footer scroll out of view while reading history; new-output following and scrollback retention depend on the terminal. Up/Down navigates completion menus, visual input rows, and prompt history. Home/End and Ctrl+A/E move within the input line; PageUp/PageDown use the terminal's bindings.

Completed messages stay in scrollback when the terminal resizes; live text, tools, input, and status use the current dimensions. Markdown tables wrap cells and fall back to raw Markdown when a grid cannot fit. Ctrl+O rebuilds the transcript with expanded or collapsed details; clear, resume, and rewind also rebuild it, clearing the prior screen and scrollback.

Pastes longer than 10 lines or 1,000 characters collapse to `[paste #1 +124 lines]` or `[paste #1 1234 chars]`. Clipboard images appear as `[Image #1]`. Arrow keys move across each placeholder as a unit, and Backspace/Delete remove it as a unit. Placeholders survive dialog switches; submitting restores the full text and image attachments.

Pasting an image saves it as a PNG under `~/.yukino/sessions/artifacts/<session-id>/file-history/`. Its placeholder expands to a cwd-relative `@` reference on submit and loads as an inline image block. Linux requires `wl-clipboard` (Wayland) or `xclip` (X11).

## Features

### Core Capabilities

| Need                   | Go host behavior                                                                                                                                                      |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Review work locally    | The terminal streams replies and tool completions. The transcript keeps calls in their original order.                                                                |
| Automate a review      | [Print](#print-mode-non-interactive) runs a single prompt. [RPC](#stdio-rpc) keeps a session alive for multiple commands and approvals.                               |
| Run more than one task | [Workers](#worker-lifecycle) delegate work. [Workflows](#workflows) journal agent calls for replay. [Goals](#persistent-goals) keep an objective active across turns. |
| Control execution      | [Runtime preferences](#runtime-preferences) select a permission mode. Optional command isolation uses bubblewrap on Linux or Seatbelt on macOS.                       |
| Connect services       | [MCP resources](#mcp-resources) extend the host. The [Go MCP server](../mcp/README.md) is a separate executable.                                                      |

The [shared tool catalog](../../packages/yukino/README.md#built-in-tool-reference) groups tools by purpose. Go supports concurrent reads, validated batched edits and home-relative paths in file, search and permission checks.

- Grep runs in Go without an external ripgrep binary. The [Node host](../../packages/yukino/README.md#core-capabilities) can also search without ripgrep using its JavaScript worker.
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

`ApplyPatch` accepts a unified diff in `patch`. The Go library [go-gitdiff](https://github.com/bluekeyes/go-gitdiff) parses and applies the text hunks. [go-diff](https://github.com/sergi/go-diff) compares the original and updated text to generate previews and line counts for both `ApplyPatch` and `EditFile`. Use `/dev/null` for additions and deletions. Different source and destination names move a file. Read every existing source and overwritten destination first. Yukino validates the full batch before writing, preserves CRLF and checks the numbered hunks against the source. Each write is atomic. If a later operation fails, the result lists completed changes.

### Conversation and Memory

The session tree keeps branch depth separate from the label text. Each terminal or browser renders indentation for its own viewport. A branch summary carries the file paths declared by tools on the abandoned branch. Compaction preserves these paths across subsequent summaries. A file that was both read and changed appears only under modified files.

- SQLite session trees with persistent branches and resumable conversations
- Session-local persistent goals with automatic continuation, explicit pause/resume, token budgets, and completion/blocker audits
- Automatic context compaction when conversations approach the model's context window
- Long-term memory extraction and recall across sessions (disable with `enable_memory: false` in `~/.yukino/config.yaml`)
- Instruction files for persistent guidance: user-global `~/.yukino/AGENTS.md`, plus `AGENTS.md` in every directory from the git root down to the working directory; instruction files are read literally

### Skills and Commands

While an agent runs, submit a prompt command to steer the next turn. An inline skill activates when the agent consumes the input. Removing a queued skill before delivery leaves it inactive. If initialization fails, keep your draft and run `/mcp reload` to retry after correcting configuration.

- Skill catalog loading from `~/.agents/skills/`, `~/.yukino/skills/`, and project `.agents/skills/`, in increasing priority
- Hot-reload support for skills edited on disk
- Recursive discovery of grouped skills, with cycle protection and discovery stopping at each declared skill root
- Inline and fork execution modes for skills
- Slash command system with built-in commands and global prompt templates from `~/.yukino/prompts/`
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

The Go host uses Go image decoders and encoders. This also applies to the Android ARM64 executable. Browser and mobile clients send their uploads to the active host. The Go binary handles image processing independently of Node.js, including on Linux systems where the Node host falls back from native sharp to WebAssembly.

- File attachments accept PNG, JPEG, GIF and WebP signatures and a maximum file size of 50 MiB. Clipboard PNG storage has a 32 MiB limit.
- Attachments up to 3.75 MiB retain the original bytes, including metadata. This keeps base64 within 5 MiB. Larger attachments enter the serialized image queue, where decoding checks the 100-million-pixel limit before allocating the full bitmap.
- Conversion produces a still image with a longest edge of at most 2,000 pixels. Animated WebP conversion places the first frame at its original offset on a transparent canvas. PNG and GIF try PNG first. JPEG output uses descending qualities of 80, 60, 40 and 20, with at most three progressively smaller sizes.
- ComputerUse first attempts a PNG at the display size or requested crop. Zoom coordinates map to the original capture. The result includes the full screen dimensions for subsequent actions.
- Canceling the context releases a queued or active caller. The 120-second deadline covers the running job. The worker checks cancellation between decoding, resizing and each encoding attempt, and while writing encoded bytes. It holds its queue slot until it stops. A conversion failure never forwards the original oversized image to the provider.

The [Node image guide](../../packages/yukino/README.md#images-and-screenshots) describes the shared behavior. Compare dimensions, MIME type, byte budget and cancellation across implementations. Encoded bytes can differ between codecs.

## Configuration

Yukino reads `~/.yukino/config.yaml` by default. Use `--config <path>` in the terminal, print, RPC or browser mode to select another file. Project resources are applied after the trust decision. The `default_provider` index starts at zero. Use `--provider <name>` to select a provider for one invocation.

The terminal and browser offer a login form when no provider is configured. Configure a provider before using print, RPC or A2A mode. The examples below read `ANTHROPIC_API_KEY` or `OPENAI_API_KEY` from the environment. Replace the example model and endpoint with those of your provider.

Use snake_case keys in YAML. Unknown top-level keys and sandbox options are rejected. Set `shell_path` to choose the Bash executable and `shell_command_prefix` to run initialization commands in the same shell before each command. Changing either setting in a project requires a new trust decision. Set `sandbox.enable_network` to `false` to disable networking while the sandbox is active.

### Providers and session defaults

```yaml
# default | acceptEdits | plan | bypassPermissions
permission_mode: default

# Model providers. At least one is required.
providers:
  - name: ds-anthropic # Display name
    # Wire protocol. Enum: anthropic | openai | openai-compat. Also selects the API key
    # environment fallback: anthropic → ANTHROPIC_API_KEY, openai / openai-compat → OPENAI_API_KEY.
    protocol: anthropic
    # API endpoint. The provider identity — duplicate base_url across providers is rejected.
    base_url: https://api.deepseek.com/anthropic
    model: deepseek-flash # Model identifier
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
    thinking: high
    context_window: 1000000
    max_output_tokens: 128000

# 0-based index of the provider selected at startup. Default: 0.
default_provider: 0

# Automatic memory master switch. Default: true. false turns off the whole pipeline:
# index injection, recall, background extraction, and consolidation.
enable_memory: false

# Coordinator mode defaults to false. When enabled, creating or restoring a team
# limits the leader to orchestration. Deleting the last team restores direct tools
# subject to the session's existing permissions.
# Only trusted projects restore teams automatically. Reloading the setting
# updates the leader's tools and leaves pending plan reviews in place.
enable_coordinator_mode: false

# Terminal theme: auto | dark | light. Default: auto, detected from COLORFGBG or terminal
# color reports; falls back to dark when detection is unavailable.
theme: auto
auto_retry: true
auto_compaction: true
steering_mode: all
follow_up_mode: one-at-a-time
display:
  show_thinking: true
  expanded_tools: false
  editor_padding: 1
  output_padding: 1
  autocomplete_max_visible: 8
```

### Optional integrations

Append the sections you need to the same file. The MCP examples are disabled until you set `enabled: true` for a configured server. Review hook commands before enabling them.

```yaml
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

# Trusted project servers can replace same-named user servers.
mcp_servers:
  - name: codegraph # Server name; must be unique across all MCP servers
    enabled: false
    command: codegraph # stdio server: executable. Exactly one of command | url per server.
    args: # Command-line arguments
      - serve
      - "--mcp"
  - name: yukino-mcp # stdio
    enabled: false
    command: yukino-mcp # the companion Go MCP server binary (../mcp); stdio by default
    args: ["--config", "/private/yukino-mcp/config.json"]
    # Stdio passes these values to the child process. HTTP entries can use env for expansion.
    # Supports ${VAR}, ${VAR:-default}, $VAR; an unset variable without a default fails the
    # connection.
    env:
      MCP_TRANSPORT: stdio
      EMBEDDING_API_KEY: "${YUKINO_MCP_API_KEY}"
  - name: yukino-mcp-http # streamable-http
    enabled: false
    url: "https://mcp.example.com/mcp" # An authenticated gateway. Use command or url.
    # URL servers use Streamable HTTP by default. Command servers use stdio.
    exposure: deferred
    transport: "http"
    # Gateway credentials are sent in HTTP request headers. Omit them for local loopback.
    headers:
      Authorization: "Bearer ${YUKINO_MCP_API_KEY}"

# Optional executable path or command on PATH for Bash and !/!!.
# shell_path: /opt/custom/bash
# Run these lines once before each command in the same shell.
# shell_command_prefix: |
#   export APP_ENV=development

# OS-level sandbox wrapping Bash commands in isolated execution
# (seatbelt on macOS, bubblewrap on Linux; unavailable elsewhere).
sandbox:
  enabled: false # Master switch
  # With the sandbox active, Bash commands skip human confirmation (explicit
  # deny/ask rules still apply; Bash tool only). Default: false.
  auto_allow: false
  enable_network: true # Whether sandboxed commands may access the network
```

### Example hook

This optional hook sends a reminder the first time a matching tool runs in a session.

```yaml
hooks:
  - id: pre-tool-use # Optional identifier; the once-slot key (falls back to the array index)
    # Trigger event. Enum: session_start | session_end | turn_start | turn_end | pre_send |
    # post_receive | pre_tool_use | post_tool_use | shutdown.
    event: pre_tool_use
    # Optional JavaScript expression; a truthy result fires the hook. Variables in scope:
    # event, tool, filePath, message, args. Expressions that fail to compile or throw are
    # logged and treated as false, so the hook is skipped.
    condition: 'event.endsWith("tool_use") && (tool.toLowerCase().includes("file") || /bash/i.test(tool))'
    action:
      # Action type. Enum: command (shell command) | prompt (inject static text) | http
      # (HTTP request) | agent (reserved; rejected by validation today).
      type: command
      # Shell command: bash on POSIX, 30s timeout, working directory = project directory,
      # with YUKINO_EVENT / YUKINO_TOOL / YUKINO_FILE_PATH injected; stdout is injected into
      # the agent as a system reminder on the next turn.
      command: echo 'Run the affected tests after editing files.'
    # Whether successful output rejects the tool call (pre_tool_use only). Default: false.
    # Mutually exclusive with async.
    reject: false
    # Fire only once per session (keyed by id, or index). Default: false; a failed execution
    # releases the slot so the next matching event retries.
    once: true
    # Run in the background without blocking the main flow. Default: false; output is drained
    # as a notification on the next turn.
    async: false
    # Behavior when the action execution fails. Enum: ignore (default; log only) | fail
    # (surface the error to the agent) | reject (treat the failure as a rejection; blocks the
    # tool call on pre_tool_use).
    on_error: ignore
```

### Runtime preferences

Open `/settings` to filter preferences by name or value. Use ↑ and ↓ to move, then ←, → or Enter to change a value. Changes apply to the session by default. Press Ctrl+S before changing a preference to save it to the selected YAML file as well. Press Esc to close the dialog. Use `/reload` to refresh resources from disk while retaining session overrides.

Run `yukino --yolo` to start in `bypassPermissions` for this invocation only. It leaves the configured permission mode unchanged. Explicit deny and ask rules, project trust, tool restrictions and the OS sandbox still apply. Combining `--yolo` with `--permission-mode` is an error.

Set `permission_mode` in YAML or pass `--permission-mode` for one invocation. The default mode prompts for approvals. Use `plan` for read-only work. Unknown mode names fail validation.

### Environment variables

The following variables configure integration tests.

| Variable               | Values / default                                                | Purpose                                                                                               |
| ---------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `YUKINO_TEST_API_KEY`  | Unset                                                           | Enable the E2E memory consolidation test against a real provider; without a key it is skipped.        |
| `YUKINO_TEST_BASE_URL` | `https://api.deepseek.com`                                      | Provider endpoint for that E2E test.                                                                  |
| `YUKINO_TEST_MODEL`    | `deepseek-flash`                                                | Model for that E2E test.                                                                              |
| `YUKINO_TEST_PROTOCOL` | `anthropic`, `openai`, `openai-compat`; default `openai-compat` | Select the matching Anthropic, OpenAI Responses, or OpenAI Chat Completions client for that E2E test. |

The standalone test runner reads `YUKINO_TEST_API_KEY`, `YUKINO_TEST_BASE_URL`, `YUKINO_TEST_MODEL`, and `YUKINO_TEST_PROTOCOL` from its process environment and does not load `config.yaml`; export them before running the E2E test. The protocol must match the provider endpoint; an unsupported value fails validation. CLI environment defaults fill only unset variables. Restart Yukino to change or remove a default that has already been applied.

Yukino also sets the following variables for hooks, native helpers, and test infrastructure. These are internal process inputs, managed by their caller rather than user configuration:

| Variable                   | Set by            | Value                                                                  |
| -------------------------- | ----------------- | ---------------------------------------------------------------------- |
| `YUKINO_EVENT`             | Hook runner       | Current hook event name.                                               |
| `YUKINO_TOOL`              | Hook runner       | Current tool name, or an empty string when absent.                     |
| `YUKINO_FILE_PATH`         | Hook runner       | Current file path, or an empty string when absent.                     |
| `YUKINO_COMPUTER_INPUT`    | Computer-use tool | Base64-encoded JSON action passed to macOS and Windows native helpers. |
| `YUKINO_COMPUTER_ASSEMBLY` | Computer-use tool | Temporary Windows helper assembly path for compilation and execution.  |
| `YUKINO_SCREENSHOT_PATH`   | Computer-use tool | Temporary output path for a Windows screenshot.                        |
| `YUKINO_CLIPBOARD_PATH`    | Clipboard reader  | Temporary output path for a Windows clipboard image.                   |

The companion [Go MCP server](../mcp/README.md#configuration-and-transports) accepts the same `config.json`, dotenv files and process variables as `@yukino.js/mcp`. Pass a trusted absolute path with `--config` or `DOTENV_CONFIG_PATH`. Without either, both servers use only process variables and defaults. Both use `YUKINO_DOCS_DIR` for the document directory and `YUKINO_INDEX_DB` for the index, defaulting to `~/.yukino/docs` and `~/.yukino/yukino.db`. Environment for MCP child processes is still supplied through CLI environment defaults or `mcp_servers[].env`. The examples use `YUKINO_MCP_API_KEY` as a credential placeholder expanded in MCP configuration; this name has no built-in CLI behavior.

Other environment variables are read-only inputs to Yukino and belong in the host environment, outside the global `env` block. These include provider key fallbacks (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`) and IDE integration (`CLAUDE_CODE_SSE_PORT`, `CLAUDE_CONFIG_DIR`, default `~/.claude`). Terminal and OS probes include `TERM`, `TERM_PROGRAM`, `TERM_PROGRAM_VERSION`, `COLORTERM`, `TMUX`, `VTE_VERSION`, `KITTY_WINDOW_ID`, `ZED_TERM`, `WT_SESSION`, `COLORFGBG`, `SHELL`, `DISPLAY`, `WAYLAND_DISPLAY`, `CI`, `SSH_CONNECTION`, `SSH_CLIENT`, and `SSH_TTY`; color and hyperlink controls such as `FORCE_COLOR`, `NO_COLOR`, and `FORCE_HYPERLINK` are also host inputs.

Main agents, subagents, and teammates use the same path sandbox policy: read-only tools can access paths outside the working directory without path approval. Writes outside the agent's working directory, the system temp directory, or an explicitly allowed root require approval unless an explicit allow rule applies. `bypassPermissions` disables this path sandbox; switching back restores it. Explicit deny/ask rules and an agent's own plan approval lock still apply. The OS-level Bash sandbox is separate and remains controlled by the `sandbox` configuration or the TUI's `/sandbox` command. Isolated worktree agents instead receive their own worktree write root, without the parent workspace or a shared system-temp write grant; per-command output directories remain writable. Explicit OS deny-write entries still take precedence.

Sandboxed worktree agents can stage and commit through their own Git metadata and branch directory, plus Git's shared object store. Parent and sibling working trees, indexes and branch refs remain outside those grants. New worktree branches use `worktree/<slug>/work` so ref locks stay in an independently writable directory. Each isolated agent uses a private temporary directory inside its Git metadata, exposed through `TMPDIR`, `TMP` and `TEMP`.

Shell rules check every executable segment separated by newlines, `;`, `&&`, `||`, `|`, and `&`, respecting literal quotes and escapes. Remembered shell rules retain the first two words plus `*`; a rule for one segment does not authorize later segments. Substitution, redirection, environment assignments (including Bash `+=`), wrappers and unsupported control syntax cannot use remembered prefixes for automatic approval. With applicable explicit restrictions, uninspectable syntax is conservatively denied or requires approval even in bypass mode. Permission dialogs show the scopes they will remember; tools without a stable scope offer one-time approval only. File rules canonicalize relative, home-relative and symlink paths before matching.

Sandbox configuration applies to TUI, print, Remote/A2A, and in-process teammates. Enabling it fails closed when the native backend is unavailable. `bypassPermissions` does not disable it. Relative allow/deny write paths resolve against the command's execution directory; home-relative paths use the same resolver as file tools. The policy confines Bash writes and optionally disables all network access; it does not wrap PowerShell or MCP executables.

Provider fields:

| Field                             | Required | Description                                                                                                                |
| --------------------------------- | -------- | -------------------------------------------------------------------------------------------------------------------------- |
| name                              | yes      | Display name for the provider                                                                                              |
| protocol                          | yes      | One of: anthropic, openai, openai-compat                                                                                   |
| base_url                          | yes      | API base URL                                                                                                               |
| model                             | yes      | Model identifier                                                                                                           |
| api_key                           | no       | API key (falls back to environment variable)                                                                               |
| thinking                          | no       | Thinking level: off, minimal, low, medium, high, xhigh, max (default: `high` for every protocol).                          |
| reasoning                         | no       | Explicit capability switch: `false` disables reasoning entirely; omitted leaves the provider default in place.             |
| sampling_params                   | no       | JSON fields to merge into OpenAI Responses or Chat Completions request bodies.                                             |
| sampling_params_by_thinking_level | no       | Per-level overrides selected after clamping the logical thinking level.                                                    |
| thinking_level_map                | no       | Per-level overrides mapping a logical level to a provider effort string (or `null` to disable that level).                 |
| thinking_mode                     | no       | Anthropic only: `budget` (default) or `adaptive`; adaptive sends effort-based `output_config` instead of a token budget.   |
| context_window                    | no       | Context window in tokens (default: 1000000; no model-name inference)                                                       |
| max_output_tokens                 | no       | Output cap for the model (default: 128000, never above `context_window`). Set this for models with a smaller output limit. |

OpenAI requests merge `sampling_params`, the effective level in `sampling_params_by_thinking_level`, and `llm.WithSamplingParams(ctx, params)` in that order. Each later key replaces the earlier value, including explicit JSON `null`. These settings can override named request fields. Anthropic ignores them. Trusted project selections merge per key and per level. Changing the model, protocol, or endpoint clears inherited model settings. See the [sampling example](../../packages/yukino/README.md#configuration).

Cache warming uses the off level and disables tool selection. OpenAI warming also sets `store` to false before applying sampling overrides.

The thinking level controls reasoning depth. For `anthropic` in the default `budget` mode it maps to a thinking token budget (minimal 1024, low 2048, medium 8192, high 16384, xhigh 32768, max 65536); with `thinking_mode: adaptive` it maps to an effort-based `output_config` instead (minimal resolves to low, xhigh to high). For `openai` and `openai-compat`, off through high map to the matching provider reasoning effort; xhigh and max collapse to high unless `thinking_level_map` explicitly maps them to a provider-supported value. The budget shares `max_output_tokens` and always leaves at least 1024 answer tokens, so lower `max_output_tokens` shrinks the thinking budget instead of disabling it (below a 2048-token cap no valid budget remains and thinking falls back to disabled). Levels the model does not support are declared through `thinking_level_map` (map to a supported effort, or `null` to disable) and `reasoning: false`; an unsupported request is clamped down to the nearest available level. Use `/thinking <level>` to change it at runtime (the change is applied to the active client and saved to `~/.yukino/config.yaml`), or bare `/thinking` to open a picker of the levels the active provider supports.

API keys are resolved in this order: explicit api_key field, then environment variables (ANTHROPIC_API_KEY for anthropic, OPENAI_API_KEY for openai and openai-compat).

Hook conditions (`condition`; omitted means the hook always fires):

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

### Provider prompt caching

Each provider defaults to `cache.mode: off`. To request caching, set the mode to `short` or `long` and supply verified capabilities for the selected window. For example, add this block inside an Anthropic provider after checking its capabilities.

```yaml
cache:
  mode: short
  capabilities:
    verified: true
    mapping: anthropic_ephemeral
    short:
      ttl_seconds: 300
      min_tokens: 1024
```

Anthropic uses 300 seconds for short and 3600 seconds for long. OpenAI and compatible endpoints use `openai_retention`, with `in_memory` for short and `24h` for a verified long window of 86400 seconds. OpenAI keys include the project and branch. Providers determine actual cache hits.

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

Use `/mcp status` to inspect the registered servers without connecting or retrying. Quote names containing spaces, for example `/mcp connect "docs server"`. Use `/mcp resources` or `/mcp templates` to choose a resource and confirm its URI. The preview stays in the interface and is not automatically sent to the model.

Use `/mcp reload "docs server"` to reconnect one registered server. After editing `.mcp.json` or `config.yaml`, use `/mcp reload` to re-read both sources and rebuild all connections. This also resets session-only changes made with `/mcp exposure`.

### MCP resources

The `McpResources` tool lists resources and URI templates for a connected server. `McpReadResource` returns a bounded preview and saves the full data under the session's `mcp-resources` directory. The host generates file names. The SDK's `mcp_read` RPC stores artifacts in the session record when persistence is enabled. Resources with `ui://` URIs require the Apps host.

## Coordinating work

### Tasks, TODOs, and background work

Task tracking and task execution are separate:

- Every host (terminal, print, Remote and A2A) exposes one `TodoWrite` tool for tracking. Call `TodoWrite({})` to refresh the current board without writing. Without a team it uses the agent's private list; creating or restoring a team routes the leader to the shared board, including coordinator mode. Deleting the team restores the private list. Teammates use the shared board; ordinary subagents and forks keep independent private lists. The tool and schema remain stable across board switches.
- `TodoWrite({todos: [...]})` applies incremental edits in one atomic transaction. Items without `id` create tasks and require `subject`; status defaults to `pending` and description to an empty string. Items with an existing `id` update only submitted fields. Creation and updates both accept `description`, `status`, `owner`, `priority`, `metadata`, `blocks` and `blockedBy`. Omitted tasks and fields are retained. Empty arrays do nothing. Delete tasks explicitly with `TodoWrite({deleteIds: ["1"]})`; deleting removes their reciprocal dependency links. Tracking never launches work; assigning a shared task notifies its owner after commit.
- Results contain `boardId`, the complete `todos` snapshot, and a `progress` string using `DONE completed/total`; only completed items contribute to the numerator. An invalid edit rejects the entire batch without partial writes, consuming IDs, or publishing changes. Unknown fields, unknown task IDs and repeated edits to the same ID are rejected.
- Statuses are `pending`, `in_progress`, `completed`, `blocked`, and `cancelled`. `blocks` and `blockedBy` replace the specified dependency list and maintain reciprocal links; an empty array removes those links. Referenced IDs must exist before the call; forward references, self-dependencies, conflicting link edits and cycles are rejected. Starting blocked work fails atomically. Only completed dependencies unblock work; cancelled dependencies remain unresolved until their links are removed. Shared writes reload and commit under one cross-process lock. Teammates automatically claim tasks when marking them in progress, cannot take another worker's task, and cannot start a second task while one is already in progress. The leader can explicitly reassign work; stop its old worker before reassignment if it is still executing.
- Interactive/Remote/A2A private lists persist per session in SQLite, with a stored next-ID counter so deleting or clearing items never reuses IDs on resume. Shared boards use project-scoped team storage. Corrupt or inconsistent stores fail explicitly. Use `--no-persist` for an in-memory checklist. The terminal's TODO progress follows the same private list or shared board as TodoWrite, including teammate updates, blocked items, and cancelled items. When every item is completed, the progress line hides after five seconds without deleting tasks or resetting IDs. Adding or reopening an unfinished item shows it again and cancels the pending hide. Switching sessions or boards starts a fresh completion countdown.
- `Agent` executes delegated work. Background Agent/Bash/PowerShell invocations return runtime task IDs, distinct from TODO IDs. `TaskOutput` inspects one of these IDs or waits once (`wait: true`, `timeout_ms: 0..60000`). It does not consume automatic completion notifications or stop a task on timeout. Prefer notifications over polling. `TaskStop` remains the explicit cancellation mechanism.

The common built-in registry is used by terminal, print, Remote/A2A, and in-process teammates. Delegation, coordinator, and per-agent tool restrictions still filter that registry.

### Code Mode

Add the following to `~/.yukino/config.yaml` to let the model compose tool calls in JavaScript.

```yaml
code_mode:
  mode: "on"
  inline_budget: 12000
```

The default mode is `off`. With `on`, the model can use both CodeMode and direct tools. With `only`, it calls eligible tools through scripts. Agent, Workflow, TaskOutput, LoadSkill and plan or worktree transitions remain direct. The default `inline_budget` includes up to 12,000 characters of tool declarations in the prompt. Set it to `0` for discovery only. Use `ALL_TOOLS`, `searchTools` and `describeTool` to inspect available tools.

CodeMode accepts an async function body in `code`. For example, the model can search for tests and source files together.

```js
const results = await Promise.all([
  tools.Glob({ pattern: "**/*_test.go" }),
  tools.Glob({ pattern: "**/*.ts" }),
]);
store(
  "counts",
  results.map((r) =>
    r.isError ? null : r.output.split("\n").filter(Boolean).length,
  ),
);
return load("counts");
```

Each call follows the agent's filters, permissions, hooks and concurrency rules. For MCP tools, an exact `tool_exposure` rule wins over a wildcard. Use `exposure: code-mode` to make tools available only to scripts or `hidden` to exclude them.

A successful script commits its JSON store to the active session branch. Use `store(key, undefined)` to delete a key. Script failure discards store changes. Changes already made by tools persist. See the [script API](../../packages/yukino/README.md#codemode) for discovery, error handling and output examples.

**Interruption and recovery**

Closing the host suspends a script. Cancelling it ends the run. Before the next message, Node or Go can resume the saved branch within the original deadline. Changes to the script, runtime fingerprint or original tool declarations block recovery.

| Nested call                    | Recovery                                                            |
| ------------------------------ | ------------------------------------------------------------------- |
| Result saved                   | Replay in completion order with the original clock and random seed. |
| Never started                  | Run under current permissions and hooks.                            |
| Started without a saved result | Stop. Verify external state before retrying a write.                |

**Runtime and limits**

Go runs Code Mode and Workflow in process through wazero with the same [QuickJS WASM engine](https://github.com/vercel-labs/quickjs-wasi) as Node. The binary embeds the engine. It needs no separate JavaScript installation. Enable scripting only for trusted workloads. Each VM has a 256 MiB heap and a 256 KiB stack. The process reserves two Code Mode slots, one root Workflow slot and one child Workflow slot. A Code Mode script can issue up to 1,000 tool calls, with at most 64 pending at once.

| Code Mode setting   | Default | Limit                                                  |
| ------------------- | ------- | ------------------------------------------------------ |
| `timeout_ms`        | 300,000 | 1 to 3,600,000 ms, including queue time and tool calls |
| `max_output_tokens` | 10,000  | 1 to 100,000 tokens. Larger text is saved to a file.   |

**Embedding and development**

Custom hosts implement [`code_mode.Host.Execute`](code_mode/tool.go) with two callbacks. Call `before(id)` before a tool can have any effect. Call `receive(id, result)` as each call finishes, including tool errors. Invoke callbacks serially, deliver results in completion order and stop on the first callback error. Use a persistent session path to support recovery after a process exit.

After `pnpm install --frozen-lockfile`, run `pnpm sync:go` to refresh the pinned WASM binary, JavaScript preludes, runtime fingerprint, execution limits and tool descriptions. Run `pnpm check:generated` to verify them. To test recovery in both directions, run `YUKINO_TS_INTEROP=1 go test -count=1 -run '^TestCodeModeInterop$' ./apps/yukino/tests` from the repository root.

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

Scripts receive `agent(prompt, options)`, `parallel(thunks)`, `pipeline(items, ...stages)`, `phase(title)`, `log(message)`, `workflow(name | {scriptPath}, args)`, `args`, and `budget`. A pipeline runs stages sequentially within each item while items overlap. A nested workflow may invoke agents but cannot nest another workflow. Use top-level `return` for results; imports and extra exports are rejected. The virtual clock starts at the saved launch time and Math.random() uses a fixed seed. Script arguments are frozen.

Agent options include JSON `schema`, `agentType`, `model`, `maxTokens`, `allowedTools`, `label`, `phase`, and `isolation: "worktree"`. Agent roles, tool restrictions, and permissions still apply. Failed agents retry once and return `null` if both attempts fail; scripts must handle null results. A script can complete with partial results. Concurrent agents default to 3, with `maxConcurrency` configurable up to 16; the per-run agent-call limit is 1000. Worktree changes remain separate and are not merged automatically.

The tool returns `run_id` and `task_id`. Persistent runs also return a saved script path. Results arrive through the normal task-notification channel; `TaskOutput` and `TaskStop` use `task_id`. Print mode waits for workflow tasks before exiting. `/workflows` opens the terminal monitor with phase and agent progress: Tab switches runs, ↑↓ selects agents, x stops one agent, K stops a run, r resumes a finished run, and Esc closes the panel. In every host, `/workflows list`, `/workflows <run_id>`, `/workflows stop <run_id>`, and `/workflows resume <run_id>` provide text controls.

SQLite stores the authoritative Workflow source, arguments, journal and run state. A per-run lock prevents concurrent writers. With `--no-persist`, Workflow runs in memory and resume is unavailable. Go uses its own run namespace because its journal format differs from the TypeScript VM even though both run QuickJS. Source snapshots live under `~/.yukino/projects/<project-key>/workflows/quickjs/<run_id>/`. Resume with `Workflow({resumeFromRunId: "..."})` to reuse the saved source and arguments. Supply a new source or args to override them. Matching successful agent calls replay from the journal. Divergent calls run again. A started agent call with an unknown outcome blocks resume to avoid repeating side effects. Ordinary JavaScript runs again during replay. Keep side effects inside agents and keep script control flow deterministic.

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

Ordinary subagents run once. On completion, failure, or interruption, the host waits for their owned background commands to stop and releases their scoped tool registry. Parent-owned MCP tools are borrowed, not shut down by a child. Background task records and subagent transcripts persist under `~/.yukino/sessions/artifacts/`; `TaskOutput` includes the transcript path and timestamps. Finished results remain queryable from disk after the in-memory retention limit, and delivered notifications are recorded in the leader's session. Resuming restores terminal outcomes and reports abandoned running tasks as interrupted failures. Iteration-limit and model failures preserve partial text alongside the error and transcript. Cancellation callbacks are discarded when runners settle. A fork cannot create or replace teams, or stop parent-owned work.

An explicit `run_in_background: false` overrides a predefined agent's `background: true`; when omitted, the definition supplies the default, independently of `fork`. Role files accept a UTF-8 BOM before frontmatter. Delegated agents cannot manage the main session's persistent goal.

Ordinary subagents have no default model-turn limit. Role files can set a positive `max_turns` to impose one. Fresh and inherited conversations, foreground and background execution all use the selected role's limit. Reaching a configured limit reports failure with partial output and a transcript path; it does not mark the assignment complete.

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

`WebFetch` cancels discarded response bodies and honors cancellation even for cached pages. Direct HTTP/HTTPS access, including project intranet endpoints, remains supported.

### Persistent goals

`/goal <objective>` sets a goal and starts work. `/goal` or `/goal status` reports its state. The goal is stored in the SQLite session tree, survives compaction and `/resume`, and follows conversation checkpoint rewind. `/clear` starts a separate session. Merely reopening a session does not start unattended work.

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

## Storage

Resuming a session restores the saved tools whose schemas and sources still match the current workspace. Changing the model or reasoning level keeps that restriction. Temporary filters used during a turn do not change the saved tool list. To choose a different tool set, start a new session or specify `--tools` or `--exclude-tools` explicitly.

Yukino stores its configuration and runtime state under `~/.yukino`. The current directory (`cwd`) determines where tools execute and which project `/resume` opens. It does not determine the storage root. Directories are created when their features are used. On POSIX, Yukino state directories use `0700` and state files use `0600`, including existing files reopened for reading or appending and temporary files used for atomic replacement. This policy covers runtime state, configuration and memory; it does not chmod working-tree source files. State writes reject symbolic links. These mode bits do not establish a Windows ACL policy.

```text
~/.yukino/                                 # Per-user storage root for global configuration, reusable definitions, project/session state and diagnostics.
├── config.yaml                            # Provider endpoints, credentials and models; default provider, permission mode, hooks, MCP and runtime settings.
├── AGENTS.md                              # Global Markdown instructions and coding/workflow rules supplied to sessions in every project.
├── permissions.yaml                       # User-wide Tool(pattern) permission rules and their effects, evaluated alongside project-specific rules.
├── yukino.db                              # Shared SQLite database for project, session and coordination state.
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
│       ├── permissions.yaml               # Project Tool(pattern) rules, supplied by the user. Remembered approvals live in SQLite.
│       ├── workflows/quickjs/             # Script snapshots for persistent Go Workflow runs. SQLite holds the source used for resume.
│       └── memory/                        # Long-term knowledge about this project, such as architecture, conventions, decisions and reference material.
│           ├── MEMORY.md                  # Project memory entrypoint with concise links to project topics and shared global memories.
│           └── <memory>.md                # Project/reference memory with YAML name, description and type plus detailed Markdown facts or guidance.
├── sessions/                              # Session artifacts and the logical namespace for SQLite transcripts.
│   └── artifacts/                         # Session-owned supporting data, keyed by session ID independently of the executing agent's current directory.
│       └── <session-id>/                  # File backups, clipboard images and persisted tool output.
│           ├── file-history/              # File-rewind checkpoints and original file bytes, together with clipboard image attachments for this session.
│           │   ├── <file-backup>          # Original file bytes for first-tracked baselines and per-checkpoint versions used to restore workspace files.
│           │   └── <clipboard-image>.png  # Clipboard image bytes; prompt @ references load these PNGs as image attachments in user messages.
│           └── tool-results/              # Full tool responses and shell capture files that remain accessible beyond shortened context/UI previews.
│               ├── <tool-call-id>.txt     # Full text of a spilled tool result, addressed by the encoded tool-call ID and referenced from shortened results.
│               └── shell-<random>.output  # Captured shell stdout/stderr, including complete command output beyond the in-memory preview.
├── plans/                                 # Markdown plan documents shared through explicit per-session plan-file references.
│   └── <slug>.md                          # One plan's Markdown content, used by plan-mode editing, user approval and subsequent plan execution.
├── logs/                                  # Main-process structured diagnostics, grouped by the logging runtime's session ID.
│   └── <session-id>.jsonl                 # Structured warn/error/fatal events with timestamps, session/mode/module context and structured error details.
├── crash.log                              # Timestamped process starts/exits, terminal disconnections and crash stack traces for post-mortem diagnosis.
├── teams/                                 # Persistent team coordination state, isolated by project and team identity.
│   └── <project-key>/                     # Teams belonging to one canonical cwd; prevents unrelated projects from sharing rosters, tasks or mailboxes.
│       └── <team>/                        # Per-team diagnostic directory.
│           └── logs/                      # Teammate diagnostics.
│               └── <session-id>.jsonl     # One teammate runtime's warn/error/fatal events, with session/mode/module context and error details.
└── worktrees/                             # Git worktrees used to isolate agent changes from the original checkout.
    └── <repository-key>/                  # Repository namespace keyed by the canonical Git repository root; shared across its subdirectories.
        └── <slug>/                        # Named worktree location for an EnterWorktree invocation or a worktree-enabled agent.
            └── <Git working tree>         # Checked-out source files on the worktree branch, the .git link file and copied project .agents resources.
```

### Global resources

`config.yaml` contains provider and application settings. `AGENTS.md` supplies global instructions. `permissions.yaml` supplies global permission rules; project rules are stored separately under `projects/`.

`prompts/` contains user slash-command templates, `agents/` contains agent definitions that can override built-in definitions, and `skills/` contains skills installed by `InstallSkill`. Skill discovery loads `~/.agents/skills/`, `~/.yukino/skills/`, extra directories in `skills.paths` and approved project skills in that order. Later entries override earlier names. Global relative paths resolve from the configuration directory. Use `skills.disabled` to exclude names or paths. Changed project files need renewed approval through `/reload`. Project `AGENTS.md` and `.mcp.json` remain ordinary project resources.

The Go and TypeScript runtimes share `~/.yukino/yukino.db` (SQLite schema version 2). WAL allows readers to work while a writer commits. SQLite manages the adjacent WAL and shared-memory files. Use SQLite backup tools for a live database. Old JSON and JSONL state is neither imported nor removed.

Input history retains the latest 10,000 events. Recall merges consecutive duplicate texts. Each input, project registration and command usage update commits together. Cumulative command counts survive input pruning. Logs and large file backups remain on disk.

### Project namespaces and resume

A project key is the lowercase hexadecimal SHA-256 of the canonical absolute `cwd`. Canonicalization resolves symlinks, so aliases of the same directory share a namespace. Distinct directories, including subdirectories and worktree directories, have distinct namespaces. Renaming or moving a project changes its key.

The database stores session records, compaction boundaries, goals, project approvals and A2A context mappings. Each conversation has an active branch. Rewinding appends a leaf selection and preserves the other branches. `/resume` lists sessions for the current working directory. Use `/resume --all --archived` to include other projects and archived sessions. Filter with `name:`, `tag:` or `project:`. Press Ctrl+K for help, Ctrl+R to rename or Ctrl+D to request deletion. Deletion requires Y and is unavailable for the active session. In the terminal, selecting another project asks for confirmation before reopening the original directory and session. The destination has its own project trust check. If the original directory is missing, you can confirm a copy into the current directory with a new session ID. Use `--continue` for the latest session or `--session <id>` for a specific one.

Use `/export <file> [--html] [--all]` to save the active branch or the whole tree and `/import <file>` to import JSONL under a new session ID. These commands use the current agent's file permissions. Saving `/diagnostics <file>` requires approval of a redacted preview. Writing over an existing file also requires explicit confirmation and read access.

For example, starting Yukino in `/workspace/repo/app` and in `/workspace/other` produces different session lists and project memories, while both use the same input history and global prompt templates.

### Session artifacts and teams

SQLite stores private and shared task boards, background task records, team rosters, mailbox messages and file checkpoints. Checkpoints reference session entry IDs. Rewinding by snapshot ID preserves later checkpoints and their backups. A session can hold up to 10,000 checkpoints.

Under `sessions/artifacts/<session-id>/`, `file-history/` holds file backups and clipboard images. `tool-results/` holds full tool output and shell captures. Teammate logs live under `teams/<project-key>/<team>/logs/`.

Project `.yukino/workflows/` contains named workflow scripts. Configuration and runtime state use the global storage paths above.

Session lists order by the last persisted real user input, excluding tool results and internal reminders. Read-only transcript loads do not refresh modification time; explicit resume renews expiry under the transcript lock without changing ordering. Conversation rewind restores the ordering time of the remaining messages. `session.ListAllSessions()` returns globally ordered sessions with their canonical `cwd` and `projectKey`, using the SQLite project registry. Projects without recoverable directory metadata are discovered when their known cwd is registered; older messages without user-input provenance have no last-user-message time.

## Go SDK

`AgentSession.Prompt` takes a `yukino.PromptInput` with text and optional attachments. Its `PromptResult` includes the text, status, stop reason, messages, usage and run and session IDs. Use `errors.Is` with `yukino.ErrSessionBusy` and `yukino.ErrSessionDisposed` to distinguish a concurrent run from a closed session. RPC `get_messages` returns replayable messages and omits the runtime-injected instructions, memory and skills prefix while preserving user input and other reminders. For a custom loop, use `conversation.Manager.SessionSnapshot()` to export this history and `Snapshot()` for the full model context.

Choose the SDK when Yukino should manage tools, permissions and session state. To supply your own conversation loop, see [Go library](#go-library).

From your Go module, add the SDK and import `github.com/hangtiancheng/yukino-code/apps/yukino` in your application.

```sh
go get github.com/hangtiancheng/yukino-code/apps/yukino@latest
```

Use `utils.DisplayMessage` for transcript previews, `utils.WithoutInternalBlocks` for streaming text, and `utils.HasMessageText` to check drafts. These helpers leave the original message available for session history and model input.

`AgentSession.Subscribe` supplies a separate event snapshot to each observer. Run events include `runId` on the envelope. `run_started` carries `payload.input.text` and optional `payload.input.attachments`. `usage` carries `payload.usage` including cache counters. `task_changed` reports the current list under `payload.tasks`. The queue budget includes active and pending inputs, up to 128 entries and 8 MiB of encoded input. Clearing pending inputs releases their budget.

For lower-level integrations, `conversation.Manager.Snapshot` detaches mutable data. `LastMessage(role)` and `PendingToolUses(name)` support an empty filter. Treat their nested data as read-only. `session.RebuildFromSession` returns messages and an error. Handle invalid recovery records before replacing a live conversation. Pass the full `session.CompactBoundary` to `SaveCompactBoundary` or `SaveTranscriptCompactBoundary` so the saved summary retains file metadata.

To use a local checkout of the module, run these commands in the consuming Go module after adding an import. Replace the example path with the absolute path to the checkout.

```sh
go mod edit -require=github.com/hangtiancheng/yukino-code/apps/yukino@v0.0.0
go mod edit -replace=github.com/hangtiancheng/yukino-code/apps/yukino=/absolute/path/to/yukino-code/apps/yukino
go mod tidy
```

### Headless sessions

The following function uses the configured default provider and limits tools to file inspection. Import `context` and `github.com/hangtiancheng/yukino-code/apps/yukino`. The caller supplies the project directory and controls cancellation through `ctx`.

```go
func inspect(ctx context.Context, dir string) (string, error) {
    session, err := yukino.NewAgentSession(yukino.AgentSessionOptions{
        Cwd: dir,
        NoProjectResources: true,
        Tools: map[string]bool{"ReadFile": true, "Glob": true, "Grep": true},
    })
    if err != nil {
        return "", err
    }
    defer session.Dispose()
    result, err := session.Prompt(ctx, yukino.PromptInput{Text: "Locate the configuration loader and its tests."})
    if err != nil {
        return "", err
    }
    return result.Text, nil
}
```

Use [yukino.NewAgentSession](session.go) for a managed session with tools, permission checks, conversation state and background tasks. Supply `Cwd` and a `Provider`, a custom `Client`, or a configuration with providers. The SDK uses the default provider from `Config`, `ConfigPath` or the global configuration when no target is specified. Sessions persist by default. Set `NoPersist: true` for an in-memory session or supply `SessionID` to resume saved work. Use `OnTrustRequest` for project trust decisions and `Interact` for permissions and questions.

Combine built-in names in `Tools` with host implementations in `CustomTools`. For example, `Tools: map[string]bool{"ReadFile": true}, CustomTools: []tools.Tool{echo}` exposes just those two tools. An explicitly empty list allows no tools. `ExcludeTools` takes precedence. The host owns custom tools and disposes them after session shutdown.

For persistent sessions, the SDK stores the provider name, protocol, model, thinking level and tool fingerprints in the session tree. The endpoint is stored as a fingerprint. On resume, pass `SessionID` and omit `Provider`, `Model`, `Thinking` and `Client` to resolve the saved target against current credentials. Supplying any of these fields overrides the initial selection. Navigating, cloning or forking restores the target branch. Only matching tools can regain discovery state.

- Switch models with [AgentSession.SetModel(provider, client)](models.go). A session remembers up to 16 targets, keyed by provider name, protocol, endpoint fingerprint and model. With a nil client it reuses a matching host client or builds a client for the configured endpoint. A target without an endpoint requires a matching client. Host clients remain owned by the caller.
- Subscribe to session events with `AgentSession.Subscribe`. Call the returned function to unsubscribe.
- Send a turn with `AgentSession.Prompt(ctx, input)`. Cancel the context or call `AgentSession.Abort` to interrupt it. Call `AgentSession.Dispose` when finished.
- Use `AgentSession.Handlers()` to drive the same commands as the [stdio server](#stdio-rpc). If you supply both `Config` and `ConfigPath`, the session starts from `Config`. Persisted settings and reloads use `ConfigPath`. Reload preserves session overrides. Reload, model changes and branch restoration check the project fingerprint again. Changes to executable resources require fresh approval.
- Close the shared database with `storage.CloseDatabase()` after all sessions stop. The host owns process signals, telemetry and shutdown.

## Go library

Go applications can import Yukino's public packages directly. Add the module with `go get github.com/hangtiancheng/yukino-code/apps/yukino@latest`, then import the packages you use under that path. The [Node SDK](../../packages/yukino/README.md#library-build) exposes the same modules with kebab-case paths. Public module paths have a single segment. Go uses `/file_history` and `/memory_extractor`, and TypeScript uses `/file-history` and `/memory-extractor`. Both expose managed sessions at the root and transcript operations under `/session`. All packages in the module share the selected version. Pin a release in `go.mod` and review API changes before upgrading.

| Package                                          | API                                                                                                                        |
| ------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------- |
| Module root (`yukino`)                           | `NewAgentSession(AgentSessionOptions)` starts a managed session. `Version()` returns the release.                          |
| [`agent`](agent), [`conversation`](conversation) | `agent.New` and `Agent.Run` execute a turn and stream events. `conversation.NewManager` creates conversation state.        |
| [`llm`](llm), [`config`](config)                 | `llm.NewClient` uses a `config.ProviderConfig`. Implement `llm.Client` to supply a custom provider.                        |
| [`tools`](tools), [`permissions`](permissions)   | `tools.NewRegistry` creates a registry for built-in or custom tools. `permissions.NewChecker` builds a permission checker. |
| [`session`](session), [`storage`](storage)       | Compose transcript persistence and access the host's storage APIs.                                                         |

Go restricts packages under `internal/` to Yukino's import tree. `cmd/yukino` is the CLI entry point.

### Read a conversation without a provider

Save this as `main.go` in the consuming module. Run `go mod tidy` and `go run .` to print the module version and message text. The example creates an in-memory conversation without starting a session or contacting a model.

```go
package main

import (
    "fmt"

    "github.com/hangtiancheng/yukino-code/apps/yukino"
    "github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

func main() {
    conv := conversation.NewManager()
    conv.AddUserMessage("Hello")
    messages, err := conv.Snapshot()
    if err != nil {
        panic(err)
    }
    fmt.Println(yukino.Version(), messages[0].ContentText())
}
```

### Streaming with a custom tool registry

The [chat example](examples/chat/main.go) uses an empty registry and streams one turn. Set `OPENAI_API_KEY` and `YUKINO_MODEL` in the environment, then run it from the repository root.

```sh
go -C apps/yukino run ./examples/chat
```

Create a client with `llm.NewClient`, a registry with `tools.NewRegistry` and a runner with `agent.New`. Add input with `conversation.Manager.AddUserMessage` and consume the channel returned by `Agent.Run` through closure, including after cancellation. Handle `agent.StreamText` and `agent.ErrorEvent` separately. Serialize turns on one runner and use separate sessions for concurrent conversations.

The low-level runner executes registered tools without approval if you omit a checker. Before enabling coding tools, set the working directory and install a permission checker.

```go
runner.WorkDir = workDir
runner.Checker = permissions.NewChecker(
    permissions.NewPathSandbox(workDir, true),
    permissions.NewRuleEngine(workDir),
    permissions.ModeDefault,
)
```

Respond to `agent.PermissionRequestEvent` by sending an `agent.PermissionReply` on `ResponseCh`. Foreground requests follow their tool-use events. Set `runner.OnPermissionRequest` to handle background approvals even after the run ends. Without this callback, background requests use the run stream and unresolved requests are denied when it closes. Register custom implementations of `tools.Tool` with `Registry.Register` and dispose the registry when the runner stops. The [consumer test](testdata/consumer/consumer_test.go) exercises the public API from a separate module.

## Testing

Go unit tests live beside the packages they exercise. [Cross-runtime tests](tests/) compare the Go implementation with TypeScript. The [SDK consumer test](consumer_test.go) builds a separate Go module with the workspace disabled.

Run these checks at the repository root after building the browser bundle.

```sh
make -C apps/yukino check
make -C apps/yukino check-terminal
make -C apps/yukino check-storage check-rpc check-tools
go -C apps/yukino test -run '^$' -bench 'SessionNavigation|DraftLayout|Dependencies|SnapshotWarmingRequest' -benchmem ./session ./internal/ui ./todo ./llm
```

The first command runs Go formatting checks, vet, race tests and TypeScript contract checks. The terminal suite drives the binary in a real pseudo-terminal on Linux or macOS. The third command repeats the storage, RPC and tool comparisons against the TypeScript runtime. The final command measures selected benchmarks and allocations. See [AGENTS.md](AGENTS.md) for fixture generation, coverage and platform checks.

## Troubleshooting

| Symptom                                    | What to check                                                                                                                                                      |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| An automated run needs a login or approval | Configure the provider interactively first. Check `--config`, the selected provider and its credentials. Review the requested tool and policy before retrying.     |
| A project command is missing               | Check the launch directory, trust decision and `--no-project-resources`. Review changed files before `/reload`.                                                    |
| An MCP tool is missing                     | Inspect `/mcp`, server startup logs, name collisions and exposure settings. After fixing configuration, use `/mcp reload`.                                         |
| The phone cannot connect                   | Loopback on the phone points to the phone. Use a reachable [Remote address](#remote-mode-browser-and-mobile) and the newest complete invitation.                   |
| A previous turn needs revision             | Use `/tree` for a conversation branch. To restore tracked files too, inspect the checkpoint in `/rewind`. Check Git separately for changes outside the checkpoint. |
| A workflow appears stuck                   | Use `/workflows list` to find the run ID. `TaskOutput` expects the background task ID. [Check the journal](#workflows) before resuming.                            |
