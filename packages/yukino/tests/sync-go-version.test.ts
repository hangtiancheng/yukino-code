import { execFileSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

import { expect, test } from "vitest";

test("the hook stages the Go version from the index, ignoring unstaged edits", ({
  onTestFinished,
}) => {
  const cwd = mkdtempSync(join(tmpdir(), "yukino-version-"));
  onTestFinished(() => {
    rmSync(cwd, { recursive: true, force: true });
  });
  const env = Object.fromEntries(
    Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")),
  );
  const git = (...args: string[]) =>
    execFileSync("git", args, { cwd, env, encoding: "utf8" });
  const sync = () =>
    execFileSync(
      process.execPath,
      [resolve(import.meta.dirname, "../scripts/sync-go-version.ts")],
      { cwd, env, stdio: "pipe" },
    );
  const manifest = join(cwd, "packages/yukino/package.json");
  const latest = join(cwd, "apps/yukino/LATEST");
  git("init", "--quiet");
  mkdirSync(join(cwd, "packages/yukino"), { recursive: true });
  mkdirSync(join(cwd, "apps/yukino"), { recursive: true });
  writeFileSync(latest, "1.0.0\n");
  writeFileSync(manifest, JSON.stringify({ version: "1.1.0-rc.1+test" }));
  git("add", ".");
  writeFileSync(manifest, JSON.stringify({ version: "v2.0.0" }));
  sync();
  expect(readFileSync(latest, "utf8")).toBe("1.1.0-rc.1+test\n");
  expect(git("show", ":apps/yukino/LATEST")).toBe("1.1.0-rc.1+test\n");
  git("add", "packages/yukino/package.json");
  expect(sync).toThrow("Expected an unprefixed semantic version");
  expect(git("show", ":apps/yukino/LATEST")).toBe("1.1.0-rc.1+test\n");
});
