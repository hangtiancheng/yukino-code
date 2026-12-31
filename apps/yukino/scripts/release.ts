import { execFileSync } from "node:child_process";
import { parseArgs } from "node:util";

import { valid } from "semver";
import { z } from "zod";

import { outputs, root } from "./generated-file.ts";

export function release(cwd: string, dryRun: boolean): void {
  function git(...args: string[]): string {
    return execFileSync("git", args, { cwd, encoding: "utf8" }).trim();
  }

  const commit = git("rev-parse", "HEAD");
  const version = git("show", `${commit}:${outputs.version}`);
  if (!/^[01]\./u.test(version) || valid(version) !== version) {
    throw new Error(
      `Expected an unprefixed Go module version with major 0 or 1 in ${outputs.version}`,
    );
  }
  const manifest = "packages/yukino/package.json";
  const cli = z
    .object({ version: z.string() })
    .parse(JSON.parse(git("show", `${commit}:${manifest}`)));
  if (cli.version !== version) {
    throw new Error(
      `Version mismatch with ${manifest}. Run pnpm sync:go and commit the result.`,
    );
  }

  const browser = "apps/yukino/remote/browser/dist";
  if (git("status", "--porcelain", "--", outputs.version, browser)) {
    throw new Error(
      "Commit pending version and browser changes before releasing",
    );
  }
  const files = new Set(
    git("ls-tree", "-r", "--name-only", commit, "--", browser).split("\n"),
  );
  const index = `${browser}/index.html`;
  if (!files.has(index)) {
    throw new Error(`Missing embedded browser entry in HEAD: ${index}`);
  }
  const html = git("show", `${commit}:${index}`);
  for (const [, path] of html.matchAll(/(?:src|href)="(\/[^"]+)"/gu)) {
    if (!files.has(browser + path)) {
      throw new Error(`Missing embedded browser asset in HEAD: ${path}`);
    }
  }

  const tag = `apps/yukino/v${version}`;
  const ref = `refs/tags/${tag}`;
  const exists = git("tag", "--list", tag) !== "";
  if (exists && git("rev-parse", `${ref}^{commit}`) !== commit) {
    throw new Error(`${tag} already points to a different commit`);
  }
  if (dryRun) {
    console.log(
      `Would ${exists ? "reuse" : "create"} ${tag} at ${commit} and push it to origin`,
    );
    return;
  }
  if (!exists) {
    git("tag", "-a", tag, "-m", `Yukino Go v${version}`, commit);
  }
  execFileSync("git", ["push", "--no-follow-tags", "origin", `${ref}:${ref}`], {
    cwd,
    stdio: "inherit",
  });
}

if (import.meta.main) {
  try {
    const { values } = parseArgs({
      options: { "dry-run": { type: "boolean" } },
    });
    release(root, values["dry-run"] ?? false);
  } catch (error) {
    console.error(error instanceof Error ? error.message : error);
    process.exitCode = 1;
  }
}
