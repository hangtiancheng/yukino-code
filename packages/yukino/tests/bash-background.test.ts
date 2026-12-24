import {
  chmodSync,
  existsSync,
  mkdtempSync as createTempDir,
  readFileSync,
  readdirSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it, vi } from "vitest";

import type { Sandbox, SandboxConfig } from "@/sandbox/index.js";
import { withSessionStorageLock } from "@/session/lease.js";
import { ensureSessionHeaderUnderLock } from "@/session/records.js";
import { sessionPath } from "@/storage/index.js";
import { formatAgentTaskNotification } from "@/subagent/prompts.js";
import { TaskManager } from "@/subagent/task-manager.js";
import { BashTool } from "@/tools/bash.js";
import { ToolRegistry } from "@/tools/registry.js";
import {
  attachBackgroundTaskManager,
  backgroundAllForegroundTasks,
  hasAnyForegroundTasks,
} from "@/tools/shell-background.js";
import type { ToolContext } from "@/tools/types.js";

const tempDirs = new Set<string>();

function mkdtempSync(prefix: string): string {
  const directory = createTempDir(prefix);
  tempDirs.add(directory);
  return directory;
}

function makeContext(overrides: Partial<ToolContext> = {}): ToolContext {
  const context = {
    cwd: mkdtempSync(join(tmpdir(), "yukino-bash-bg-")),
    ...overrides,
  };
  if (context.sessionId) {
    withSessionStorageLock(
      { cwd: context.cwd, sessionId: context.sessionId },
      (identity) => {
        ensureSessionHeaderUnderLock(identity.transcriptPath);
      },
    );
  }
  return context;
}

function makeTool(): { bash: BashTool; tasks: TaskManager } {
  const bash = new BashTool();
  const tasks = new TaskManager();
  bash.taskManager = tasks;
  return { bash, tasks };
}

function taskIdFrom(output: string): string {
  const match = /task_id: (bash-\d+)\)/.exec(output);
  expect(match, `expected a task_id in: ${output}`).not.toBeNull();
  return match?.[1] ?? "";
}

afterEach(() => {
  vi.unstubAllEnvs();
  for (const directory of tempDirs) {
    rmSync(directory, { recursive: true, force: true });
  }
  tempDirs.clear();
});

it.skipIf(process.platform === "win32")(
  "selects the shell before execution and never retries failed commands",
  async () => {
    const ctx = makeContext();
    const tool = new BashTool();
    symlinkSync("/bin/sh", join(ctx.cwd, "sh"));
    vi.stubEnv("PATH", ctx.cwd);
    expect(
      (await tool.execute(ctx, { command: "printf fallback" })).output,
    ).toContain("fallback");
    writeFileSync(join(ctx.cwd, "bash"), "#!/bin/sh\necho bash\nexit 9\n", {
      mode: 0o755,
    });
    const failure = await tool.execute(ctx, {
      command: "printf duplicate > rerun",
    });
    expect(failure.isError).toBe(true);
    expect(failure.output).toContain("bash");
    expect(existsSync(join(ctx.cwd, "rerun"))).toBe(false);
    tool.shellPath = "/bin/sh";
    expect(
      (await tool.execute(ctx, { command: "printf explicit" })).output,
    ).toContain("explicit");
  },
);

