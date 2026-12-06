import { closeSync, constants, lstatSync } from "node:fs";
import { dirname } from "node:path";
import { DatabaseSync } from "node:sqlite";

import { DrizzleQueryError, sql } from "drizzle-orm";
import { drizzle, type NodeSQLiteDatabase } from "drizzle-orm/node-sqlite";

import {
  PRIVATE_FILE_MODE,
  SQLITE_BUSY_TIMEOUT_MS,
  SQLITE_PAGE_SIZE,
  SQLITE_SIDECAR_SUFFIXES,
  SQLITE_UNSUPPORTED_SCHEMA_ERROR,
  SQLITE_UNSAFE_FILE_ERROR,
  YUKINO_DATABASE_NAME,
} from "@/storage/constants.js";
import { yukinoPath } from "@/storage/index.js";
import { SQLITE_INITIAL_SCHEMA } from "@/storage/migrations.js";
import { mkdirPrivateSync, openPrivateFileSync } from "@/storage/private.js";

export type SqliteDatabase = Pick<
  NodeSQLiteDatabase,
  | "$count"
  | "delete"
  | "get"
  | "insert"
  | "run"
  | "select"
  | "transaction"
  | "update"
>;

function checkDatabaseFile(path: string) {
  const stat = lstatSync(path, { throwIfNoEntry: false });
  if (
    stat &&
    (!stat.isFile() ||
      stat.nlink !== 1 ||
      (process.getuid && stat.uid !== process.getuid()))
  ) {
    throw new Error(SQLITE_UNSAFE_FILE_ERROR);
  }
  return stat;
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
  mkdirPrivateSync(dirname(path));
  for (const suffix of SQLITE_SIDECAR_SUFFIXES) {
    checkDatabaseFile(path + suffix);
  }
  if (
    !stat ||
    (process.platform !== "win32" && (stat.mode & 0o7777) !== PRIVATE_FILE_MODE)
  ) {
    closeSync(
      openPrivateFileSync(
        path,
        constants.O_RDWR | (create ? constants.O_CREAT : 0),
      ),
    );
  }

  const client = new DatabaseSync(path);
  try {
    const database = drizzle({ client });
    database.run(
      sql`PRAGMA busy_timeout = ${sql.raw(String(SQLITE_BUSY_TIMEOUT_MS))}`,
    );
    database.run(sql`PRAGMA trusted_schema = OFF`);
    database.run(sql`PRAGMA foreign_keys = ON`);
    return operation(database);
  } catch (error) {
    if (error instanceof DrizzleQueryError && error.cause instanceof Error) {
      throw error.cause;
    }
    throw error;
  } finally {
    client.close();
  }
}

function schemaVersion(database: SqliteDatabase): number | undefined {
  return database.get<{ user_version: number }>(sql`PRAGMA user_version`)
    ?.user_version;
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
  return withPrivateDatabase(
    yukinoPath(YUKINO_DATABASE_NAME),
    (database) => {
      const version = schemaVersion(database);
      if (version === 0) {
        database.transaction(
          (transaction) => {
            const current = schemaVersion(transaction);
            if (current === 0) {
              for (const statement of SQLITE_INITIAL_SCHEMA) {
                transaction.run(statement);
              }
              transaction.run(sql`PRAGMA user_version = 1`);
            } else if (current !== 1) {
              throw new Error(SQLITE_UNSUPPORTED_SCHEMA_ERROR);
            }
          },
          { behavior: "immediate" },
        );
      } else if (version !== 1) {
        throw new Error(SQLITE_UNSUPPORTED_SCHEMA_ERROR);
      }
      return operation(database);
    },
    create,
  );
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
