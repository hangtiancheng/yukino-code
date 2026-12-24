CREATE TABLE projects (
      projectKey TEXT PRIMARY KEY,
      cwd TEXT NOT NULL,
      createdAt INTEGER NOT NULL
    ) STRICT;
CREATE TABLE inputs (
      seq INTEGER PRIMARY KEY,
      id TEXT NOT NULL UNIQUE,
      timestamp INTEGER NOT NULL,
      cwd TEXT NOT NULL,
      sessionId TEXT,
      source TEXT NOT NULL,
      text TEXT NOT NULL,
      commandName TEXT
    ) STRICT;
CREATE TABLE command_usage (
      name TEXT PRIMARY KEY,
      usageCount INTEGER NOT NULL,
      lastUsedAt INTEGER NOT NULL
    ) STRICT;
CREATE TABLE contexts (
    projectKey TEXT NOT NULL,
    id TEXT NOT NULL,
    sessionId TEXT NOT NULL,
    PRIMARY KEY (projectKey, id)
  ) STRICT;
CREATE INDEX contexts_by_session ON contexts (projectKey, sessionId);
CREATE TABLE project_approvals (
    projectKey TEXT NOT NULL,
    tool TEXT NOT NULL,
    pattern TEXT NOT NULL,
    PRIMARY KEY (projectKey, tool, pattern)
  ) STRICT, WITHOUT ROWID;
CREATE TABLE credentials (
    key TEXT PRIMARY KEY,
    payload TEXT NOT NULL
  ) STRICT;
CREATE TABLE trust_grants (
    identity TEXT PRIMARY KEY,
    cwd TEXT NOT NULL,
    fingerprint TEXT NOT NULL
  ) STRICT;
CREATE TABLE sessions (
    key TEXT PRIMARY KEY,
    directory TEXT NOT NULL,
    sessionId TEXT NOT NULL,
    generation TEXT NOT NULL,
    revision INTEGER NOT NULL CHECK (revision >= 0),
    size INTEGER NOT NULL CHECK (size > 0),
    modifiedAt INTEGER NOT NULL
  ) STRICT;
CREATE INDEX sessions_by_directory ON sessions (directory, sessionId);
CREATE TABLE session_records (
    key TEXT NOT NULL REFERENCES sessions (key) ON DELETE CASCADE,
    revision INTEGER NOT NULL CHECK (revision >= 0),
    payload BLOB NOT NULL,
    PRIMARY KEY (key, revision)
  ) STRICT;
CREATE TABLE task_board (
    sessionId TEXT PRIMARY KEY,
    payload TEXT NOT NULL
  ) STRICT;
CREATE TABLE file_history (
    sessionId TEXT PRIMARY KEY,
    payload TEXT NOT NULL
  ) STRICT;
CREATE TABLE background_tasks (
    sessionId TEXT NOT NULL,
    id TEXT NOT NULL,
    payload TEXT NOT NULL,
    PRIMARY KEY (sessionId, id)
  ) STRICT;
CREATE TABLE roster (
    team TEXT PRIMARY KEY,
    namespace TEXT NOT NULL,
    payload TEXT NOT NULL
  ) STRICT;
CREATE INDEX roster_by_namespace ON roster (namespace);
CREATE TABLE shared_task_board (
    team TEXT PRIMARY KEY,
    payload TEXT NOT NULL
  ) STRICT;
CREATE TABLE mailbox (
    seq INTEGER PRIMARY KEY,
    team TEXT NOT NULL,
    recipient TEXT NOT NULL,
    read INTEGER NOT NULL DEFAULT 0 CHECK (read IN (0, 1)),
    payload TEXT NOT NULL
  ) STRICT;
CREATE INDEX mailbox_by_recipient_status ON mailbox (team, recipient, read, seq);
CREATE TABLE workflow_metadata (
    directory TEXT NOT NULL,
    runId TEXT NOT NULL,
    request TEXT,
    state TEXT,
    PRIMARY KEY (directory, runId)
  ) STRICT;
CREATE TABLE workflow_journal (
    directory TEXT NOT NULL,
    runId TEXT NOT NULL,
    seq INTEGER NOT NULL,
    payload TEXT NOT NULL,
    PRIMARY KEY (directory, runId, seq)
  ) STRICT;