describe("bash background execution", () => {
  it("omits run_in_background from the schema without a task manager", () => {
    const bare = new BashTool();
    expect(bare.backgroundEnabled()).toBe(false);
    expect(JSON.stringify(bare.schema())).not.toContain("run_in_background");

    const { bash } = makeTool();
    expect(bash.backgroundEnabled()).toBe(true);
    const schema = JSON.stringify(bash.schema());
    expect(schema).toContain("run_in_background");
    expect(schema).toContain("task notification");
  });

  it("runs run_in_background commands as tasks and notifies with the output", async () => {
    const { bash, tasks } = makeTool();
    const result = await bash.execute(makeContext(), {
      command: "printf hello-bg",
      run_in_background: true,
    });
    expect(result.isError).toBe(false);
    const taskId = taskIdFrom(result.output);
    expect(result.output).toContain("do not poll");

    const task = tasks.get(taskId);
    expect(task).toBeDefined();
    await task?.done;
    expect(task?.status).toBe("completed");

    const notified = tasks.drainNotifications();
    expect(notified.map((t) => t.id)).toEqual([taskId]);
    const xml = notified.map(formatAgentTaskNotification).join("\n");
    expect(xml).toContain(
      `<task-notification task_id="${taskId}" status="completed">`,
    );
    expect(xml).toContain("hello-bg");
  });

  it("marks non-zero background exits as failed while preserving the output", async () => {
    const { bash, tasks } = makeTool();
    const result = await bash.execute(makeContext(), {
      command: "printf oops >&2; exit 3",
      run_in_background: true,
    });
    const taskId = taskIdFrom(result.output);
    const task = tasks.get(taskId);
    await task?.done;
    expect(task?.status).toBe("failed");
    expect(task?.output).toContain("oops");
    expect(task?.output).toContain("Exit code 3");
    expect(task?.output).not.toContain("Error: task failed");
  });

  it("moves a timed-out foreground command to the background instead of killing it", async () => {
    const { bash, tasks } = makeTool();
    const started = Date.now();
    const result = await bash.execute(makeContext(), {
      command: "node -e \"setTimeout(() => console.log('late-done'), 1200)\"",
      timeout: 1,
    });
    // The tool call returns at the 1s timeout, not at process exit.
    expect(Date.now() - started).toBeLessThan(2500);
    expect(result.isError).toBe(false);
    expect(result.output).toContain("moved to the background");
    const taskId = taskIdFrom(result.output);

    const task = tasks.get(taskId);
    await task?.done;
    expect(task?.status).toBe("completed");
    expect(task?.output).toContain("late-done");
  }, 15_000);

  it("also backgrounds a sleep command on timeout", async () => {
    const { bash, tasks } = makeTool();
    const result = await bash.execute(makeContext(), {
      command: "sleep 5",
      timeout: 1,
    });
    const task = tasks.get(taskIdFrom(result.output));
    try {
      expect(result.isError).toBe(false);
      expect(result.output).toContain("moved to the background");
      expect(task?.status).toBe("running");
    } finally {
      await tasks.stopAll();
    }
  }, 10_000);

  it("backgrounds running foreground commands on demand (Ctrl+B path)", async () => {
    const { bash, tasks } = makeTool();
    const registry = new ToolRegistry();
    registry.register(bash);
    attachBackgroundTaskManager(registry, tasks);
    const pending = bash.execute(makeContext(), {
      command: "node -e \"setTimeout(() => console.log('bg-manual'), 1200)\"",
      timeout: 30,
    });
    await vi.waitFor(() => {
      expect(hasAnyForegroundTasks(registry)).toBe(true);
    });
    expect(backgroundAllForegroundTasks(registry)).toBe(1);
    expect(hasAnyForegroundTasks(registry)).toBe(false);

    const result = await pending;
    expect(result.isError).toBe(false);
    expect(result.output).toContain("manually backgrounded by the user");
    const taskId = taskIdFrom(result.output);

    const task = tasks.get(taskId);
    await task?.done;
    expect(task?.status).toBe("completed");
    expect(task?.output).toContain("bg-manual");
    expect(backgroundAllForegroundTasks(registry)).toBe(0);
  }, 15_000);

  it("kills the process tree when a background bash task is stopped", async () => {
    const { bash, tasks } = makeTool();
    const result = await bash.execute(makeContext(), {
      command: "sleep 30",
      run_in_background: true,
    });
    const taskId = taskIdFrom(result.output);
    const task = tasks.get(taskId);
    expect(task?.status).toBe("running");

    expect(tasks.stop(taskId)).toBe(true);
    const stopped = Date.now();
    await task?.done;
    // SIGKILL lands immediately; no SIGTERM grace period.
    expect(Date.now() - stopped).toBeLessThan(2000);
    expect(task?.status).toBe("cancelled");
  }, 10_000);

  it("keeps oversized background output on disk and references the live file", async () => {
    const { bash, tasks } = makeTool();
    const ctx = makeContext({ sessionId: "bg-session" });
    const result = await bash.execute(ctx, {
      command: "node -e \"process.stdout.write('x'.repeat(40000))\"",
      run_in_background: true,
    });
    const taskId = taskIdFrom(result.output);
    const task = tasks.get(taskId);
    await task?.done;
    expect(task?.status).toBe("completed");
    expect(task?.output).toContain("<persisted-output>");

    // fd mode: the notification references the live output file (no copy).
    const match = /Full content saved to:\n(\S+)/.exec(task?.output ?? "");
    expect(match).not.toBeNull();
    const outputPath = match?.[1] ?? "";
    const expectedDir = sessionPath("bg-session", "tool-results");
    expect(outputPath.startsWith(expectedDir)).toBe(true);
    expect(existsSync(outputPath)).toBe(true);
    expect(readFileSync(outputPath, "utf-8")).toContain("x".repeat(100));
  }, 15_000);

  it("rejects background flags outside the host's declared schema", async () => {
    const result = await new BashTool().execute(makeContext(), {
      command: "printf plain-fg",
      run_in_background: true,
    });
    expect(result.isError).toBe(true);
    expect(result.output).toContain("run_in_background");
  });

  it("preserves the captured output when a background task is stopped", async () => {
    const { bash, tasks } = makeTool();
    const context = makeContext();
    const result = await bash.execute(context, {
      command: "printf partial-out; touch partial-ready; sleep 30",
      run_in_background: true,
    });
    const taskId = taskIdFrom(result.output);
    const task = tasks.get(taskId);
    await vi.waitFor(() => {
      expect(existsSync(join(context.cwd, "partial-ready"))).toBe(true);
    });
    expect(tasks.stop(taskId)).toBe(true);
    await task?.done;
    expect(task?.status).toBe("cancelled");
    // The killed command's formatted output survives the stop (TaskFailure
    // preservation) instead of being replaced by "Stopped by user".
    expect(task?.output).toContain("partial-out");
    expect(task?.output).toContain("Process terminated");
  }, 10_000);

  it("treats ctx.taskManager null as background-disabled despite an instance manager", async () => {
    const { bash, tasks } = makeTool();
    const result = await bash.execute(makeContext({ taskManager: null }), {
      command: "printf teammate-fg",
      run_in_background: true,
    });
    // In-process teammate turns inject null: the command must run (and report)
    // in the foreground, never falling back to the host-wired instance manager.
    expect(result.isError).toBe(false);
    expect(result.output).toContain("teammate-fg");
    expect(result.output).not.toContain("task_id");
    expect(tasks.list()).toHaveLength(0);
  }, 10_000);

  it("grants the sandbox write access to the output file and annotates background output", async () => {
    const { bash, tasks } = makeTool();
    // Object holder: a bare `let seen` would be narrowed to `null` by TS
    // because the assignment happens inside the prepare() closure.
    const seen: { config: SandboxConfig | null } = { config: null };
    const sandbox: Sandbox = {
      implementation: "sandbox-runtime",
      available: () => true,
      prepare: (command, config) => {
        seen.config = config;
        return {
          executable: "bash",
          args: ["-c", command],
          annotateStderr: (text) => `${text}\n[sandbox-violation]`,
        };
      },
    };
    bash.sandbox = sandbox;

    const result = await bash.execute(makeContext({ sessionId: "sbx" }), {
      command: "printf sbx-out",
      run_in_background: true,
    });
    const taskId = taskIdFrom(result.output);

    // The output-file DIRECTORY (stable per session) is what gets granted,
    // not the random per-command file name. The directory is created before
    // prepare, so a bind-based sandbox can mount it.
    expect(seen.config).not.toBeNull();
    const granted = seen.config?.allowWrite ?? [];
    const outputDir = granted.find((p) => /[\\/]tool-results$/.test(p));
    expect(outputDir).toBeDefined();
    expect(existsSync(outputDir ?? "")).toBe(true);
    const outputFiles = readdirSync(outputDir ?? "").filter((f) =>
      /shell-[0-9a-f]{16}\.output$/.test(f),
    );
    expect(outputFiles.length).toBeGreaterThan(0);

    const task = tasks.get(taskId);
    await task?.done;
    expect(task?.status).toBe("completed");
    // The sandbox's stderr annotation reaches the background notification too
    // (the foreground path applies it in settleExit).
    expect(task?.output).toContain("sbx-out");
    expect(task?.output).toContain("[sandbox-violation]");
  }, 10_000);

  it("cleans up the output file when the sandboxed spawn fails", async () => {
    const { bash } = makeTool();
    const sandbox: Sandbox = {
      implementation: "sandbox-runtime",
      available: () => true,
      prepare: () => ({ executable: "/nonexistent/yukino-shell", args: [] }),
    };
    bash.sandbox = sandbox;

    const ctx = makeContext({ sessionId: "spawn-err" });
    const result = await bash.execute(ctx, { command: "printf never" });
    expect(result.isError).toBe(true);
    expect(result.output).toContain("Error executing command");

    const dir = sessionPath("spawn-err", "tool-results");
    const leftovers = existsSync(dir)
      ? readdirSync(dir).filter((f) => f.endsWith(".output"))
      : [];
    expect(leftovers).toHaveLength(0);
  }, 10_000);

  // Root bypasses directory permissions, so the unwritable-dir setup cannot
  // be arranged there.
  const itNonRoot =
    typeof process.getuid === "function" && process.getuid() === 0
      ? it.skip
      : it;
  itNonRoot(
    "falls back to the OS temp dir when the session dir is unwritable",
    async () => {
      const { bash } = makeTool();
      const ctx = makeContext();
      chmodSync(ctx.cwd, 0o500);
      try {
        const result = await bash.execute(ctx, {
          command: "printf fallback-ok",
        });
        expect(result.isError).toBe(false);
        expect(result.output).toContain("fallback-ok");
      } finally {
        chmodSync(ctx.cwd, 0o700);
      }
    },
    10_000,
  );
});
