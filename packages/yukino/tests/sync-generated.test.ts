import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  appendFileSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

import { expect, test } from "vitest";

test("generated Go artifacts come from the index and preserve unstaged edits", ({
  onTestFinished,
}) => {
  const root = resolve(import.meta.dirname, "../../..");
  const cwd = mkdtempSync(join(tmpdir(), "yukino staged assets "));
  onTestFinished(() => {
    rmSync(cwd, { recursive: true, force: true });
  });
  const env = Object.fromEntries(
    Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")),
  );
  const git = (...args: string[]) =>
    execFileSync("git", args, { cwd, env, encoding: "utf8" });
  const run = (script: string, ...args: string[]) =>
    execFileSync(
      process.execPath,
      [`apps/yukino/scripts/${script}.ts`, ...args],
      { cwd, env, stdio: "pipe" },
    );
  const stage = () => run("stage-generated");
  const check = () => run("sync-generated", "--check");
  const manifest = "packages/yukino/package.json";
  const latest = "apps/yukino/LATEST";
  const vm = "apps/yukino/internal/js_vm";
  const openai = "packages/yukino/src/llm/openai.ts";
  const source = "packages/yukino/src/code-mode/snippets.ts";
  git("init", "--quiet");
  for (const path of [
    ".gitattributes",
    "package.json",
    "apps/yukino/scripts",
    "packages/mcp/scripts",
    ...["packages/yukino", "packages/mcp"].flatMap((pkg) =>
      ["package.json", "tsconfig.json", "src"].map((file) => join(pkg, file)),
    ),
  ]) {
    cpSync(join(root, path), join(cwd, path), {
      recursive: true,
      filter: (file) => !file.endsWith("/dist"),
    });
  }
  const changeVersion = (version: string) => {
    const contents = readFileSync(join(root, manifest), "utf8");
    writeFileSync(
      join(cwd, manifest),
      contents.replace(/"version": "[^"]+"/u, `"version": "${version}"`),
    );
  };
  mkdirSync(join(cwd, vm), { recursive: true });
  writeFileSync(join(cwd, latest), "1.0.0\n");
  changeVersion("1.1.0-rc.1+test");
  appendFileSync(join(cwd, openai), "\n// staged\n");
  writeFileSync(join(cwd, vm, "prelude.js"), "stale");
  git("add", ".");
  for (const dir of [".", "packages/yukino", "packages/mcp"]) {
    const installed = join(root, dir, "node_modules");
    if (existsSync(installed)) {
      symlinkSync(installed, join(cwd, dir, "node_modules"), "junction");
    }
  }
  changeVersion("v2.0.0");
  appendFileSync(join(cwd, openai), "// unstaged\n");
  appendFileSync(join(cwd, source), "throw new Error('unstaged');\n");
  stage();
  expect(git("show", `:${latest}`)).toBe("1.1.0-rc.1+test\n");
  expect(git("show", `:${vm}/prelude.js`)).toContain("__codeModeCall");
  expect(
    git("show", ":apps/yukino/llm/testdata/openai-expected.json"),
  ).toContain(
    createHash("sha256")
      .update(git("show", `:${openai}`))
      .digest("hex"),
  );
  expect(git("show", ":apps/mcp/internal/tools/contracts.json")).toContain(
    '"create_app"',
  );
  expect(readFileSync(join(cwd, manifest), "utf8")).toContain('"v2.0.0"');
  git("add", manifest);
  expect(stage).toThrow("Expected an unprefixed semantic version");
  git("restore", "--", openai, source);
  changeVersion("1.1.0-rc.1+test");
  git("add", manifest);
  check();
  appendFileSync(join(cwd, openai), "// stale hash\n");
  expect(check).toThrow("openai-expected.json");
  git("restore", "--", openai);
  writeFileSync(join(cwd, vm, "quickjs.wasm"), "broken");
  expect(check).toThrow("quickjs.wasm");
  expect(readFileSync(join(cwd, vm, "quickjs.wasm"), "utf8")).toBe("broken");
  git("add", `${vm}/quickjs.wasm`);
  writeFileSync(join(cwd, vm, "quickjs.wasm"), "local edit");
  expect(stage).toThrow("Unstaged edits");
  expect(git("show", `:${vm}/quickjs.wasm`)).toBe("broken");
  expect(readFileSync(join(cwd, vm, "quickjs.wasm"), "utf8")).toBe(
    "local edit",
  );
});
