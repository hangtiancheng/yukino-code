import { closeSync, constants, lstatSync, type BigIntStats } from "node:fs";
import { createRequire } from "node:module";
import { dirname } from "node:path";

import { DrizzleQueryError, sql } from "drizzle-orm";
import type * as DrizzleSQLite from "drizzle-orm/node-sqlite";

import {
  PRIVATE_FILE_MODE,
  PRIVATE_DIR_MODE,
  SQLITE_BUSY,
  SQLITE_BUSY_TIMEOUT_MS,
  SQLITE_DATABASE_REPLACED_ERROR,
  SQLITE_HEADER_SIZE,
  SQLITE_PAGE_SIZE,
  SQLITE_SCHEMA_VERSION,
  SQLITE_SIDECAR_SUFFIXES,
  SQLITE_UNSUPPORTED_SCHEMA_ERROR,
  SQLITE_UNSAFE_FILE_ERROR,
  SQLITE_WAL_RETRY_INTERVAL_MS,
  SQLITE_WAL_UNAVAILABLE_ERROR,
  YUKINO_DATABASE_NAME,
} from "@/storage/constants.js";
import { yukinoPath } from "@/storage/index.js";
import { SQLITE_STORAGE_SCHEMA } from "@/storage/migrations.js";
import { mkdirPrivateSync, openPrivateFileSync } from "@/storage/private.js";

export type SqliteDatabase = Pick<
  DrizzleSQLite.NodeSQLiteDatabase,
  | "$count"
  | "delete"
  | "get"
  | "insert"
  | "run"
  | "select"
  | "transaction"
  | "update"
>;

const requireStorage = createRequire(import.meta.url);

function checkDatabaseFile(path: string) {
  const stat = lstatSync(path, { bigint: true, throwIfNoEntry: false });
  if (
    stat &&
    (!stat.isFile() ||
      stat.nlink !== 1n ||
      (process.getuid && stat.uid !== BigInt(process.getuid())))
  ) {
    throw new Error(SQLITE_UNSAFE_FILE_ERROR);
  }
  return stat;
}

function checkSidecars(path: string): void {
  for (const suffix of SQLITE_SIDECAR_SUFFIXES) {
    checkDatabaseFile(path + suffix);
  }
}

function hasMode(stat: BigIntStats, mode: number): boolean {
  return process.platform === "win32" || (stat.mode & 0o7777n) === BigInt(mode);
}

function openDatabase(
  path: string,
  stat: BigIntStats | undefined,
  create: boolean,
) {
  mkdirPrivateSync(dirname(path));
  checkSidecars(path);
  if (!stat || !hasMode(stat, PRIVATE_FILE_MODE)) {
    closeSync(
      openPrivateFileSync(
        path,
        constants.O_RDWR | (create ? constants.O_CREAT : 0),
      ),
    );
  }

  const { DatabaseSync } = process.getBuiltinModule("node:sqlite");
  // eslint-disable-next-line @typescript-eslint/consistent-type-assertions
  const { drizzle } = requireStorage(
    "drizzle-orm/node-sqlite",
  ) as typeof DrizzleSQLite;
  const client = new DatabaseSync(path);
  try {
    client.exec(`PRAGMA busy_timeout = ${String(SQLITE_BUSY_TIMEOUT_MS)};
      PRAGMA trusted_schema = OFF;
      PRAGMA foreign_keys = ON`);
    return { client, database: drizzle({ client }) };
  } catch (error) {
    client.close();
    throw error;
  }
}

function switchToWal(client: ReturnType<typeof openDatabase>["client"]): void {
  // Some lock upgrades bypass SQLite's busy handler. Use one deadline for all locks.
  const deadline = performance.now() + SQLITE_BUSY_TIMEOUT_MS;
  client.exec("PRAGMA busy_timeout = 0");
  let sleeper: Int32Array | undefined;
  for (;;) {
    try {
      const mode = client
        .prepare("PRAGMA journal_mode = WAL")
        .get()?.journal_mode;
      if (mode !== "wal") {
        throw new Error(SQLITE_WAL_UNAVAILABLE_ERROR);
      }
      break;
    } catch (error) {
      if (
        !(error instanceof Error) ||
        !("errcode" in error) ||
        typeof error.errcode !== "number" ||
        (error.errcode & 0xff) !== SQLITE_BUSY
      ) {
        throw error;
      }
      sleeper ??= new Int32Array(
        new SharedArrayBuffer(Int32Array.BYTES_PER_ELEMENT),
      );
      Atomics.wait(
        sleeper,
        0,
        0,
        Math.min(SQLITE_WAL_RETRY_INTERVAL_MS, deadline - performance.now()),
      );
      if (performance.now() >= deadline) {
        throw error;
      }
    }
  }
  client.exec(`PRAGMA busy_timeout = ${String(SQLITE_BUSY_TIMEOUT_MS)}`);
}

