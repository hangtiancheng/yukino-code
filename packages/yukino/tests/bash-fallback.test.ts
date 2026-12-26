import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { executeUserBash } from "@/conversation/user-bash.js";
import { PermissionChecker } from "@/permissions/index.js";
import { yukinoPath } from "@/storage/index.js";
import { TaskManager } from "@/subagent/task-manager.js";
import { BashTool } from "@/tools/bash.js";

let root: string;
let cwd: string;
let bin: string;
let bash: BashTool;

beforeEach(() => {
  root = realpathSync(mkdtempSync(join(tmpdir(), "yukino-bash-fallback-")));
  cwd = join(root, "project with spaces");
  bin = join(root, "bin");
  mkdirSync(cwd);
  mkdirSync(bin);
  vi.stubEnv("PATH", bin);
  vi.stubEnv("HOME", root);
  vi.stubEnv("USERPROFILE", root);
  bash = new BashTool();
});
afterEach(async () => {
  vi.unstubAllEnvs();
  await bash.taskManager?.stopAll();
  rmSync(root, { recursive: true, force: true });
});

describe.skipIf(process.platform === "win32")("shell launch", () => {
  it("recovers from a missing interpreter at spawn time", async () => {
    writeFileSync(join(bin, "bash"), "#!/missing/interpreter\n", {
      mode: 0o755,
    });
    symlinkSync("/bin/sh", join(bin, "sh"));
    const native = await bash.execute({ cwd }, { command: "printf native" });
    expect(native).toEqual({
      output: "$ printf native\nnative",
      isError: false,
    });
    rmSync(join(bin, "sh"));
    writeFileSync(join(bin, "sh"), "#!/missing/interpreter\n", { mode: 0o755 });
    const fallback = await bash.execute(
      { cwd },
      { command: "printf recovered" },
    );
    expect(fallback.isError).toBe(false);
    expect(fallback.output).toContain("just-bash");
    expect(fallback.output).toMatch(/recovered$/u);
  });

  it.each([126, 127])(
    "does not replay an executed command exiting %i",
    async (code) => {
      symlinkSync("/bin/sh", join(bin, "bash"));
      symlinkSync("/bin/sh", join(bin, "sh"));
      const result = await bash.execute(
        { cwd },
        { command: `echo once >> marker; exit ${String(code)}` },
      );
      expect(result.isError).toBe(true);
      expect(result.output).toContain(`Exit code ${String(code)}`);
      expect(readFileSync(join(cwd, "marker"), "utf8")).toBe("once\n");
    },
  );

  it("refuses workspace symlinks outside the root", async () => {
    writeFileSync(join(root, "secret"), "never-show-this");
    symlinkSync(join(root, "secret"), join(cwd, "alias"));
    for (const command of ["cat alias", "echo changed > alias"]) {
      const result = await bash.execute({ cwd }, { command });
      expect(result.isError).toBe(true);
      expect(result.output).not.toContain("never-show-this");
    }
    expect(readFileSync(join(root, "secret"), "utf8")).toBe("never-show-this");
  });
});

it("keeps shellPath and sandbox failures terminal", async () => {
  const args = { command: "echo unexpected > marker" };
  bash.shellPath = join(bin, "missing");
  expect((await bash.execute({ cwd }, args)).isError).toBe(true);
  bash.shellPath = undefined;
  bash.sandboxRequired = true;
  expect((await bash.execute({ cwd }, args)).isError).toBe(true);
  bash.sandbox = {
    implementation: "sandbox-runtime",
    available: () => true,
    prepare: () => ({ executable: join(bin, "missing"), args: [] }),
  };
  expect((await bash.execute({ cwd }, args)).isError).toBe(true);
  expect(existsSync(join(cwd, "marker"))).toBe(false);
});

it("persists workspace files and shares the prefix and pipelines with ! commands", async () => {
  bash.shellCommandPrefix = "export LABEL=工具";
  const command =
    'mkdir sub && cd sub && printf "%s\\n" "$LABEL" > msg && cat msg | rg -n 工具';
  const result = await executeUserBash(bash, { cwd }, command, false);
  expect(result.isError).toBe(false);
  expect(result.output).toContain("just-bash");
  expect(result.output).toContain("1:工具");
  expect(readFileSync(join(cwd, "sub", "msg"), "utf8")).toBe("工具\n");
  const second = await bash.execute({ cwd }, { command: "cat sub/msg" });
  expect(second.output).toMatch(/工具\n$/u);
});

