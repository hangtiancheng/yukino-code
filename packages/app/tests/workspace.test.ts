import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
  mkdtemp,
  mkdir,
  readFile,
  realpath,
  rm,
  symlink,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

import { Workspace } from "@main/workspace.ts";
import type { FileSnapshot } from "@shared/workspace-types.ts";

async function fixture(
  run: (workspace: Workspace, root: string) => Promise<void>,
): Promise<void> {
  const root = await realpath(
    await mkdtemp(join(tmpdir(), "yukino-workspace-")),
  );
  const workspace = new Workspace(root, () => undefined);
  try {
    await run(workspace, root);
  } finally {
    workspace.dispose();
    await rm(root, { recursive: true, force: true });
  }
}

void test("reads and saves text without overwriting concurrent disk changes", async () =>
  fixture(async (workspace, root) => {
    await writeFile(join(root, "hello.ts"), "const hello = 1;\n");
    const initial = await workspace.read("hello.ts");
    await workspace.save("hello.ts", "const hello = 2;\n", initial.revision);
    await writeFile(join(root, "hello.ts"), "agent changed this\n");
    await assert.rejects(
      workspace.save("hello.ts", "stale user draft", initial.revision),
      /modified by the agent/,
    );
    assert.equal(
      await readFile(join(root, "hello.ts"), "utf8"),
      "agent changed this\n",
    );
  }));

void test("blocks traversal and symlinks escaping the workspace", async () =>
  fixture(async (workspace, root) => {
    const outside = await mkdtemp(join(tmpdir(), "yukino-outside-"));
    try {
      await writeFile(join(outside, "secret.txt"), "secret");
      await symlink(outside, join(root, "escape"), "junction");
      assert.equal(
        workspace.projectFilePath(join(root, "escape", "secret.txt")),
        undefined,
      );
      await assert.rejects(
        workspace.read("../outside"),
        /inside the current project/,
      );
      await assert.rejects(
        workspace.read("escape/secret.txt"),
        /inside the current project/,
      );
      await assert.rejects(
        workspace.read("escape/missing/nested.ts"),
        /inside the current project/,
      );
      assert.equal(
        (await workspace.list()).some((entry) => entry.name === "escape"),
        false,
      );
    } finally {
      await rm(outside, { recursive: true, force: true });
    }
  }));

void test("rejects binary and oversized files", async () =>
  fixture(async (workspace, root) => {
    await writeFile(join(root, "binary"), Buffer.from([1, 0, 2]));
    await writeFile(join(root, "large"), "a".repeat(2 * 1024 * 1024 + 1));
    await assert.rejects(workspace.read("binary"), /binary/);
    await assert.rejects(workspace.read("large"), /2 MB/);
  }));

void test("marks Git-ignored files and directories from a nested project", async () =>
  fixture(async (_workspace, root) => {
    const git = (...args: string[]) =>
      execFileSync("git", args, { cwd: root, stdio: "pipe" });
    git("init");
    const project = join(root, "project");
    await mkdir(join(project, "node_modules"), { recursive: true });
    await mkdir(join(project, "dist"));
    await writeFile(join(root, ".gitignore"), "node_modules/\n");
    await writeFile(join(root, ".git", "info", "exclude"), "local.user\n");
    await writeFile(join(project, ".gitignore"), "*.log\n!keep.log\n");
    const ignoredFile =
      process.platform === "win32" ? "build output.log" : "build\noutput.log";
    for (const path of [
      "tracked.log",
      "keep.log",
      ignoredFile,
      "local.user",
      "node_modules/dependency.js",
    ]) {
      await writeFile(join(project, path), "text\n");
    }
    git("add", "-f", "project/tracked.log");
    const nested = new Workspace(project, () => undefined);
    try {
      assert.deepEqual(
        Object.fromEntries(
          (await nested.list()).map(({ name, gitIgnored }) => [
            name,
            gitIgnored,
          ]),
        ),
        {
          ".gitignore": false,
          [ignoredFile]: true,
          dist: false,
          "keep.log": false,
          "local.user": true,
          node_modules: true,
          "tracked.log": false,
        },
      );
      assert.deepEqual(await nested.list("node_modules"), [
        {
          name: "dependency.js",
          path: "node_modules/dependency.js",
          directory: false,
          gitIgnored: true,
        },
      ]);
    } finally {
      nested.dispose();
    }
  }));

