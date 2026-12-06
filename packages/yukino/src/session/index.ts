import { eq } from "drizzle-orm";
import { LRUCache } from "lru-cache";

import {
  listProjects,
  registerProject,
  type InputEntry,
} from "@/history/index.js";
import { createChildLogger } from "@/logger/index.js";
import {
  COMPACT_BOUNDARY,
  FIRST_MESSAGE_PREVIEW_CHARS,
  INPUT_SESSION_MISMATCH,
  SESSION_LIST_CACHE_ENTRIES,
} from "@/session/constants.js";
import {
  appendTranscriptMessage,
  getEntryPath,
  getSessionLockPath,
  hydrateMessage,
  readSessionDocument,
  type CompactBoundaryPayload,
  type SessionEntry,
  type SessionMessage,
  type SessionMetadata,
} from "@/session/records.js";
import { getSessionsDir, projectKey, sessionPath } from "@/storage/index.js";
import { sessions as sessionIndex } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";
import { TRANSCRIPT_FILENAME } from "@/subagent/constants.js";
import { withFileSyncLock } from "@/teams/file-lock.js";
import { contentToText } from "@/utils/index.js";
import { canonicalPath } from "@/utils/paths.js";

export * from "@/session/actions.js";
export * from "@/session/branch-summary.js";
export * from "@/session/constants.js";
export * from "@/session/file-operations.js";
export * from "@/session/lease.js";
export * from "@/session/maintenance.js";
export * from "@/session/manager.js";
export * from "@/session/organization.js";
export * from "@/session/prompts.js";
export * from "@/session/records.js";
export * from "@/session/restoration.js";
export * from "@/session/stream.js";
export * from "@/session/transfer.js";

export interface SavedUserMessage extends SessionMessage {
  entryId: string;
}
export interface SessionInfo {
  id: string;
  firstMessage: string;
  messageCount: number;
  size: number;
  modTime: Date;
  lastUserMessageTime: Date | null;
  metadata: SessionMetadata;
  error?: string;
}
export interface ProjectSessionInfo extends SessionInfo {
  cwd: string;
  projectKey: string;
}
const log = createChildLogger({ module: "session" });
const sessionListCache = new LRUCache<
  string,
  { signature: string; info: SessionInfo }
>({
  max: SESSION_LIST_CACHE_ENTRIES,
});

export function saveMessage(
  cwd: string,
  sessionId: string,
  message: SessionMessage,
): string {
  const entryId = appendTranscriptMessage(
    getSessionLockPath(cwd, sessionId),
    message,
  );
  registerProject(cwd);
  return entryId;
}
export function saveUserMessage(
  cwd: string,
  sessionId: string,
  input: InputEntry,
  message: Omit<SessionMessage, "role" | "timestamp" | "user_input">,
): SavedUserMessage {
  if (input.cwd !== canonicalPath(cwd) || input.sessionId !== sessionId) {
    throw new Error(INPUT_SESSION_MISMATCH);
  }
  const record: SessionMessage = {
    ...message,
    role: "user",
    timestamp: input.timestamp / 1000,
    user_input: { id: input.id, timestamp: input.timestamp },
  };
  return { ...record, entryId: saveMessage(cwd, sessionId, record) };
}
export function saveTranscriptMessage(
  filePath: string,
  message: SessionMessage,
  expectedRevision?: number,
): string {
  return appendTranscriptMessage(filePath, message, expectedRevision);
}
export function saveCompactBoundary(
  cwd: string,
  sessionId: string,
  payload: CompactBoundaryPayload,
): string {
  const entryId = saveTranscriptCompactBoundary(
    getSessionLockPath(cwd, sessionId),
    payload,
  );
  registerProject(cwd);
  return entryId;
}
export function saveTranscriptCompactBoundary(
  filePath: string,
  payload: CompactBoundaryPayload,
): string {
  return appendTranscriptMessage(filePath, {
    role: "system",
    type: COMPACT_BOUNDARY,
    timestamp: Date.now() / 1000,
    content: JSON.stringify(payload),
  });
}
export function loadSession(cwd: string, sessionId: string): SessionMessage[] {
  return loadTranscript(getSessionLockPath(cwd, sessionId));
}
export function loadSubagentTranscript(sessionId: string): SessionMessage[] {
  return loadTranscript(sessionPath(sessionId, TRANSCRIPT_FILENAME));
}
export function loadTranscript(filePath: string): SessionMessage[] {
  return withFileSyncLock(filePath, () => {
    const document = readSessionDocument(filePath);
    return document
      ? getEntryPath(document).map((entry) =>
          hydrateMessage(entry.message, document.artifacts),
        )
      : [];
  });
}
export function loadSessionForResume(
  cwd: string,
  sessionId: string,
): SessionMessage[] {
  return loadSession(cwd, sessionId);
}
/** Raw immutable entries, including inactive branches and pre-compaction history. */
export function loadSessionEntries(
  cwd: string,
  sessionId: string,
): SessionEntry[] {
  const path = getSessionLockPath(cwd, sessionId);
  return withFileSyncLock(path, () =>
    structuredClone(readSessionDocument(path)?.entries ?? []),
  );
}

