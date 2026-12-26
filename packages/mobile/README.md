# Yukino Mobile

Yukino Mobile is an Expo Router and React Native client for the TypeScript and Go Remote servers. Android ARM64 builds also run the Go CLI on the device. Both modes use native chat screens and share the Remote message schemas, streaming reducer and permission flow with the browser client.

| Platform           | Connect to a computer | Run the harness locally |
| ------------------ | --------------------- | ----------------------- |
| iOS                | LAN or HTTPS          | No                      |
| Android ARM64      | LAN or HTTPS          | Yes                     |
| Other Android ABIs | LAN or HTTPS          | No                      |

## Language

Yukino currently supports English only. Messages, file contents and server responses retain their original language.

## Connect to a computer

1. On the computer, open your project directory. Start either Yukino CLI with your computer’s LAN address.
   ```sh
   yukino --remote 192.168.1.8:18888
   ```
2. On the phone, allow local network access. Paste the complete link from the terminal into **Invite link**, including the `#token=…` fragment. Tap **Connect**. Loopback addresses refer to the phone itself.
3. Choose a provider if prompted. Use the history button to resume a saved session or the settings button to change the model, thinking level or permission mode.

Resuming keeps the session’s saved tool restrictions. If the host reports an unavailable tool after an upgrade, start a new session to use the current tool set.

Chat follows new replies until you scroll up. Tap the down arrow above the message field to return to the latest reply. Type `/` for commands or `@` for files.

For a public host, bind Yukino to loopback with `yukino --remote` and put a trusted HTTPS reverse proxy in front of it. Forward `/auth` and the WebSocket upgrade at `/ws`, preserve the public Host header and query parameters, and exclude tokens from access logs. Replace the origin in the invitation with your HTTPS origin, for example `https://code.example.com/#token=…`. The client also accepts WSS links.

Anyone with the invitation can control the workspace. Each server restart creates a new token. **Remember link** stores the invitation in Expo SecureStore. Turn it off to remove the saved link. Plain HTTP and WS send credentials and content unencrypted. Only use them on a trusted private network. Set up providers directly on the computer or use TLS when entering credentials remotely. Provider settings are saved on the host running the harness.

## Files and code