void test("keeps pre-edit baseline and emits watcher updates for Agent writes", async () =>
  fixture(async (workspace, root) => {
    await writeFile(join(root, "source.ts"), "before\n");
    workspace.captureBeforeEdit("source.ts");
    const update = new Promise<string[]>((resolve, reject) => {
      const timer = setTimeout(() => {
        reject(new Error("watcher timed out"));
      }, 4000);
      const watcher = new Workspace(root, (paths) => {
        clearTimeout(timer);
        watcher.dispose();
        if (paths) {
          resolve(paths);
        } else {
          reject(new Error("watcher reported no path"));
        }
      });
      watcher.start();
    });
    // Native recursive watchers may register asynchronously on macOS.
    await new Promise((resolve) => setTimeout(resolve, 250));
    await Promise.all([
      writeFile(join(root, "source.ts"), "after\n"),
      writeFile(join(root, "other.ts"), "also changed\n"),
    ]);
    assert.deepEqual((await update).sort(), ["other.ts", "source.ts"]);
    const next = await workspace.read("source.ts");
    assert.equal(next.baseline, "before\n");
    assert.equal(next.content, "after\n");
  }));

void test("uses paths relative to a nested project and supports deleted file diffs", async () =>
  fixture(async (_workspace, root) => {
    const git = (...args: string[]) =>
      execFileSync("git", args, { cwd: root, stdio: "pipe" });
    git("init");
    git("config", "user.email", "test@example.com");
    git("config", "user.name", "Test");
    await mkdir(join(root, "nested"));
    await writeFile(join(root, "nested", "file with spaces.ts"), "committed\n");
    git("add", ".");
    git("commit", "-m", "fixture");
    await writeFile(join(root, "nested", "file with spaces.ts"), "changed\n");
    const nested = new Workspace(join(root, "nested"), () => undefined);
    try {
      assert.deepEqual((await nested.snapshot()).changes, [
        { path: "file with spaces.ts", status: "M" },
      ]);
      assert.equal(
        (await nested.read("file with spaces.ts")).baseline,
        "committed\n",
      );
      await rm(join(root, "nested", "file with spaces.ts"));
      const deleted = await nested.read("file with spaces.ts");
      assert.equal(deleted.deleted, true);
      assert.equal(deleted.baseline, "committed\n");
      assert.equal(deleted.content, "");
      await assert.rejects(
        nested.save(deleted.path, "draft", deleted.revision),
        /deleted/,
      );
    } finally {
      nested.dispose();
    }
  }));

void test("serializes saves so only one editor can use a disk revision", async () =>
  fixture(async (workspace, root) => {
    await writeFile(join(root, "same.ts"), "initial\n");
    const initial = await workspace.read("same.ts");
    const results = await Promise.allSettled([
      workspace.save("same.ts", "first\n", initial.revision),
      workspace.save("same.ts", "second\n", initial.revision),
    ]);
    assert.equal(
      results.filter((result) => result.status === "fulfilled").length,
      1,
    );
    const winner = results.find(
      (result): result is PromiseFulfilledResult<FileSnapshot> =>
        result.status === "fulfilled",
    );
    assert.ok(winner);
    assert.equal(
      await readFile(join(root, "same.ts"), "utf8"),
      winner.value.content,
    );
    const loser = results.find(
      (result): result is PromiseRejectedResult => result.status === "rejected",
    );
    assert.ok(loser);
    assert.ok(loser.reason instanceof Error);
    assert.match(
      loser.reason.message,
      /modified by the agent or another program/,
    );
  }));

