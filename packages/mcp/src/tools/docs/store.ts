import {
  closeSync,
  constants,
  fchmodSync,
  fstatSync,
  lstatSync,
  mkdirSync,
  openSync,
} from "node:fs";
import { createRequire as nodeCreateRequire } from "node:module";
import path from "node:path";
import type * as NodeSqlite from "node:sqlite";
import type { DatabaseSync as Database } from "node:sqlite";

import type { Embedder } from "./embedder.js";

import type { IndexConfig } from "@/shared/config.js";
import { logger } from "@/shared/logger.js";

const BUSY_TIMEOUT_MS = 5_000;

const SCHEMA_VERSION = "1";
const VECTOR_REVISION_KEY = "vector_revision";

const SQLITE_BUSY = 5;

export interface VectorCache {
  revision: string | null;
  dim: number;
  ids: string[];
  matrix: Float32Array;
}

const nodeRequire = nodeCreateRequire(import.meta.url);

function loadSqlite(): typeof NodeSqlite {
  // eslint-disable-next-line @typescript-eslint/consistent-type-assertions
  return nodeRequire("node:sqlite") as typeof NodeSqlite;
}

export interface DocsContext {
  db: Database;
  embedder: Embedder;
  index: IndexConfig;
  cache: VectorCache | null;
}

const SCHEMA = `
CREATE TABLE IF NOT EXISTS meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
) STRICT;

CREATE TABLE IF NOT EXISTS sources (
  source TEXT PRIMARY KEY,
  hash   TEXT NOT NULL
) STRICT;

CREATE TABLE IF NOT EXISTS chunks (
  id         TEXT PRIMARY KEY,
  source     TEXT NOT NULL,
  content    TEXT NOT NULL,
  metadata   TEXT NOT NULL,
  created_at TEXT NOT NULL,
  vector     BLOB NOT NULL
) STRICT;

CREATE INDEX IF NOT EXISTS chunks_source_idx ON chunks(source);
`;

export function isBusyError(err: unknown): boolean {
  return (
    err instanceof Error &&
    "errcode" in err &&
    (err as { errcode?: unknown }).errcode === SQLITE_BUSY
  );
}

export function readMeta(db: Database, key: string): string | null {
  const row = db.prepare("SELECT value FROM meta WHERE key = ?").get(key) as
    { value?: unknown } | undefined;
  return typeof row?.value === "string" ? row.value : null;
}

export function writeMeta(db: Database, key: string, value: string): void {
  db.prepare(
    "INSERT INTO meta(key, value) VALUES(?, ?) " +
      "ON CONFLICT(key) DO UPDATE SET value = excluded.value",
  ).run(key, value);
}

export function readVectorRevision(db: Database): string | null {
  return readMeta(db, VECTOR_REVISION_KEY);
}

export function updateVectorIndex<T>(ctx: DocsContext, work: () => T): T {
  ctx.db.exec("BEGIN IMMEDIATE");
  try {
    const result = work();
    ctx.db
      .prepare(
        "INSERT INTO meta(key, value) VALUES (?, '1') " +
          "ON CONFLICT(key) DO UPDATE SET value = CAST(value AS INTEGER) + 1",
      )
      .run(VECTOR_REVISION_KEY);
    ctx.db.exec("COMMIT");
    return result;
  } catch (err) {
    try {
      ctx.db.exec("ROLLBACK");
    } catch {}
    throw err;
  }
}

function assertPrivateDatabaseFile(filePath: string): void {
  const stat = lstatSync(filePath, { throwIfNoEntry: false });
  if (
    stat &&
    (!stat.isFile() ||
      stat.nlink !== 1 ||
      (process.getuid && stat.uid !== process.getuid()))
  ) {
    throw new Error(
      "SQLite storage requires a regular, unlinked file owned by the current user.",
    );
  }
}

function prepareDatabaseFile(filePath: string): void {
  mkdirSync(path.dirname(filePath), { recursive: true, mode: 0o700 });
  for (const suffix of ["", "-journal", "-wal", "-shm"]) {
    assertPrivateDatabaseFile(filePath + suffix);
  }
  const fd = openSync(
    filePath,
    constants.O_RDWR |
      constants.O_CREAT |
      constants.O_NOFOLLOW |
      constants.O_NONBLOCK,
    0o600,
  );
  try {
    const stat = fstatSync(fd);
    if (
      !stat.isFile() ||
      stat.nlink !== 1 ||
      (process.getuid && stat.uid !== process.getuid())
    ) {
      throw new Error(
        "SQLite storage requires a regular, unlinked file owned by the current user.",
      );
    }
    if (process.platform !== "win32" && (stat.mode & 0o777) !== 0o600) {
      fchmodSync(fd, 0o600);
    }
  } finally {
    closeSync(fd);
  }
}

export function openStore(index: IndexConfig): Database {
  if (index.dbPath !== ":memory:") {
    prepareDatabaseFile(index.dbPath);
  }
  const { DatabaseSync } = loadSqlite();
  const db = new DatabaseSync(index.dbPath, { timeout: BUSY_TIMEOUT_MS });
  try {
    db.exec("PRAGMA journal_mode = WAL");
    db.exec("PRAGMA synchronous = NORMAL");
    db.exec("PRAGMA trusted_schema = OFF");
    db.exec(SCHEMA);
  } catch (err) {
    db.close();
    throw err;
  }
  return db;
}

export function closeStore(db: Database): void {
  try {
    db.close();
  } catch {}
}

export async function ensureSchema(ctx: DocsContext): Promise<void> {
  const dim = (await ctx.embedder.embedText("dimension probe")).length;
  if (dim === 0) {
    throw new Error("Embedding provider returned an empty vector.");
  }

  const expectedDim = String(dim);
  const isCurrent = () =>
    readMeta(ctx.db, "schema_version") === SCHEMA_VERSION &&
    readMeta(ctx.db, "dim") === expectedDim;
  if (isCurrent()) {
    return;
  }

  const initialized = updateVectorIndex(ctx, () => {
    if (isCurrent()) {
      return false;
    }
    const storedDim = readMeta(ctx.db, "dim");
    if (storedDim !== null && storedDim !== expectedDim) {
      logger.warn(
        { storedDim, dim },
        "index dimension mismatch, wiping and rebuilding the index",
      );
    }
    ctx.db.exec("DELETE FROM chunks");
    ctx.db.exec("DELETE FROM sources");
    writeMeta(ctx.db, "schema_version", SCHEMA_VERSION);
    writeMeta(ctx.db, "dim", expectedDim);
    return true;
  });
  if (initialized) {
    logger.info({ dim, path: ctx.index.dbPath }, "vector index created");
  }
}
