import { dirname } from "node:path";

import { and, eq } from "drizzle-orm";

import type { Message } from "@/conversation/index.js";
import {
  BRANCH_SUMMARY,
  SESSION_NOT_FOUND,
  SESSION_RUNTIME_STATE,
  UNKNOWN_SESSION_ENTRY,
  UNSAFE_TOOL_BOUNDARY,
} from "@/session/constants.js";
import {
  extendValidatedSession,
  createSessionHeader,
  countSessionDocumentBytes,
  getDocumentTree,
  getEntryPath,
  getSessionLockPath,
  hydrateMessage,
  makeArtifact,
  messageEntry,
  messageToKeptRecord,
  publishSession,
  getTranscriptIndex,
  readSessionDocument,
  rebuildFromSession,
  serializeDocument,
  SessionConflictError,
  validateDocument,
  type BranchSummaryPayload,
  type RestoredMessage,
  type SessionDocument,
  type SessionEntry,
  type SessionMessage,
  type SessionMetadata,
  type SessionRecord,
  type SessionRuntimeState,
  type SessionTreeNode,
} from "@/session/records.js";
import {
  parseSessionImportStream,
  sessionExportStream,
  sessionImportFileBytes,
  writeSessionExportFile,
  type SessionStreamOptions,
} from "@/session/stream.js";
import {
  buildLocalDiagnostics,
  copySessionDocument,
  parseSessionImport,
  prepareSessionExport,
  renderSessionHtml,
  sessionTransferContext,
  type LocalDiagnosticsOptions,
  type SessionExportOptions,
} from "@/session/transfer.js";
import { validatedIndex } from "@/session/validation.js";
import { mkdirPrivateSync } from "@/storage/private.js";
import { sessions } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";
import { withFileSyncLock } from "@/teams/file-lock.js";
import { contentToText } from "@/utils/index.js";
import { canonicalPath } from "@/utils/paths.js";

export interface SessionCreateOptions {
  persist?: boolean;
}

/** Storage and tree navigation only: never constructs an Agent or starts recorded work. */
export class SessionManager {
  readonly id: string;
  readonly cwd: string;
  readonly persistent: boolean;
  readonly initialInput?: string;
  private document: SessionDocument;

  private constructor(
    cwd: string,
    document: SessionDocument,
    persistent: boolean,
    initialInput?: string,
  ) {
    this.cwd = canonicalPath(cwd);
    this.id = document.header.sessionId;
    this.document = document;
    this.persistent = persistent;
    this.initialInput = initialInput;
  }

  static create(
    cwd: string,
    options: SessionCreateOptions = {},
  ): SessionManager {
    const document = validateDocument(createSessionHeader(), []);
    return SessionManager.publish(cwd, document, options.persist !== false);
  }

  static open(cwd: string, sessionId: string): SessionManager {
    const path = getSessionLockPath(cwd, sessionId);
    const document = withFileSyncLock(path, () => readSessionDocument(path));
    if (!document) {
      throw new Error(SESSION_NOT_FOUND);
    }
    if (document.header.sessionId !== sessionId) {
      throw new Error(
        "Session header identity does not match its storage key.",
      );
    }
    return new SessionManager(cwd, document, true);
  }

  static import(cwd: string, serialized: string): SessionManager {
    // All schema, tree, tool, artifact and size checks precede any filesystem publication.
    const document = parseSessionImport(serialized);
    return SessionManager.publish(cwd, document, true);
  }

  static async importStream(
    cwd: string,
    source: AsyncIterable<Uint8Array>,
    options: SessionStreamOptions = {},
  ): Promise<SessionManager> {
    const document = await parseSessionImportStream(source, options);
    options.signal?.throwIfAborted();
    return SessionManager.publish(cwd, document, true, undefined, options);
  }

  /** Validates in memory; the host must approve destination/trust before publication. */
  static async stageImportStream(
    cwd: string,
    source: AsyncIterable<Uint8Array>,
    options: SessionStreamOptions = {},
  ): Promise<{
    manager: SessionManager;
    publish(): SessionManager;
    discard(): void;
  }> {
    const document = await parseSessionImportStream(source, options);
    options.signal?.throwIfAborted();
    const manager = new SessionManager(cwd, document, false);
    const path = canonicalPath(getSessionLockPath(manager.cwd, manager.id));
    let published: ReturnType<typeof getTranscriptIndex>;
    return {
      manager,
      publish() {
        if (published) {
          throw new Error("Session import has already been published");
        }
        const result = SessionManager.publish(
          cwd,
          document,
          true,
          undefined,
          options,
        );
        published = getTranscriptIndex(path);
        return result;
      },
      discard() {
        const expected = published;
        if (!expected) {
          return;
        }
        withFileSyncLock(path, () => {
          const deleted = withYukinoDatabase(
            (database) =>
              database
                .delete(sessions)
                .where(
                  and(
                    eq(sessions.key, expected.key),
                    eq(sessions.generation, expected.generation),
                    eq(sessions.revision, expected.revision),
                  ),
                )
                .run().changes,
          );
          if (deleted !== 1) {
            throw new Error("Refusing to discard a changed imported session");
          }
        });
        published = undefined;
      },
    };
  }

