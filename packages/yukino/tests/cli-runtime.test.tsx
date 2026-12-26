import { readFileSync } from "node:fs";

import { render } from "ink";
import { isValidElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { parseCliArgs } from "@/cli.js";
import { globalConfigPath } from "@/config/provider-config.js";
import type * as loggerModule from "@/logger/index.js";
import { runMode } from "@/main.js";
import { writePrivateFileSync } from "@/storage/private.js";
import { detectTerminalTheme } from "@/ui/terminal-theme.js";

vi.mock("ink", () => ({
  render: vi.fn(() => ({ waitUntilExit: () => Promise.resolve() })),
}));
vi.mock("@/ui/app.js", () => ({ App: () => null }));
vi.mock("@/ui/terminal-input.js", () => ({
  TerminalInput: class {
    stdin = process.stdin;
    dispose = vi.fn();
  },
}));
vi.mock("@/ui/terminal-theme.js", () => ({
  detectTerminalTheme: vi.fn(() => Promise.resolve("dark")),
}));
vi.mock("@/ui/terminal-output.js", () => ({
  installTerminalOutput: () => () => undefined,
}));
vi.mock("@/logger/index.js", async (importOriginal) => ({
  ...(await importOriginal<typeof loggerModule>()),
  initLogger: vi.fn(),
}));
vi.mock("@/print/index.js", () => ({ runPrintMode: vi.fn() }));
vi.mock("@/bootstrap/recover.js", () => ({
  recover: vi.fn(),
  recordExit: vi.fn(),
  recordError: vi.fn(),
}));
vi.mock("@/telemetry/index.js", () => ({
  initializeTelemetry: vi.fn(),
  shutdownTelemetry: vi.fn(),
  setTelemetryMode: vi.fn(),
  captureTelemetryError: vi.fn(),
  installRemoteTelemetrySignalHandlers: vi.fn(),
}));
const remoteServers = vi.hoisted<unknown[]>(() => []);
vi.mock("@/remote/server.js", () => ({
  RemoteServer: class {
    constructor(options: unknown) {
      remoteServers.push(options);
    }
    run() {
      return Promise.resolve();
    }
    stop() {
      return Promise.resolve();
    }
  },
}));

afterEach(() => {
  vi.clearAllMocks();
  remoteServers.length = 0;
});

describe("CLI runtime", () => {
  it("opens the interactive login UI without an existing configuration", async () => {
    await runMode({ kind: "ui" });
    expect(render).toHaveBeenCalledOnce();
    const application = vi.mocked(render).mock.calls[0]?.[0];
    if (!isValidElement<{ providers: unknown[] }>(application)) {
      throw new Error("Expected the interactive application");
    }
    expect(application.props.providers).toEqual([]);
  });

  it("passes configured theme and permissions to the UI", async () => {
    writePrivateFileSync(
      globalConfigPath(),
      "providers: []\npermission_mode: acceptEdits\ntheme: light\n",
    );
    await runMode({ kind: "ui" });
    expect(detectTerminalTheme).toHaveBeenCalledWith(expect.anything(), {
      theme: "light",
    });
    const application = vi.mocked(render).mock.calls[0]?.[0];
    if (!isValidElement(application)) {
      throw new Error("Expected the interactive application");
    }
    expect(application.props).toMatchObject({
      permissionMode: "acceptEdits",
    });
  });

  it("starts the terminal in YOLO mode for one invocation without changing config", async () => {
    const config = "providers: []\npermission_mode: plan\n";
    writePrivateFileSync(globalConfigPath(), config);
    for (const [args, expected] of [
      [["--yolo"], "bypassPermissions"],
      [[], "plan"],
    ] as const) {
      const mode = parseCliArgs([...args]);
      if (mode.kind !== "ui") {
        throw new Error("Expected UI mode");
      }
      await runMode(mode);
      const application = vi.mocked(render).mock.lastCall?.[0];
      if (!isValidElement(application)) {
        throw new Error("Expected the interactive application");
      }
      expect(application.props).toMatchObject({ permissionMode: expected });
      expect(readFileSync(globalConfigPath(), "utf8")).toBe(config);
    }
  });

  it("forwards invocation overrides to the remote server", async () => {
    writePrivateFileSync(globalConfigPath(), "providers: []\n");
    await runMode({
      kind: "remote",
      address: "127.0.0.1:0",
      options: {
        provider: "ds-openai",
        model: "deepseek-flash",
        thinking: "high",
        permissionMode: "acceptEdits",
        noProjectResources: true,
      },
    });
    expect(remoteServers).toHaveLength(1);
    expect(remoteServers[0]).toMatchObject({
      addr: "127.0.0.1:0",
      invocationOptions: {
        provider: "ds-openai",
        model: "deepseek-flash",
        thinking: "high",
        permissionMode: "acceptEdits",
        noProjectResources: true,
      },
    });
  });
});