void test("SDK file-edit callbacks preserve baselines through an aliased workspace path", async () =>
  fixture(async (workspace, root) => {
    const alias = join(root, "alias");
    await symlink(root, alias, "junction");
    await writeFile(join(root, "unread.ts"), "before\n");
    const unread = join(alias, "unread.ts");
    assert.equal(workspace.projectFilePath(unread), "unread.ts");
    workspace.captureBeforeEdit(unread);
    await writeFile(join(root, "unread.ts"), "after\n");
    assert.equal((await workspace.read("unread.ts")).baseline, "before\n");
    const created = join(alias, "created.ts");
    assert.equal(workspace.projectFilePath(created), "created.ts");
    workspace.captureBeforeEdit(created);
    await writeFile(join(root, "created.ts"), "new file\n");
    assert.equal((await workspace.read("created.ts")).baseline, "");
  }));

void test("reads deleted file diffs after their parent directories are removed", async () =>
  fixture(async (workspace, root) => {
    const git = (...args: string[]) =>
      execFileSync("git", args, { cwd: root, stdio: "pipe" });
    git("init");
    git("config", "user.email", "test@example.com");
    git("config", "user.name", "Test");
    await mkdir(join(root, "removed", "nested"), { recursive: true });
    await writeFile(join(root, "removed", "nested", "file.ts"), "committed\n");
    git("add", ".");
    git("commit", "-m", "fixture");
    await rm(join(root, "removed"), { recursive: true });
    const deleted = await workspace.read("removed/nested/file.ts");
    assert.equal(deleted.deleted, true);
    assert.equal(deleted.baseline, "committed\n");
    assert.equal(deleted.content, "");
    await assert.rejects(
      workspace.save(deleted.path, "draft", deleted.revision),
      /deleted/,
    );
  }));

void test("keeps UTF-8 BOM and CRLF in edits and detects BOM-only conflicts", async () =>
  fixture(async (workspace, root) => {
    const file = join(root, "windows.txt");
    await writeFile(file, "\uFEFFone\r\ntwo\r\n");
    workspace.captureBeforeEdit(file);
    const initial = await workspace.read(file);
    assert.equal(initial.baseline, "\uFEFFone\r\ntwo\r\n");
    const saved = await workspace.save(
      file,
      initial.content.replace("two", "three"),
      initial.revision,
    );
    assert.equal(await readFile(file, "utf8"), "\uFEFFone\r\nthree\r\n");
    await writeFile(file, "one\r\nthree\r\n");
    await assert.rejects(
      workspace.save(file, "stale", saved.revision),
      /modified by the agent/,
    );
  }));

void test("looks up the Git baseline for a workspace starting with whitespace", async () =>
  fixture(async (_workspace, root) => {
    const git = (...args: string[]) =>
      execFileSync("git", args, { cwd: root, stdio: "pipe" });
    git("init");
    const project = join(root, " project");
    await mkdir(project);
    await writeFile(join(project, "file.txt"), "original");
    git("add", ".");
    git(
      "-c",
      "user.name=Test",
      "-c",
      "user.email=test@example.com",
      "commit",
      "-m",
      "initial",
    );
    await writeFile(join(project, "file.txt"), "working");
    const nested = new Workspace(project, () => undefined);
    try {
      assert.equal((await nested.read("file.txt")).baseline, "original");
    } finally {
      nested.dispose();
    }
  }));

void test("refuses text that cannot be reopened without changing the file", async () =>
  fixture(async (workspace, root) => {
    const file = join(root, "original.txt");
    await writeFile(file, "original");
    const { revision } = await workspace.read(file);
    for (const value of ["binary\0data", "truncated\ud800"]) {
      await assert.rejects(workspace.save(file, value, revision), /UTF-8/);
      assert.equal(await readFile(file, "utf8"), "original");
    }
  }));
