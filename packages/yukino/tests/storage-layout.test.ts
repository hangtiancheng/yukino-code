import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  readdirSync,
  symlinkSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { sql } from "drizzle-orm";
import { describe, expect, it } from "vitest";

import { FileHistory } from "@/file-history/index.js";
import { recordInput, loadInputTexts } from "@/history/index.js";
import { createPlanPath } from "@/plan-file/index.js";
import {
  getSessionLockPath,
  loadSession,
  listSessions,
  saveMessage,
} from "@/session/index.js";
import { YUKINO_DATABASE_NAME } from "@/storage/constants.js";
import { getYukinoDir, projectKey, yukinoPath } from "@/storage/index.js";
import { projectApprovals, projects } from "@/storage/schema.js";
import { closeYukinoDatabase, withYukinoDatabase } from "@/storage/sqlite.js";
import { TaskStore } from "@/todo/store.js";

describe("global storage", () => {
  it("keeps resume lists isolated by project while sharing prompt history", () => {
    const root = mkdtempSync(join(tmpdir(), "yukino-storage-projects-"));
    try {
      const first = join(root, "first");
      const second = join(root, "second");
      mkdirSync(first);
      mkdirSync(second);
      saveMessage(first, "first-session", {
        role: "user",
        content: "First",
        timestamp: 1,
      });
      saveMessage(second, "second-session", {
        role: "user",
        content: "Second",
        timestamp: 1,
      });
      expect(listSessions(first).map((session) => session.id)).toEqual([
        "first-session",
      ]);
      expect(listSessions(second).map((session) => session.id)).toEqual([
        "second-session",
      ]);
      expect(getSessionLockPath(first, "first-session")).toContain(
        getYukinoDir(),
      );
      recordInput({
        text: "First prompt",
        cwd: first,
        sessionId: "first-session",
        source: "cli",
      });
      recordInput({
        text: "Second prompt",
        cwd: second,
        sessionId: "second-session",
        source: "cli",
      });
      expect(loadInputTexts()).toEqual(["First prompt", "Second prompt"]);
      new FileHistory("first-session");
      new TaskStore("first-session").update(() => ({ nextId: 1, tasks: [] }));
      expect(
        readdirSync(getYukinoDir(), { recursive: true }).filter((file) =>
          String(file).endsWith(".db"),
        ),
      ).toEqual(["yukino.db"]);
      expect(createPlanPath()).toContain(getYukinoDir());
      expect(existsSync(join(first, ".yukino"))).toBe(false);
      expect(existsSync(join(second, ".yukino"))).toBe(false);
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });

  it("initializes SQLite state and reuses a WAL connection", () => {
    const path = yukinoPath(YUKINO_DATABASE_NAME);
    const project = {
      projectKey: "existing",
      cwd: getYukinoDir(),
      createdAt: 1,
    };
    const connection = withYukinoDatabase((database) => {
      database.insert(projects).values(project).run();
      return database;
    }, true);

    expect(withYukinoDatabase((database) => database)).toBe(connection);
    withYukinoDatabase((database) => {
      expect(database.get(sql`PRAGMA journal_mode`)).toEqual({
        journal_mode: "wal",
      });
      expect(database.select().from(projects).all()).toEqual([project]);
      expect(database.select().from(projectApprovals).all()).toEqual([]);
    });
    expect(existsSync(`${path}-wal`)).toBe(true);
    expect(existsSync(`${path}-shm`)).toBe(true);
    closeYukinoDatabase();
    expect(existsSync(`${path}-wal`)).toBe(false);
    expect(existsSync(`${path}-shm`)).toBe(false);
    expect(
      withYukinoDatabase((database) => database.select().from(projects).all()),
    ).toEqual([project]);
  });

  it("does not create a database or session lock for a missing transcript read", () => {
    expect(loadSession(getYukinoDir(), "missing")).toEqual([]);
    expect(existsSync(getYukinoDir())).toBe(false);
  });

  it("uses the same project namespace through a symlink", () => {
    const root = mkdtempSync(join(tmpdir(), "yukino-storage-alias-"));
    try {
      const project = join(root, "project");
      const alias = join(root, "alias");
      mkdirSync(project);
      symlinkSync(project, alias, "dir");
      expect(projectKey(alias)).toBe(projectKey(project));
      expect(getSessionLockPath(alias, "alias-session")).toBe(
        getSessionLockPath(project, "alias-session"),
      );
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });
});
