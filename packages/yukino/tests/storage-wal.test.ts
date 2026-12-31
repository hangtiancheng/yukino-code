import { once } from "node:events";
import { DatabaseSync, StatementSync } from "node:sqlite";
import { Worker } from "node:worker_threads";

import { sql } from "drizzle-orm";
import { expect, it, vi } from "vitest";

import {
  SQLITE_BUSY_TIMEOUT_MS,
  YUKINO_DATABASE_NAME,
} from "@/storage/constants.js";
import { yukinoPath } from "@/storage/index.js";
import { withPrivateDatabase, withYukinoDatabase } from "@/storage/sqlite.js";

async function withWriter(delay: number, check: (path: string) => void) {
  const path = yukinoPath(YUKINO_DATABASE_NAME);
  withPrivateDatabase(
    path,
    (db) => {
      db.run(sql`CREATE TABLE probe(x INTEGER)`);
    },
    true,
  );
  const writer = new Worker(
    `
      const { parentPort, workerData } = require("node:worker_threads");
      const { DatabaseSync } = require("node:sqlite");
      const db = new DatabaseSync(workerData);
      db.exec("BEGIN IMMEDIATE");
      parentPort.once("message", delay => setTimeout(() => {
        db.exec("ROLLBACK");
        db.close();
      }, delay));
      parentPort.postMessage("ready");
    `,
    { eval: true, workerData: path },
  );
  try {
    await once(writer, "message");
    writer.postMessage(delay);
    check(path);
  } finally {
    await writer.terminate();
  }
}

function checkWalConnection() {
  withYukinoDatabase((database) => {
    expect(database.get(sql`PRAGMA journal_mode`)).toEqual({
      journal_mode: "wal",
    });
    expect(database.get(sql`PRAGMA busy_timeout`)).toEqual({
      timeout: SQLITE_BUSY_TIMEOUT_MS,
    });
  }, true);
}

it("retries the WAL switch while a writer holds a reserved lock", async () => {
  await withWriter(150, checkWalConnection);
});

it("shares the WAL timeout across a writer and a remaining reader", async () => {
  await withWriter(SQLITE_BUSY_TIMEOUT_MS / 4, (path) => {
    const reader = new DatabaseSync(path);
    try {
      reader.exec("BEGIN; SELECT * FROM probe");
      const start = performance.now();
      expect(checkWalConnection).toThrow(
        expect.objectContaining({ errcode: 5 }),
      );
      const elapsed = performance.now() - start;
      expect(elapsed).toBeGreaterThanOrEqual(SQLITE_BUSY_TIMEOUT_MS);
      expect(elapsed).toBeLessThan(SQLITE_BUSY_TIMEOUT_MS + 1000);
    } finally {
      reader.close();
    }
    checkWalConnection();
  });
});

it("rejects a journal mode that stays unchanged after requesting WAL", () => {
  const get = vi
    .spyOn(StatementSync.prototype, "get")
    .mockReturnValueOnce({ journal_mode: "delete" });
  try {
    expect(checkWalConnection).toThrow("SQLite WAL unavailable");
  } finally {
    get.mockRestore();
  }
});
