import { spawn } from "node:child_process";
import { mkdirSync, statSync, symlinkSync, realpathSync } from "node:fs";
import { dirname, join } from "node:path";

import { eq } from "drizzle-orm";
import { describe, expect, it } from "vitest";

import { MAX_HISTORY_ENTRIES } from "@/history/constants.js";
import {
  getCommandUsage,
  listProjects,
  loadInputs,
  loadInputTexts,
  recordInput,
  registerProject,
} from "@/history/index.js";
import {
  getYukinoDir,
  projectKey,
  YUKINO_DATABASE_NAME,
  yukinoPath,
} from "@/storage/index.js";
import { inputs } from "@/storage/schema.js";
import { withPrivateDatabase } from "@/storage/sqlite.js";

describe("activity history", () => {
  it("retains duplicate input events while deduplicating consecutive display texts", () => {
    const first = recordInput({
      text: "continue",
      cwd: process.cwd(),
      sessionId: "one",
      source: "cli",
    });
    const second = recordInput({
      text: "continue",
      cwd: process.cwd(),
      sessionId: "two",
      source: "ws",
    });
    expect(first.id).not.toBe(second.id);
    expect(loadInputs().map((entry) => entry.sessionId)).toEqual([
      "one",
      "two",
    ]);
    expect(loadInputTexts()).toEqual(["continue"]);
    expect(listProjects()).toHaveLength(1);
    expect(listProjects()[0]).toMatchObject({
      projectKey: projectKey(process.cwd()),
      cwd: process.cwd(),
    });
  });

  it("prunes old inputs without losing cumulative command usage or projects", () => {
    const options = {
      text: "/help",
      cwd: process.cwd(),
      sessionId: null,
      source: "cli" as const,
      commandName: "help",
    };
    const first = recordInput(options);
    const project = listProjects()[0];
    withPrivateDatabase(yukinoPath(YUKINO_DATABASE_NAME), (database) => {
      database
        .update(inputs)
        .set({ seq: MAX_HISTORY_ENTRIES })
        .where(eq(inputs.id, first.id))
        .run();
      database
        .insert(inputs)
        .values({
          seq: 1,
          id: "27777860-d1a4-4ce8-a82e-ece866303979",
          timestamp: 0,
          cwd: process.cwd(),
          source: "cli",
          text: "old prompt",
        })
        .run();
    });
    const second = recordInput(options);
    expect(loadInputs()).toEqual([first, second]);
    expect(getCommandUsage().help).toEqual({
      usageCount: 2,
      lastUsedAt: second.timestamp,
    });
    expect(listProjects()).toEqual([project]);
  });

  it("canonicalizes aliases and registers projects even without submitted input", () => {
    const root = dirname(getYukinoDir());
    const project = join(root, "project");
    const alias = join(root, "alias");
    mkdirSync(project);
    symlinkSync(project, alias, "dir");
    registerProject(alias);
    registerProject(project);
    expect(listProjects()).toHaveLength(1);
    expect(listProjects()[0].cwd).toBe(realpathSync(project));
    expect(loadInputs()).toEqual([]);
    expect(statSync(yukinoPath(YUKINO_DATABASE_NAME)).mode & 0o777).toBe(0o600);
  });

  it("preserves transactions from concurrent processes on first use", async () => {
    const home = dirname(getYukinoDir());
    const source = `import { recordInput } from './src/history/index.ts'; for (let i = 0; i < 20; i++) { recordInput({ text: '/help', cwd: process.cwd(), sessionId: null, source: 'sdk', commandName: 'help' }); }`;
    const run = () =>
      new Promise<void>((resolve, reject) => {
        const child = spawn(
          process.execPath,
          ["--import", "tsx", "--input-type=module", "-e", source],
          {
            cwd: process.cwd(),
            env: { ...process.env, HOME: home },
            stdio: ["ignore", "ignore", "pipe"],
          },
        );
        let stderr = "";
        child.stderr.on("data", (chunk: Buffer) => {
          stderr += chunk.toString();
        });
        child.on("error", reject);
        child.on("exit", (code) => {
          if (code === 0) {
            resolve();
          } else {
            reject(new Error(stderr));
          }
        });
      });
    await Promise.all([run(), run(), run()]);
    expect(getCommandUsage().help.usageCount).toBe(60);
    expect(loadInputs()).toHaveLength(60);
  });
});
