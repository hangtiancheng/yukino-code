import { closeSync, writeFileSync } from "node:fs";
import { readdir, stat, unlink } from "node:fs/promises";
import { join } from "node:path";

import pino, { type Logger, type LoggerOptions } from "pino";

import {
  DEFAULT_NAME_SEGMENT,
  LOG_EXPIRY_DAYS,
  LOG_FILE_EXTENSION,
  LOG_LEVEL,
  LOGS_DIR_NAME,
  SILENT_LOG_LEVEL,
  UNSAFE_NAME_SEGMENT_PATTERN,
} from "@/logger/constants.js";
import {
  INVALID_SESSION_ID_ERROR,
  SESSION_ID_RE,
} from "@/storage/constants.js";
import { yukinoPath } from "@/storage/index.js";
import { openPrivateFileSync } from "@/storage/private.js";

export * from "@/logger/constants.js";

/** Execution mode, written into the base field of every log entry. */
type LoggerMode = "terminal" | "remote" | "teammate";

/** Options for initLogger. Named to avoid clashing with pino's LoggerOptions. */
interface InitLoggerOptions {
  /** Session identifier used in the filename and each log record. */
  sessionId: string;
  /** Execution mode. */
  mode: LoggerMode;
  /** Skip expired log cleanup on initialization. */
  skipCleanup?: boolean;
  /** Mirror JSONL to stdout for remote mode. */
  stdout?: boolean;
}

let currentLogger: Logger | null = null;
let currentFile: { fd: number } | null = null;

/** Sanitize a filename segment to prevent path traversal (member names, etc.). */
export function sanitizeNameSegment(name: string): string {
  const cleaned = name.replace(UNSAFE_NAME_SEGMENT_PATTERN, "_");
  return cleaned || DEFAULT_NAME_SEGMENT;
}

export function initLogger(opts: InitLoggerOptions): Logger {
  if (!SESSION_ID_RE.test(opts.sessionId)) {
    throw new Error(INVALID_SESSION_ID_ERROR);
  }
  closeLogger();
  const directory = yukinoPath(LOGS_DIR_NAME);
  const filename = opts.sessionId + LOG_FILE_EXTENSION;
  const file = { fd: openPrivateFileSync(join(directory, filename), "a") };
  currentFile = file;

  const { stdout } = opts;
  const development = process.env.NODE_ENV === "development";
  const destination = {
    write(payload: string) {
      if (currentFile !== file) {
        return;
      }
      try {
        writeFileSync(file.fd, payload);
      } catch {
        // Diagnostic write failures must not interrupt the caller.
      }
      if (stdout) {
        process.stdout.write(payload);
      } else if (development) {
        // Ink intercepts console calls and redraws around the log line.
        console.error(payload.trimEnd());
      }
    },
  };

  const pinoOpts: LoggerOptions = {
    level: LOG_LEVEL,
    base: { sessionId: opts.sessionId, mode: opts.mode },
    serializers: { err: errSerializer },
  };

  currentLogger = pino(pinoOpts, destination);
  if (!opts.skipCleanup) {
    void cleanExpiredLogs(directory, filename).catch(() => undefined);
  }

  return currentLogger;
}

function getLogger(): Logger | null {
  return currentLogger;
}

export function closeLogger(): void {
  currentLogger = null;
  const file = currentFile;
  currentFile = null;
  if (file) {
    closeSync(file.fd);
  }
}

async function cleanExpiredLogs(
  directory: string,
  activeFilename: string,
): Promise<void> {
  const cutoff = Date.now() - LOG_EXPIRY_DAYS * 24 * 60 * 60 * 1000;
  const entries = await readdir(directory, { withFileTypes: true });
  for (const entry of entries) {
    if (
      !entry.isFile() ||
      entry.name === activeFilename ||
      !entry.name.endsWith(LOG_FILE_EXTENSION)
    ) {
      continue;
    }
    const path = join(directory, entry.name);
    try {
      if ((await stat(path)).mtimeMs < cutoff) {
        await unlink(path);
      }
    } catch {
      // Another process may already have removed the file.
    }
  }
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
