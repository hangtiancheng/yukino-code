// Root logger singleton: initLogger() / closeLogger(), plus the module-level
// `logger` export and the createChildLogger() factory.
//

import { lt, sql } from "drizzle-orm";
import pino, { type Logger, type LoggerOptions } from "pino";

import {
  DEFAULT_NAME_SEGMENT,
  LOG_EXPIRY_DAYS,
  LOG_LEVEL,
  SILENT_LOG_LEVEL,
  UNSAFE_NAME_SEGMENT_PATTERN,
} from "@/logger/constants.js";
import { logEntries } from "@/storage/schema.js";
import { withYukinoDatabase, type SqliteDatabase } from "@/storage/sqlite.js";

export * from "@/logger/constants.js";

/** Execution mode, written into the base field of every log entry. */
type LoggerMode = "terminal" | "remote" | "teammate";

/** Options for initLogger. Named to avoid clashing with pino's LoggerOptions. */
interface InitLoggerOptions {
  /** Session identifier included in each log record. */
  sessionId: string;
  /** Execution mode. */
  mode: LoggerMode;
  /** Subprocess passes true to skip expired-log cleanup (avoid multi-process races). */
  skipCleanup?: boolean;
  /**
   * Mirror JSONL to stdout in addition to the log database. Only safe in remote
   * mode (UI owns stdout). Lets users watch logs
   * live or pipe them through pino-pretty.
   */
  stdout?: boolean;
}

let currentLogger: Logger | null = null;

/** Sanitize a filename segment to prevent path traversal (member names, etc.). */
export function sanitizeNameSegment(name: string): string {
  const cleaned = name.replace(UNSAFE_NAME_SEGMENT_PATTERN, "_");
  return cleaned || DEFAULT_NAME_SEGMENT;
}

function prepareLogInsert(database: SqliteDatabase) {
  return database
    .insert(logEntries)
    .values({
      sessionId: sql.placeholder("sessionId"),
      timestamp: sql.placeholder("timestamp"),
      payload: sql.placeholder("payload"),
    })
    .prepare();
}

const logInserts = new WeakMap<
  SqliteDatabase,
  ReturnType<typeof prepareLogInsert>
>();

export function initLogger(opts: InitLoggerOptions): Logger {
  withYukinoDatabase(() => undefined, true);
  const destination = {
    write(payload: string) {
      try {
        withYukinoDatabase((database) => {
          let insert = logInserts.get(database);
          if (!insert) {
            insert = prepareLogInsert(database);
            logInserts.set(database, insert);
          }
          insert.run({
            sessionId: opts.sessionId,
            timestamp: Date.now(),
            payload: payload.trimEnd(),
          });
        }, true);
      } catch {
        // Diagnostic write failures must not interrupt the caller.
      }
    },
  };

  const pinoOpts: LoggerOptions = {
    level: LOG_LEVEL,
    base: { sessionId: opts.sessionId, mode: opts.mode },
    serializers: { err: errSerializer },
  };

  if (opts.stdout) {
    // Explicit per-stream level: multistream would otherwise filter each
    // stream at its own default ("info"), ignoring the logger level.
    currentLogger = pino(
      pinoOpts,
      pino.multistream([
        { stream: destination, level: LOG_LEVEL },
        { stream: process.stdout, level: LOG_LEVEL },
      ]),
    );
  } else {
    currentLogger = pino(pinoOpts, destination);
  }

  // Main-process startup: clean expired logs.
  if (!opts.skipCleanup) {
    try {
      const cutoff = Date.now() - LOG_EXPIRY_DAYS * 24 * 60 * 60 * 1000;
      withYukinoDatabase((database) =>
        database
          .delete(logEntries)
          .where(lt(logEntries.timestamp, cutoff))
          .run(),
      );
    } catch {
      // Cleanup failure is non-fatal.
    }
  }

  return currentLogger;
}

function getLogger(): Logger | null {
  return currentLogger;
}

export function closeLogger(): void {
  currentLogger = null;
}

// A real silent pino logger used as the Proxy target for the global logger
// and pre-init child loggers. Its methods are only reached before
// initLogger(); afterwards every access is forwarded to the current logger.
// Using a real Logger instance as the target gives the correct return type
// without type assertions.
const silentFallback = pino(
  { level: SILENT_LOG_LEVEL },
  { write: () => undefined },
);

/**
 * Global logger export. Modules can import and use it at file top level:
 * ```ts
 * import { logger } from "@/logger/index.js";
 * logger.warn({ module: "app" }, "something looks off");
 * ```
 * Before initLogger(), calls fall back to the silent target (pre-init logs
 * are discarded; startup errors should use console.error directly).
 */
export const logger: Logger = new Proxy(silentFallback, {
  get(_target, prop, receiver) {
    const current = getLogger();
    const target = current ?? _target;
    // Reflect.get returns `any`; annotate unknown so typeof narrows correctly.
    const value: unknown = Reflect.get(target, prop, receiver);
    if (typeof value === "function") {
      const bound: unknown = value.bind(target);
      return bound;
    }
    return value;
  },
  set(_target, prop, value) {
    // Route writes (e.g. logger.level = ...) to the live logger; without
    // this trap they would silently land on the silent fallback.
    return Reflect.set(getLogger() ?? _target, prop, value);
  },
});

/**
 * Create a module-level child logger. Each module calls this at file top,
 * with bindings holding static fields like { module: "session" }.
 *
 * Returns a Proxy that forwards every access to the current root logger's
 * child, so it stays valid across initLogger() calls. The child pino
 * instance is cached and only rebuilt when the root logger changes,
 * avoiding redundant pino.child() allocations on every log call.
 */
export function createChildLogger(bindings: { module: string }): Logger {
  let cachedChild: Logger | null = null;
  let cachedLogger: Logger | null = null;

  const resolveChild = (): Logger | null => {
    const current = getLogger();
    if (!current) {
      return null;
    }
    if (cachedChild === null || cachedLogger !== current) {
      cachedChild = current.child(bindings);
      cachedLogger = current;
    }
    return cachedChild;
  };

  return new Proxy(silentFallback, {
    get(_target, prop, receiver) {
      const target = resolveChild() ?? _target;
      // Reflect.get returns `any`; annotate unknown so typeof narrows correctly.
      const value: unknown = Reflect.get(target, prop, receiver);
      if (typeof value === "function") {
        const bound: unknown = value.bind(target);
        return bound;
      }
      return value;
    },
    set(_target, prop, value) {
      return Reflect.set(resolveChild() ?? _target, prop, value);
    },
  });
}

function safeStringify(value: unknown): string {
  if (typeof value === "string") {
    return value;
  }
  try {
    const json = JSON.stringify(value);
    if (json !== undefined) {
      return json;
    }
  } catch {
    // Circular structure or throwing toJSON — fall through.
  }
  try {
    return String(value);
  } catch {
    return Object.prototype.toString.call(value);
  }
}

function errSerializer(err: unknown): unknown {
  try {
    return err instanceof Error
      ? pino.stdSerializers.errWithCause(err)
      : { message: safeStringify(err), value: err };
  } catch {
    return { message: safeStringify(err) };
  }
}