  static importFile(
    cwd: string,
    filePath: string,
    options: SessionStreamOptions = {},
  ): Promise<SessionManager> {
    return SessionManager.importStream(
      cwd,
      sessionImportFileBytes(filePath, options),
      options,
    );
  }

  private static publish(
    cwd: string,
    document: SessionDocument,
    persistent: boolean,
    input?: string,
    options: SessionStreamOptions = {},
  ): SessionManager {
    options.signal?.throwIfAborted();
    countSessionDocumentBytes(document);
    const manager = new SessionManager(cwd, document, persistent, input);
    if (!persistent) {
      return manager;
    }
    const path = getSessionLockPath(manager.cwd, manager.id);
    mkdirPrivateSync(dirname(path));
    withFileSyncLock(path, () => {
      publishSession(path, document, {
        signal: options.signal,
        cwd: manager.cwd,
      });
    });
    return manager;
  }

  get leafId(): string | null {
    return this.document.leafId;
  }
  get revision(): number {
    return this.document.revision;
  }

  refresh(): void {
    if (!this.persistent) {
      return;
    }
    const path = getSessionLockPath(this.cwd, this.id);
    const document = withFileSyncLock(path, () =>
      readSessionDocument(path, this.document),
    );
    if (document?.header.sessionId !== this.id) {
      throw new Error(SESSION_NOT_FOUND);
    }
    this.document = document;
  }

  get entryCount(): number {
    return this.document.entries.length;
  }

  getEntries(): SessionEntry[] {
    return structuredClone(this.document.entries);
  }
  getTree(): SessionTreeNode[] {
    return getDocumentTree(this.document);
  }
  private path(leafId = this.leafId): SessionEntry[] {
    return getEntryPath(this.document, leafId);
  }
  getActiveEntries(): SessionEntry[] {
    return structuredClone(this.path());
  }
  getMessages(): RestoredMessage[] {
    return rebuildFromSession(this.getTranscript());
  }

  getTranscript(): SessionMessage[] {
    return this.path().map((entry) =>
      hydrateMessage(entry.message, this.document.artifacts),
    );
  }

  getRuntimeState(leafId = this.leafId): SessionRuntimeState | null {
    const entry = this.path(leafId).findLast(
      (item) => item.message.type === SESSION_RUNTIME_STATE,
    );
    return entry?.message.state ? structuredClone(entry.message.state) : null;
  }

  appendRuntimeState(state: SessionRuntimeState): string {
    return this.append({
      role: "system",
      type: SESSION_RUNTIME_STATE,
      content: "",
      timestamp: Date.now() / 1000,
      state,
    });
  }

  append(message: SessionMessage | Message): string {
    const record =
      "timestamp" in message
        ? message
        : { ...messageToKeptRecord(message), timestamp: Date.now() / 1000 };
    const entry = messageEntry(this.document, record);
    this.commit([
      entry,
      {
        type: "active_leaf",
        leafId: entry.entryId,
        revision: entry.revision + 1,
      },
    ]);
    return entry.entryId;
  }

  appendArtifact(bytes: Uint8Array, mimeType: string): string {
    const artifact = makeArtifact(bytes, mimeType, this.revision + 1);
    this.commit([artifact]);
    return artifact.artifactId;
  }

  resolveNavigation(entryId: string | null): {
    leafId: string | null;
    input?: string;
  } {
    const { entries, states } = validatedIndex(this.document);
    let target = entryId;
    let input: string | undefined;
    if (entryId !== null) {
      const entry = entries.get(entryId);
      if (!entry) {
        throw new Error(UNKNOWN_SESSION_ENTRY);
      }
      if (
        entry.message.role === "user" &&
        !entry.message.tool_results?.length &&
        !entry.message.user_bash
      ) {
        target = entry.parentId;
        input = contentToText(entry.message.content);
      }
    }
    if (target !== null && states.get(target)?.pending.size) {
      const children = Map.groupBy(
        this.document.entries,
        (entry) => entry.parentId,
      );
      while (states.get(target)?.pending.size) {
        const next = children.get(target);
        if (next?.length !== 1) {
          throw new Error(UNSAFE_TOOL_BOUNDARY);
        }
        target = next[0].entryId;
      }
    }
    return { leafId: target, ...(input === undefined ? {} : { input }) };
  }

  private assertCompleteLeaf(leafId: string | null): void {
    if (leafId === null) {
      return;
    }
    const state = validatedIndex(this.document).states.get(leafId);
    if (!state) {
      throw new Error(UNKNOWN_SESSION_ENTRY);
    }
    if (state.pending.size) {
      throw new Error(UNSAFE_TOOL_BOUNDARY);
    }
  }

  selectActiveLeaf(leafId: string | null): void {
    this.assertCompleteLeaf(leafId);
    if (this.leafId !== leafId) {
      this.commit([
        { type: "active_leaf", leafId, revision: this.revision + 1 },
      ]);
    }
  }

