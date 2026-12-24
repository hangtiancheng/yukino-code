#!/usr/bin/env node

import { loadEnvFile } from "node:process";

import { runPnpm } from "./run-pnpm.ts";

const platforms: Record<string, string> = {
  win: "win32",
  mac: "darwin",
  linux: "linux",
};
const target = process.argv[2];
const cwd = new URL("../", import.meta.url);

if (!target) {
  await runPnpm(["build:unpack"], cwd);
} else {
  if (target !== "all" && !Object.hasOwn(platforms, target)) {
    throw new Error("Expected win, mac, linux, or all");
  }
  try {
    loadEnvFile(new URL(".env", cwd));
  } catch (error) {
    if (!(
      error instanceof Error &&
      "code" in error &&
      error.code === "ENOENT"
    )) {
      throw error;
    }
  }
  if (!process.env.GITHUB_TOKEN && !process.env.GH_TOKEN) {
    throw new Error("Set GITHUB_TOKEN or GH_TOKEN to publish a GitHub release");
  }

  await runPnpm(["build:workspace"], cwd);
  await runPnpm(["typecheck"], cwd);
  const selected =
    target === "all" ? Object.values(platforms) : [platforms[target]];
  for (const platform of selected) {
    await runPnpm(
      ["exec", "electron-forge", "release", `--platform=${platform}`],
      cwd,
    );
  }
}
