import { resolve } from "node:path";

import { render } from "ink";

import type { InteractionSummary } from "@/bootstrap/interaction-summary.js";
import { recover, recordError, recordExit } from "@/bootstrap/recover.js";
import { resolveSessionId } from "@/bootstrap/session.js";
import type { RuntimeMode } from "@/cli.js";
import { hydrateConfigEnv, loadConfig, memoryEnabled } from "@/config/index.js";
import { initLogger, logger } from "@/logger/index.js";
import { runPrintMode } from "@/print/index.js";
import { newSessionId } from "@/session/index.js";
import {
  captureTelemetryError,
  initializeTelemetry,
  installRemoteTelemetrySignalHandlers,
  setTelemetryMode,
  shutdownTelemetry,
} from "@/telemetry/runtime.js";
import { App } from "@/ui/app.js";
import { renderInteractionSummary } from "@/ui/interaction-summary.js";
import { setThemeMode } from "@/ui/styles.js";
import { TerminalInput } from "@/ui/terminal-input.js";
import { installTerminalOutput } from "@/ui/terminal-output.js";
import {
  detectTerminalTheme,
  subscribeTerminalTheme,
} from "@/ui/terminal-theme.js";
import { asErrorString } from "@/utils/index.js";
import { canonicalPath } from "@/utils/paths.js";

async function runA2aMode(address?: string): Promise<void> {
  await initializeTelemetry();
  setTelemetryMode("a2a");
  try {
    const { runA2aServer } = await import("./a2a/server.js");
    await runA2aServer(address);
  } finally {
    await shutdownTelemetry();
  }
}

async function runPrint(
  mode: Extract<RuntimeMode, { kind: "print" }>,
): Promise<void> {
  await initializeTelemetry();
  setTelemetryMode("print");
  try {
    await runPrintMode(mode);
  } catch (err) {
    captureTelemetryError(err, "print");
    console.error(`Error: ${asErrorString(err)}`);
    process.exitCode = 1;
  } finally {
    await shutdownTelemetry();
  }
}

async function runRemoteMode(
  mode: Extract<RuntimeMode, { kind: "remote" }>,
): Promise<void> {
  await initializeTelemetry();
  let cfg;
  try {
    cfg = loadConfig(mode.options?.config, { allowEmptyProviders: true });
  } catch (err) {
    captureTelemetryError(err, "config");
    console.error(`Error: ${asErrorString(err)}`);
    await shutdownTelemetry();
    process.exitCode = 1;
    return;
  }

  setTelemetryMode("remote");
  const { RemoteServer } = await import("./remote/server.js");
  initLogger({ sessionId: newSessionId(), mode: "remote", stdout: true });
  const srv = new RemoteServer({
    config: cfg,
    providers: cfg.providers,
    defaultProvider: cfg.default_provider,
    mcpServers: cfg.mcp_servers,
    hookConfigs: cfg.hooks,
    sandboxConfig: cfg.sandbox,
    addr: mode.address,
    enableCoordinatorMode: cfg.enable_coordinator_mode ?? false,
    codeMode: cfg.code_mode,
    memoryEnabled: memoryEnabled(cfg),
    invocationOptions: mode.options,
  });
  // Graceful shutdown on Ctrl+C/SIGTERM: stop the server (closes WS/HTTP,
  // kills detached background shells and teammates, disconnects MCP
  // children) and persist the real exit code before telemetry flushes.
  installRemoteTelemetrySignalHandlers(async (exitCode) => {
    try {
      await srv.stop();
    } catch {
      // best-effort — exiting regardless
    }
    recordExit(exitCode);
  });
  try {
    // Resolves only once the server has stopped (see RemoteServer.stop).
    await srv.run();
  } catch (err) {
    captureTelemetryError(err, "remote");
    console.error(`Remote server error: ${asErrorString(err)}`);
    await shutdownTelemetry();
    process.exitCode = 1;
  }
}

async function runUiMode(
  mode: Extract<RuntimeMode, { kind: "ui" }>,
): Promise<void> {
  await initializeTelemetry();
  let cfg;
  let resume = mode.resume;
  const options = { ...mode.options };
  try {
    const cwd = canonicalPath(options.cwd ?? process.cwd());
    if (options.config) {
      options.config = resolve(cwd, options.config);
    }
    resume ??= resolveSessionId(cwd, options);
    cfg = loadConfig(options.config, { allowEmptyProviders: true });
  } catch (err) {
    captureTelemetryError(err, "config");
    console.error(`Error: ${asErrorString(err)}`);
    await shutdownTelemetry();
    process.exitCode = 1;
    return;
  }

  // UI mode: initialize logger before rendering.
  setTelemetryMode("terminal");
  initLogger({ sessionId: newSessionId(), mode: "terminal" });
  const terminalInput = new TerminalInput(process.stdin);
  let restoreTerminalOutput: (() => void) | undefined;
  let interactionSummary: InteractionSummary | undefined;
  try {
    setThemeMode(
      await detectTerminalTheme(terminalInput, { theme: cfg.theme }),
    );
    restoreTerminalOutput = installTerminalOutput();
    if (process.stdout.isTTY) {
      process.stdout.write("\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l");
    }
    const appProps = {
      providers: cfg.providers,
      permissionMode: mode.options?.permissionMode ?? cfg.permission_mode,
      mcpServers: cfg.mcp_servers,
      hooks: cfg.hooks,
      sandboxConfig: cfg.sandbox,
      enableCoordinatorMode: cfg.enable_coordinator_mode,
      codeMode: cfg.code_mode,
      memoryEnabled: memoryEnabled(cfg),
      defaultProvider: cfg.default_provider,
    };
    const application = (
      <App
        config={cfg}
        resolveAutoTheme={() => detectTerminalTheme(terminalInput)}
        subscribeAutoTheme={(listener) =>
          subscribeTerminalTheme(terminalInput, listener)
        }
        {...appProps}
        invocationOptions={options}
        resume={resume}
        onExitSummary={(summary) => {
          interactionSummary = summary;
        }}
      />
    );
    const instance = render(application, {
      exitOnCtrlC: false,
      stdin: terminalInput.stdin,
    });
    await instance.waitUntilExit();
  } finally {
    restoreTerminalOutput?.();
    terminalInput.dispose();
  }
  if (interactionSummary) {
    process.stdout.write(`\n${renderInteractionSummary(interactionSummary)}\n`);
  }
  await shutdownTelemetry();
}

async function run(mode: RuntimeMode): Promise<void> {
  // Fill process.env from the config's `env` block before anything reads it:
  // every mode runner initializes telemetry (which reads OTEL_*/SENTRY_*/
  // LANGFUSE_*) before it loads the config.
  hydrateConfigEnv();
  recover();
  switch (mode.kind) {
    case "a2a": {
      await runA2aMode(mode.address);
      return;
    }
    case "print": {
      await runPrint(mode);
      return;
    }
    case "remote": {
      await runRemoteMode(mode);
      return;
    }
    case "ui": {
      await runUiMode(mode);
      return;
    }
  }
}

export async function runMode(mode: RuntimeMode): Promise<void> {
  try {
    await run(mode);
    recordExit(process.exitCode ?? 0);
  } catch (err: unknown) {
    captureTelemetryError(err, "main");
    recordError("main", err);
    logger.fatal({ err }, "unhandled runtime error");
    await shutdownTelemetry();
    process.exit(-1);
  }
}