  navigate(entryId: string | null): { input?: string } {
    const { leafId, input } = this.resolveNavigation(entryId);
    this.selectActiveLeaf(leafId);
    return input === undefined ? {} : { input };
  }

  appendBranchSummary(
    leafId: string | null,
    payload: BranchSummaryPayload,
  ): string {
    this.assertCompleteLeaf(leafId);
    const entry = messageEntry(
      { ...this.document, leafId },
      {
        role: "system",
        type: BRANCH_SUMMARY,
        content: JSON.stringify(payload),
        timestamp: Date.now() / 1000,
      },
    );
    this.commit([
      entry,
      {
        type: "active_leaf",
        leafId: entry.entryId,
        revision: entry.revision + 1,
      },
    ]);
    return entry.entryId;
  }

  setLabel(entryId: string, label: string | null): void {
    this.commit([
      { type: "label", entryId, label, revision: this.revision + 1 },
    ]);
  }
  setName(name: string): void {
    this.setMetadata({ ...this.getMetadata(), name });
  }
  getMetadata(): SessionMetadata {
    return structuredClone(this.document.metadata);
  }
  setMetadata(metadata: SessionMetadata): void {
    this.commit([{ type: "metadata", metadata, revision: this.revision + 1 }]);
  }

  fork(userEntryId: string): SessionManager {
    const entry = validatedIndex(this.document).entries.get(userEntryId);
    if (
      entry?.message.role !== "user" ||
      entry.message.tool_results?.length ||
      entry.message.user_bash
    ) {
      throw new Error("Fork requires an ordinary user entry.");
    }
    const selected = extendValidatedSession(this.document, [
      {
        type: "active_leaf",
        leafId: entry.parentId,
        revision: this.revision + 1,
      },
    ]);
    const portable = prepareSessionExport(
      selected,
      { scope: "active", format: "jsonl" },
      sessionTransferContext(this.cwd, selected, this.persistent),
    );
    return SessionManager.publish(
      this.cwd,
      copySessionDocument(portable, "fork"),
      this.persistent,
      contentToText(entry.message.content),
    );
  }
  clone(): SessionManager {
    const portable = prepareSessionExport(
      this.document,
      { scope: "active", format: "jsonl" },
      sessionTransferContext(this.cwd, this.document, this.persistent),
    );
    return SessionManager.publish(
      this.cwd,
      copySessionDocument(portable, "clone"),
      this.persistent,
    );
  }
  export(options: SessionExportOptions): string {
    options.signal?.throwIfAborted();
    const revision = this.revision;
    this.assertSnapshotRevision(revision);
    const portable = prepareSessionExport(
      this.document,
      options,
      sessionTransferContext(this.cwd, this.document, this.persistent),
    );
    const text =
      options.format === "html"
        ? renderSessionHtml(portable)
        : serializeDocument(portable);
    options.signal?.throwIfAborted();
    this.assertSnapshotRevision(revision);
    return text;
  }

  exportStream(options: SessionExportOptions): AsyncGenerator<Uint8Array> {
    const snapshot = this.document;
    const settings = { ...options };
    settings.signal?.throwIfAborted();
    const revision = snapshot.revision;
    this.assertSnapshotRevision(revision);
    const portable = prepareSessionExport(
      snapshot,
      settings,
      sessionTransferContext(this.cwd, snapshot, this.persistent),
    );
    return sessionExportStream(portable, settings, () => {
      this.assertSnapshotRevision(revision);
    });
  }

  async exportFile(
    filePath: string,
    options: SessionExportOptions,
  ): Promise<void> {
    const revision = this.revision;
    await writeSessionExportFile(
      filePath,
      this.exportStream(options),
      options,
      () => {
        this.assertSnapshotRevision(revision);
      },
    );
  }

  private assertSnapshotRevision(expected: number): void {
    if (this.revision !== expected) {
      throw new SessionConflictError(expected, this.revision);
    }
    if (this.persistent) {
      const path = getSessionLockPath(this.cwd, this.id);
      withFileSyncLock(path, () => {
        const current = readSessionDocument(path, this.document);
        if (current?.header.sessionId !== this.id) {
          throw new Error(SESSION_NOT_FOUND);
        }
        if (current.revision !== expected) {
          throw new SessionConflictError(expected, current.revision);
        }
      });
    }
  }
  diagnostics(options: LocalDiagnosticsOptions = {}): string {
    return buildLocalDiagnostics(this.document, options);
  }

  private commit(records: SessionRecord[]): void {
    if (!this.persistent) {
      this.document = extendValidatedSession(this.document, records);
      return;
    }
    const path = getSessionLockPath(this.cwd, this.id);
    withFileSyncLock(path, () => {
      const current = readSessionDocument(path, this.document);
      if (current?.header.sessionId !== this.id) {
        throw new Error(SESSION_NOT_FOUND);
      }
      if (current.revision !== this.revision) {
        throw new SessionConflictError(this.revision, current.revision);
      }
      this.document = extendValidatedSession(current, records, path);
    });
  }
}