The active host processes the attachment. A [Node host](../yukino/README.md#images-and-screenshots) loads sharp on the computer. The [Go host](../../apps/yukino/README.md#images-and-screenshots) uses its own codecs on a computer or an Android device. Both keep small attachments intact, including metadata. Check photos for sensitive details before sending.

Tap the image button to attach photos. Thumbnails appear above your draft. Pending uploads resume automatically when the workspace reconnects. An expired invitation stops uploads and requires a new link. Tap the cross to remove an image or the retry icon if an upload fails. You can send images on their own once all uploads finish.

Tap the folder icon in the composer. Browse folders, filter by name or use the new file button to start an empty draft. Tap a file to preview it. Use the pencil to edit, the eye to preview changes, **Save** to write to the workspace and **@** to mention the saved file in chat. The copy button copies a whole code block. The editor, file previews, fenced Markdown code and tool diffs share the same syntax highlighting.

The app bundles [Geist Mono](https://github.com/vercel/geist-font) (font version 1.900) under the [SIL Open Font License](assets/fonts/OFL.txt). If the font is unavailable, iOS tries SF Mono, Menlo, Monaco and the system monospace font in order. Android falls back to the system monospace font.

The editor supports regular UTF-8 text files up to 512 KiB. It skips symbolic links, rejects paths outside the workspace and limits a folder listing to 5,000 entries. Large or complex code blocks display as plain text. The server compares the file version before saving. If another client changed the file, use the file-plus button to save a copy or refresh to discard the draft and reload. A disconnected client never replays a save. Unsaved drafts are kept in memory while the editor is open.

Direct file access uses the same authenticated Remote connection as chat. File actions are user edits and do not invoke agent tools or their permission prompts. Share the invitation only with people who can read and write the project.

## MCP Apps

Tap **Open app** below a compatible tool result. The inline view uses Expo DOM and the Remote browser's sandboxed iframe, resource policy and MCP bridge. Tool requests go back to the originating server. Respond to permission cards in chat. Yukino asks before sending app messages or opening external HTTP(S) links. Closing the view releases its web content. Reopening it requests a fresh copy from the live server.

## Work locally on Android

Tap **Start on this device**. Choose a provider or add its name, protocol, base URL, model ID and API key. The agent can now create files, run commands, use tools and resume sessions in the app’s private workspace. Try `!pwd` to check the working directory. A hosted model still requires network access and receives the context sent by the agent.

The Kotlin module launches the Go executable in `noBackupFilesDir/yukino/workspace` with its home in the parent directory. It connects over an authenticated loopback socket on a random port. Leaving this workspace stops the process. Files, configuration and saved sessions persist until you clear app data or uninstall. Android may terminate the process in the background. Reopen the workspace to restart it and refresh network settings.

Both harnesses prefer Bash and use the system `sh` when Bash is missing on Unix. Use POSIX syntax in that case. If both shells are unavailable, only a remote Node harness can fall back to `just-bash` for built-in commands and workspace files. Android app permissions and the installed command-line tools determine what can run. The app does not bundle Git, Node.js or a Linux distribution.

## Develop and verify

Use Node.js 24.6+, the repository’s pinned pnpm and Go 1.27.3+ for Android builds. Run these commands from the repository root.

```sh
pnpm install --frozen-lockfile
pnpm --filter @yukino.js/yukino build
pnpm --filter @yukino.js/mobile check
pnpm --filter @yukino.js/mobile build:harness
pnpm --dir packages/mobile exec npx @expo/agent-cli status
```

CI runs the package checks against the built SDK. See [Contributing](../../CONTRIBUTING.md) for shared checks. Use a native build. Expo Go cannot load the local module. On a machine with the platform SDK installed, run `pnpm --filter @yukino.js/mobile android` or `pnpm --filter @yukino.js/mobile ios`. The native projects are generated by Expo. Keep changes in the Expo config and local module.

### Android development builds

Gradle runs `scripts/build-harness.ts` for the requested build type. Debug and release use separate output directories under `modules/yukino-harness/android/build/generated/jniLibs`. Each package includes one ARM64 Go executable at `arm64-v8a/libyukino.so`. The config plugin enables extraction. iOS builds exclude this module.

The script sets `GOOS=android` and `GOARCH=arm64` and passes through the compiler environment. Check `GOOS=android GOARCH=arm64 go env CGO_ENABLED CC CXX` in a Unix shell. If cgo is enabled, point `CC` and `CXX` at the Android NDK ARM64 Clang drivers for the app’s API level and provide any required target libraries. A host compiler may fail on Android headers or produce an incompatible binary. Clear host-only compiler overrides to use Go’s cross-build defaults.

- `pnpm --filter @yukino.js/mobile build:harness debug` retains DWARF and symbols. Go disables optimization and inlining for Yukino packages so breakpoints and local variables are easier to inspect. Dependencies retain their default optimizations.
- `pnpm --filter @yukino.js/mobile build:harness` defaults to release. It uses normal Go optimizations and strips symbols and DWARF with `-s -w`.

To rebuild on Go edits, start Metro and the Android development build with `pnpm --dir packages/mobile exec npx @expo/agent-cli dev --android`. With one ARM64 device connected, run `make -C apps/yukino dev-android` in another terminal. Air runs the Expo Android debug build with `--no-bundler` on startup and after changes. Expo reinstalls and opens the app. Tap **Start on this device** again. Saved files and sessions persist, but running commands and in-memory state are interrupted.

For faster iteration on platform-independent Go code, [run Air on the computer](../../CONTRIBUTING.md#reload-the-go-remote-server) and connect with the latest invitation. This uses the computer’s workspace.

### Drive confirmations with Expo agent-cli

Use a running development build. For example, to open the permission warning and cancel it without changing permissions, run these commands from the repository root.

```sh
pnpm --dir packages/mobile exec npx @expo/agent-cli runtime:tap chat-settings
pnpm --dir packages/mobile exec npx @expo/agent-cli runtime:tap permission-mode-bypassPermissions
pnpm --dir packages/mobile exec npx @expo/agent-cli runtime:tap bypass-cancel --verify
```

Each confirmation exposes its title, message, actions and backdrop through `testID`. Append `-title`, `-message`, `-confirm`, `-cancel` or `-backdrop` to the ID below. The backdrop cancels the prompt and leaves the underlying screen open.

| Confirmation                    | ID              | Trigger                                                           |
| ------------------------------- | --------------- | ----------------------------------------------------------------- |
| Bypass permissions              | `bypass`        | `permission-mode-bypassPermissions`                               |
| Start a session                 | `new-session`   | `workspace-new-session`                                           |
| Approve without further prompts | `plan-auto`     | `plan-skip-confirmations`                                         |
| Restore a checkpoint            | `rewind`        | `rewind-snapshot-<id>`                                            |
| Discard a draft                 | `files-discard` | `files-back`, `files-close` or `files-refresh` with unsaved edits |
| Send an MCP app message         | `app-send`      | An app requests a message                                         |
| Open an MCP app link            | `app-link`      | An app requests an external link                                  |

Use `rewind-conversation` for conversation only. **`rewind-confirm` restores both code and conversation.**

Use `runtime:tree` to discover current list IDs. Use `runtime:tap code-copy --index 0` for the first of several code blocks, or `runtime:type composer-message "Hello"` to enter a draft. System photo pickers and OS permission prompts remain outside the React tree.

## Code map

- `src/app` contains the connection and chat routes. Invitations stay out of route parameters.
- `src/lib` handles endpoints, the native module, reconnects and imports from the Remote browser client.
- `src/locales` contains the English i18next catalog and the native iOS permission prompts.
- `src/components` contains the NativeWind controls, transcript, composer and dialogs.
- `modules/yukino-harness` owns the Android process and native packaging settings.
- `tests/remote.test.ts` checks invitation parsing, transport behavior and shared chat state.
