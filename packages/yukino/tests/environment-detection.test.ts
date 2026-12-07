import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  closeLogger,
  initLogger,
  LOG_FILE_EXTENSION,
  LOGS_DIR_NAME,
} from "@/logger/index.js";
import { detectEnvironment } from "@/prompt/builder.js";
import { yukinoPath } from "@/storage/index.js";

let directory: string;
let logPath: string;

beforeEach(() => {
  directory = mkdtempSync(join(tmpdir(), "yukino-environment-"));
  const sessionId = "environment-test";
  logPath = yukinoPath(LOGS_DIR_NAME, sessionId + LOG_FILE_EXTENSION);
  initLogger({
    sessionId,
    mode: "remote",
    skipCleanup: true,
    stdout: true,
  });
});

afterEach(() => {
  closeLogger();
  vi.restoreAllMocks();
  rmSync(directory, { recursive: true, force: true });
});

async function detectQuietly(cwd: string) {
  const stdout = vi.spyOn(process.stdout, "write").mockReturnValue(true);
  const stderr = vi.spyOn(process.stderr, "write").mockReturnValue(true);
  const environment = await detectEnvironment(cwd);
  closeLogger();
  expect(readFileSync(logPath, "utf8")).toBe("");
  expect(stdout).not.toHaveBeenCalled();
  expect(stderr).not.toHaveBeenCalled();
  return environment;
}

function git(...args: string[]) {
  return execFileSync("git", args, {
    cwd: directory,
    stdio: ["ignore", "pipe", "pipe"],
  });
}

describe("environment Git detection", () => {
  it("accepts a non-Git working directory without remote error output", async () => {
    expect(await detectQuietly(directory)).toMatchObject({
      cwd: directory,
      isGitRepo: false,
      gitBranch: "",
    });
  });

  it("accepts a new repository before its first commit without error output", async () => {
    git("init", "-q", "-b", "environment-test");
    expect((await detectQuietly(directory)).isGitRepo).toBe(true);
  });

  it("still detects the branch from a nested working directory", async () => {
    git("init", "-q", "-b", "environment-test");
    git(
      "-c",
      "core.hooksPath=" + join(directory, "no-hooks"),
      "-c",
      "commit.gpgsign=false",
      "-c",
      "user.name=Environment Test",
      "-c",
      "user.email=environment@example.invalid",
      "commit",
      "-q",
      "--allow-empty",
      "-m",
      "initial",
    );
    const cwd = join(directory, "nested workspace");
    mkdirSync(cwd);
    expect(await detectQuietly(cwd)).toMatchObject({
      cwd,
      isGitRepo: true,
      gitBranch: "environment-test",
    });
  });
});