export function listSessions(cwd: string): SessionInfo[] {
  const directory = canonicalPath(getSessionsDir(cwd));
  const rows =
    withYukinoDatabase((database) =>
      database
        .select()
        .from(sessionIndex)
        .where(eq(sessionIndex.directory, directory))
        .all(),
    ) ?? [];
  const sessions: SessionInfo[] = [];
  for (const row of rows) {
    const { key: path, sessionId: id } = row;
    const base = { id, size: row.size, modTime: new Date(row.modifiedAt) };
    const signature = `${row.generation}:${row.revision}`;
    try {
      const info = withFileSyncLock(path, (): SessionInfo | null => {
        const cached = sessionListCache.get(path);
        if (cached?.signature === signature) {
          return structuredClone(cached.info);
        }
        try {
          const document = readSessionDocument(path);
          if (!document) {
            return null;
          }
          let firstMessage: string | undefined;
          let messageCount = 0;
          let lastInput: number | undefined;
          for (const { message } of getEntryPath(document)) {
            if (message.type) {
              continue;
            }
            messageCount++;
            if (message.role !== "user" || message.tool_results?.length) {
              continue;
            }
            if (firstMessage === undefined && message.content.length) {
              firstMessage = contentToText(message.content).slice(
                0,
                FIRST_MESSAGE_PREVIEW_CHARS,
              );
            }
            if (
              message.user_input &&
              (lastInput === undefined ||
                message.user_input.timestamp > lastInput)
            ) {
              lastInput = message.user_input.timestamp;
            }
          }
          const info = {
            ...base,
            firstMessage: firstMessage ?? "",
            messageCount,
            lastUserMessageTime:
              lastInput === undefined ? null : new Date(lastInput),
            metadata: document.metadata,
          };
          sessionListCache.set(path, { signature, info });
          return structuredClone(info);
        } catch (error) {
          log.error({ err: error, filePath: path }, "Session is unavailable");
          return {
            ...base,
            firstMessage: "",
            messageCount: 0,
            lastUserMessageTime: null,
            metadata: {},
            error: error instanceof Error ? error.message : "Invalid session",
          };
        }
      });
      if (info) {
        sessions.push(info);
      }
    } catch (error) {
      log.error({ err: error, filePath: path }, "Session listing failed");
    }
  }
  return sessions.sort(compareSessions);
}
function compareSessions(a: SessionInfo, b: SessionInfo): number {
  return (
    (b.lastUserMessageTime?.getTime() ?? -1) -
      (a.lastUserMessageTime?.getTime() ?? -1) || a.id.localeCompare(b.id)
  );
}
export function listProjectSessions(cwd: string): ProjectSessionInfo[] {
  cwd = canonicalPath(cwd);
  const key = projectKey(cwd);
  return listSessions(cwd).map((session) => ({
    ...session,
    cwd,
    projectKey: key,
  }));
}
export function listAllSessions(): ProjectSessionInfo[] {
  const sessions = listProjects().flatMap((project) =>
    listSessions(project.cwd).map((session) => ({
      ...session,
      cwd: project.cwd,
      projectKey: project.projectKey,
    })),
  );
  return sessions.sort(
    (a, b) => compareSessions(a, b) || a.projectKey.localeCompare(b.projectKey),
  );
}