it("does not expose host environment variables or external programs", async () => {
  vi.stubEnv("YUKINO_TEST_SECRET", "must-stay-private");
  const result = await bash.execute(
    { cwd },
    { command: 'echo "$YUKINO_TEST_SECRET"; git status' },
  );
  expect(result.output).not.toContain("must-stay-private");
  expect(result.output).toContain("git: command not found");
  expect(result.output).toContain("Exit code 127");
  expect(result.isError).toBe(true);
});

it("does not start a helper for a denied command", async () => {
  mkdirSync(yukinoPath(), { recursive: true });
  writeFileSync(
    yukinoPath("permissions.yaml"),
    JSON.stringify([{ rule: "Bash(touch *)", effect: "deny" }]),
  );
  const context = {
    cwd,
    permissionChecker: new PermissionChecker(cwd, "bypassPermissions"),
  };
  const blocked = await bash.execute(context, { command: "touch forbidden" });
  expect(blocked.isError).toBe(true);
  expect(blocked.output).not.toContain("just-bash");
  expect(existsSync(join(cwd, "forbidden"))).toBe(false);
});

it("checks file permissions for reads, writes and recursive operations", async () => {
  mkdirSync(yukinoPath(), { recursive: true });
  writeFileSync(
    yukinoPath("permissions.yaml"),
    JSON.stringify([
      { rule: "ReadFile(private/secret)", effect: "deny" },
      { rule: "WriteFile(private/secret)", effect: "ask" },
    ]),
  );
  const checker = new PermissionChecker(cwd, "bypassPermissions");
  const dir = join(cwd, "private");
  mkdirSync(dir);
  const secret = join(dir, "secret");
  writeFileSync(secret, "never-show-this");
  const context = { cwd, permissionChecker: checker };
  const allowed = await bash.execute(context, { command: "echo ok > public" });
  expect(allowed.isError, allowed.output).toBe(false);
  expect(readFileSync(join(cwd, "public"), "utf8")).toBe("ok\n");
  for (const command of [
    "cat private/secret",
    "echo changed > private/secret",
    "rm -r private",
    "cp -r private copy",
    "mv private moved",
    "echo changed > ../outside",
  ]) {
    const result = await bash.execute(context, { command });
    expect(result.isError, command).toBe(true);
    expect(result.output).not.toContain("never-show-this");
  }
  expect(readFileSync(secret, "utf8")).toBe("never-show-this");
  expect(existsSync(join(root, "outside"))).toBe(false);
  expect(existsSync(join(cwd, "copy", "secret"))).toBe(false);
});

it("checks implicitly created directories before any mutation", async () => {
  mkdirSync(yukinoPath(), { recursive: true });
  writeFileSync(
    yukinoPath("permissions.yaml"),
    JSON.stringify([{ rule: "WriteFile(private)", effect: "deny" }]),
  );
  const permissionChecker = new PermissionChecker(cwd, "bypassPermissions");
  writeFileSync(join(cwd, "source"), "original");
  for (const command of [
    "mkdir -p private/sub/child",
    "echo foo > private/child",
    "echo foo >> private/sub/child",
    "cp source private/sub/child",
    "mv source private/sub/child",
  ]) {
    const result = await bash.execute({ cwd, permissionChecker }, { command });
    expect(result.isError, command).toBe(true);
    expect(existsSync(join(cwd, "private")), command).toBe(false);
    expect(readFileSync(join(cwd, "source"), "utf8")).toBe("original");
  }
  const allowed = await bash.execute(
    { cwd, permissionChecker },
    { command: "mkdir -p public/sub/child" },
  );
  expect(allowed.isError).toBe(false);
  expect(existsSync(join(cwd, "public/sub/child"))).toBe(true);
});

it("retains background output and status", async () => {
  bash.taskManager = new TaskManager();
  const result = await bash.execute(
    { cwd },
    {
      command: "echo done > marker; cat marker; exit 7",
      run_in_background: true,
    },
  );
  expect(result.isError).toBe(false);
  const task = bash.taskManager.list()[0];
  await task.done;
  expect(task.status).toBe("failed");
  expect(task.output).toContain("just-bash");
  expect(task.output).toContain("Exit code 7");
  expect(readFileSync(join(cwd, "marker"), "utf8")).toBe("done\n");
});

it("stops the helper on cancellation or timeout", async () => {
  const controller = new AbortController();
  const command = "sleep 5; touch late";
  const pending = bash.execute(
    {
      cwd,
      abortSignal: controller.signal,
      onOutput: () => {
        controller.abort();
      },
    },
    { command, timeout: 4 },
  );
  expect((await pending).output).toContain("command interrupted");
  expect(
    (await bash.execute({ cwd }, { command, timeout: 1 })).output,
  ).toContain("timed out");
  expect(existsSync(join(cwd, "late"))).toBe(false);
}, 10000);