function runOperation<T>(
  database: SqliteDatabase,
  operation: (db: SqliteDatabase) => T,
): T {
  try {
    return operation(database);
  } catch (error) {
    if (error instanceof DrizzleQueryError && error.cause instanceof Error) {
      throw error.cause;
    }
    throw error;
  }
}

export function withPrivateDatabase<T>(
  path: string,
  operation: (database: SqliteDatabase) => T,
  create = false,
): T | undefined {
  const stat = checkDatabaseFile(path);
  if (!stat && !create) {
    return undefined;
  }
  const { client, database } = openDatabase(path, stat, create);
  try {
    return runOperation(database, operation);
  } finally {
    client.close();
  }
}

function initializeSchema(database: SqliteDatabase): void {
  const version = (connection: SqliteDatabase) =>
    connection.get<{ user_version: number }>(sql`PRAGMA user_version`)
      ?.user_version;
  if (version(database) === SQLITE_SCHEMA_VERSION) {
    return;
  }
  database.transaction(
    (transaction) => {
      const current = version(transaction);
      if (current === SQLITE_SCHEMA_VERSION) {
        return;
      }
      if (current !== 0) {
        throw new Error(SQLITE_UNSUPPORTED_SCHEMA_ERROR);
      }
      for (const statement of SQLITE_STORAGE_SCHEMA) {
        transaction.run(statement);
      }
      transaction.run(
        sql.raw(`PRAGMA user_version = ${String(SQLITE_SCHEMA_VERSION)}`),
      );
    },
    { behavior: "immediate" },
  );
}

let active:
  | (ReturnType<typeof openDatabase> & { path: string; stat: BigIntStats })
  | undefined;

export function closeYukinoDatabase(): void {
  active?.client.close();
  active = undefined;
}

export function withYukinoDatabase<T>(
  operation: (database: SqliteDatabase) => T,
  create: true,
): T;
export function withYukinoDatabase<T>(
  operation: (database: SqliteDatabase) => T,
  create?: boolean,
): T | undefined;
export function withYukinoDatabase<T>(
  operation: (database: SqliteDatabase) => T,
  create = false,
): T | undefined {
  const path = yukinoPath(YUKINO_DATABASE_NAME);
  if (active && active.path !== path) {
    closeYukinoDatabase();
  }
  const root = lstatSync(dirname(path), {
    bigint: true,
    throwIfNoEntry: false,
  });
  if (
    root &&
    (!root.isDirectory() ||
      (process.getuid && root.uid !== BigInt(process.getuid())))
  ) {
    throw new Error(SQLITE_UNSAFE_FILE_ERROR);
  }
  const stat = checkDatabaseFile(path);
  if (active) {
    if (
      active.stat.dev !== stat?.dev ||
      active.stat.ino !== stat.ino ||
      stat.size < SQLITE_HEADER_SIZE
    ) {
      throw new Error(SQLITE_DATABASE_REPLACED_ERROR);
    }
    checkSidecars(path);
    if (root && !hasMode(root, PRIVATE_DIR_MODE)) {
      mkdirPrivateSync(dirname(path));
    }
    if (hasMode(stat, PRIVATE_FILE_MODE)) {
      return runOperation(active.database, operation);
    }
    closeYukinoDatabase();
  }
  if (!stat && !create) {
    return undefined;
  }
  const connection = openDatabase(path, stat, create);
  try {
    const opened = checkDatabaseFile(path);
    if (!opened) {
      throw new Error(SQLITE_DATABASE_REPLACED_ERROR);
    }
    const { client, database } = connection;
    switchToWal(client);
    client.exec("PRAGMA synchronous = FULL");
    runOperation(database, initializeSchema);
    active = { ...connection, path, stat: opened };
  } catch (error) {
    connection.client.close();
    throw error;
  }
  return runOperation(active.database, operation);
}

export function* scanSqliteRows<T>(
  page: (after: number | undefined, limit: number) => T[],
  key: (row: T) => number,
): Generator<T> {
  let after: number | undefined;
  for (;;) {
    const rows = page(after, SQLITE_PAGE_SIZE);
    yield* rows;
    const last = rows.at(-1);
    if (rows.length < SQLITE_PAGE_SIZE || last === undefined) {
      return;
    }
    after = key(last);
  }
}
