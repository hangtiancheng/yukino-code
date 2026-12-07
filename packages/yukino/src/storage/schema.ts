import { sql } from "drizzle-orm";
import {
  blob,
  check,
  index,
  integer,
  primaryKey,
  sqliteTable,
  text,
} from "drizzle-orm/sqlite-core";

export const projects = sqliteTable("projects", {
  projectKey: text().primaryKey(),
  cwd: text().notNull(),
  createdAt: integer().notNull(),
});

export const inputs = sqliteTable("inputs", {
  seq: integer().primaryKey(),
  id: text().notNull().unique(),
  timestamp: integer().notNull(),
  cwd: text().notNull(),
  sessionId: text(),
  source: text().notNull(),
  text: text({ mode: "json" }).$type<string>().notNull(),
  commandName: text({ mode: "json" }).$type<string>(),
});

export const commandUsage = sqliteTable("command_usage", {
  name: text({ mode: "json" }).$type<string>().primaryKey(),
  usageCount: integer().notNull(),
  lastUsedAt: integer().notNull(),
});

export const contexts = sqliteTable(
  "contexts",
  {
    projectKey: text().notNull(),
    id: text().notNull(),
    sessionId: text().notNull(),
  },
  (table) => [
    primaryKey({ columns: [table.projectKey, table.id] }),
    index("contexts_by_session").on(table.projectKey, table.sessionId),
  ],
);

export const trustGrants = sqliteTable("trust_grants", {
  identity: text().primaryKey(),
  cwd: text().notNull(),
  fingerprint: text().notNull(),
});

export const projectApprovals = sqliteTable(
  "project_approvals",
  {
    projectKey: text().notNull(),
    tool: text().notNull(),
    pattern: text({ mode: "json" }).$type<string>().notNull(),
  },
  (table) => [
    primaryKey({ columns: [table.projectKey, table.tool, table.pattern] }),
  ],
);

export const credentials = sqliteTable("credentials", {
  key: text().primaryKey(),
  payload: text().notNull(),
});

export const sessions = sqliteTable(
  "sessions",
  {
    key: text().primaryKey(),
    directory: text().notNull(),
    sessionId: text().notNull(),
    generation: text().notNull(),
    revision: integer().notNull(),
    size: integer().notNull(),
    modifiedAt: integer().notNull(),
  },
  (table) => [
    index("sessions_by_directory").on(table.directory, table.sessionId),
  ],
);

export const sessionRecords = sqliteTable(
  "session_records",
  {
    key: text()
      .notNull()
      .references(() => sessions.key, { onDelete: "cascade" }),
    revision: integer().notNull(),
    payload: blob({ mode: "buffer" }).notNull(),
  },
  (table) => [
    primaryKey({ columns: [table.key, table.revision] }),
    check("session_revision", sql`${table.revision} >= 0`),
  ],
);

export const logEntries = sqliteTable(
  "log_entries",
  {
    seq: integer().primaryKey(),
    sessionId: text().notNull(),
    timestamp: integer().notNull(),
    payload: text().notNull(),
  },
  (table) => [index("log_entries_by_timestamp").on(table.timestamp)],
);

export const taskBoard = sqliteTable("task_board", {
  sessionId: text().primaryKey(),
  payload: text().notNull(),
});

export const fileHistory = sqliteTable("file_history", {
  sessionId: text().primaryKey(),
  payload: text().notNull(),
});

export const backgroundTasks = sqliteTable(
  "background_tasks",
  {
    sessionId: text().notNull(),
    id: text().notNull(),
    payload: text().notNull(),
  },
  (table) => [primaryKey({ columns: [table.sessionId, table.id] })],
);

export const roster = sqliteTable(
  "roster",
  {
    team: text().primaryKey(),
    namespace: text().notNull(),
    payload: text().notNull(),
  },
  (table) => [index("roster_by_namespace").on(table.namespace)],
);

export const sharedTaskBoard = sqliteTable("shared_task_board", {
  team: text().primaryKey(),
  payload: text().notNull(),
});

export const mailbox = sqliteTable(
  "mailbox",
  {
    seq: integer().primaryKey(),
    team: text().notNull(),
    recipient: text().notNull(),
    read: integer({ mode: "boolean" }).notNull().default(false),
    payload: text().notNull(),
  },
  (table) => [
    check("mailbox_read", sql`${table.read} IN (0, 1)`),
    index("mailbox_by_recipient_status").on(
      table.team,
      table.recipient,
      table.read,
      table.seq,
    ),
  ],
);

export const workflowMetadata = sqliteTable(
  "workflow_metadata",
  {
    directory: text().notNull(),
    runId: text().notNull(),
    request: text(),
    state: text(),
  },
  (table) => [primaryKey({ columns: [table.directory, table.runId] })],
);

export const workflowJournal = sqliteTable(
  "workflow_journal",
  {
    directory: text().notNull(),
    runId: text().notNull(),
    seq: integer().notNull(),
    payload: text().notNull(),
  },
  (table) => [
    primaryKey({ columns: [table.directory, table.runId, table.seq] }),
  ],
);
