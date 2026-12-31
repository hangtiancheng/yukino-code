export const YUKINO_DIR_NAME = ".yukino";
export const SESSIONS_DIR_NAME = "sessions";
export const ARTIFACTS_DIR_NAME = "artifacts";
export const PROJECTS_DIR_NAME = "projects";

export const SESSION_ID_RE = /^[A-Za-z0-9_-]+$/u;
export const INVALID_SESSION_ID_ERROR = "Invalid session ID";

export const PRIVATE_DIR_MODE = 0o700;
export const PRIVATE_FILE_MODE = 0o600;
export const PRIVATE_STATE_NOT_FILE_ERROR =
  "Private state must be a regular file with a single link";
export const SQLITE_BUSY_TIMEOUT_MS = 5_000;
export const SQLITE_BUSY = 5;
export const SQLITE_WAL_RETRY_INTERVAL_MS = 25;
export const SQLITE_WAL_UNAVAILABLE_ERROR = "SQLite WAL unavailable";
export const SQLITE_HEADER_SIZE = 100n;
export const SQLITE_PAGE_SIZE = 16;
export const SQLITE_SCHEMA_VERSION = 2;
export const SQLITE_UNSUPPORTED_SCHEMA_ERROR =
  "Unsupported SQLite storage schema";
export const SQLITE_DATABASE_REPLACED_ERROR =
  "SQLite database was replaced or truncated while open. Restart Yukino to reopen it.";
export const SQLITE_ROLLBACK_SUFFIX = "-journal";
export const SQLITE_SIDECAR_SUFFIXES = [SQLITE_ROLLBACK_SUFFIX, "-wal", "-shm"];
export const SQLITE_UNSAFE_FILE_ERROR =
  "SQLite storage requires a regular, unlinked file owned by the current user.";

export const PUBLIC_STATE_SEGMENTS = new Set([
  "worktrees",
  "skills",
  "agents",
  "prompts",
  "AGENTS.md",
]);

export const WRITE_STALLED_ERROR = "File write made no progress";

export const YUKINO_DATABASE_NAME = "yukino.db";
