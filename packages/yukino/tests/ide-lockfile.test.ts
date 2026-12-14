import { mkdirSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join, parse } from "node:path";

import { afterEach, expect, it, vi } from "vitest";

import { detectIde } from "@/vscode/lockfile.js";

afterEach(() => {
  vi.unstubAllEnvs();
});

it("matches a filesystem root and ignores invalid IDE port names", async () => {
  const home = homedir();
  vi.stubEnv("CLAUDE_CONFIG_DIR", home);
  vi.stubEnv("CLAUDE_CODE_SSE_PORT", undefined);
  const directory = join(home, "ide");
  mkdirSync(directory, { recursive: true });
  for (const name of ["0", "65536", "5000bad", "12345"]) {
    writeFileSync(
      join(directory, name + ".lock"),
      JSON.stringify({ transport: "ws", workspaceFolders: [parse(home).root] }),
    );
  }
  expect((await detectIde(home))?.port).toBe(12345);
});
