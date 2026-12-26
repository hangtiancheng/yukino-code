import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test, type TestContext } from "node:test";

import { release } from "../scripts/release.ts";

const version = "apps/yukino/LATEST";
const browser = "apps/yukino/remote/browser/dist";
const tag = "apps/yukino/v0.1.0";

function repository(t: TestContext) {
  const cwd = mkdtempSync(join(tmpdir(), "yukino-release-"));
  t.after(() => {
    rmSync(cwd, { recursive: true, force: true });
  });
  function git(...args: string[]) {
    return execFileSync("git", args, { cwd, encoding: "utf8" }).trim();
  }
  function write(file: string, content: string) {
    const path = join(cwd, file);
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, content);
  }
  function commit() {
    git("add", ".");
    git("commit", "-qm", "fixture");
  }
  git("init", "-q");
  git("config", "user.name", "Release test");
  git("config", "user.email", "release@example.com");
  git("config", "commit.gpgSign", "false");
  git("config", "tag.gpgSign", "false");
  git("config", "core.hooksPath", "no-hooks");
  write(version, "0.1.0\n");
  write("packages/yukino/package.json", '{"version":"0.1.0"}');
  write(`${browser}/index.html`, '<script src="/app.js"></script>');
  write(`${browser}/app.js`, "export {}");
  commit();
  return { cwd, git, write, commit };
}

await test("preview is read-only and publishing pushes just the annotated module tag", (t) => {
  const { cwd, git, write, commit } = repository(t);
  release(cwd, true);
  assert.equal(git("tag"), "");
  const remote = join(cwd, ".git", "remote.git");
  git("init", "-q", "--bare", remote);
  git("remote", "add", "origin", remote);
  git("config", "push.followTags", "true");
  git("tag", "-a", "other", "-m", "unrelated");
  release(cwd, false);
  release(cwd, false);
  assert.equal(git("--git-dir", remote, "tag"), tag);
  assert.equal(git("--git-dir", remote, "cat-file", "-t", tag), "tag");
  assert.equal(
    git("--git-dir", remote, "rev-list", "-1", tag),
    git("rev-parse", "HEAD"),
  );
  write("change", "next");
  commit();
  assert.throws(() => {
    release(cwd, false);
  }, /different commit/u);
});

await test("rejects uncommitted, inconsistent or unsupported module versions", (t) => {
  const { cwd, write, commit } = repository(t);
  write(version, "0.2.0");
  assert.throws(() => {
    release(cwd, true);
  }, /pending/u);
  commit();
  assert.throws(() => {
    release(cwd, true);
  }, /mismatch/u);
  for (const value of ["v0.2.0", "0.2", "2.0.0", "1.0.0+build"]) {
    write(version, value);
    commit();
    assert.throws(() => {
      release(cwd, true);
    }, /unprefixed Go module version/u);
  }
});

await test("rejects incomplete embedded browser commits", (t) => {
  const { cwd, git, commit } = repository(t);
  git("rm", `${browser}/app.js`);
  commit();
  assert.throws(() => {
    release(cwd, true);
  }, /missing embedded browser asset/iu);
  git("rm", `${browser}/index.html`);
  commit();
  assert.throws(() => {
    release(cwd, true);
  }, /missing embedded browser entry/iu);
});
