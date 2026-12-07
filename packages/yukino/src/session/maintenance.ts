import { createHash, randomBytes } from "node:crypto";
import {
  lstatSync,
  readdirSync,
  renameSync,
  rmdirSync,
  unlinkSync,
} from "node:fs";
import {
  basename,
  dirname,
  isAbsolute,
  join,
  relative,
  resolve,
} from "node:path";

import { and, eq, inArray } from "drizzle-orm";
import { z } from "zod";

import { FILE_HISTORY_DIR_NAME } from "@/file-history/constants.js";
import { MCP_RESOURCE_ARTIFACT_DIR } from "@/mcp/constants.js";
import {
  MAX_JSON_DEPTH,
  MAX_JSON_REFERENCES,
  MAX_SESSION_DATABASE_BYTES,
  SESSION_MAINTENANCE_CONFIRMATION,
  SESSION_MAINTENANCE_LIMIT,
  SESSION_MAINTENANCE_MAX_BYTES,
  SESSION_MAINTENANCE_MAX_FILES,
  SESSION_MAINTENANCE_OPERATIONS,
  SESSION_MAINTENANCE_REFERENCED,
  SESSION_MAINTENANCE_STALE,
  SESSION_MAINTENANCE_SUFFIX,
  SESSION_MAINTENANCE_UNKNOWN,
  SESSION_MAINTENANCE_VERSION,
  SESSION_NOT_FOUND,
  SESSION_STORAGE_CHANGED,
  SHA256_RE,
} from "@/session/constants.js";
import {
  assertNoSessionRunLeasesUnderLock,
  assertSessionStoragePath,
  inspectSessionStoragePath,
  SessionStorageFingerprintSchema,
  sessionStorageIdentity,
  withSessionStorageLock,
  type SessionStorageFingerprint,
  type SessionStorageIdentity,
  type SessionStorageTarget,
} from "@/session/lease.js";
import type { SessionManager } from "@/session/manager.js";
import {
  extendValidatedSession,
  assertBoundedJson,
  decodeArtifact,
  getSessionArtifactsDir,
  readSessionDocument,
  SessionConflictError,
  type SessionDocument,
  type SessionMetadata,
} from "@/session/records.js";
import {
  ARTIFACTS_DIR_NAME,
  SESSIONS_DIR_NAME,
  SESSION_ID_RE,
} from "@/storage/constants.js";
import { getYukinoDir } from "@/storage/index.js";
import { mkdirPrivateSync } from "@/storage/private.js";
import {
  backgroundTasks,
  contexts,
  fileHistory,
  taskBoard,
  sessions,
} from "@/storage/schema.js";
import { withYukinoDatabase, type SqliteDatabase } from "@/storage/sqlite.js";
import { TRANSCRIPT_FILENAME } from "@/subagent/constants.js";
import { SPILL_DIR_NAME } from "@/tool-result/constants.js";
import { canonicalPath, isPathWithin } from "@/utils/paths.js";

const PlanBodySchema = z.strictObject({
  version: z.literal(SESSION_MAINTENANCE_VERSION),
  cwd: z.string().min(1),
  storageRoot: z.string().min(1),
  projectKey: z.string().regex(SHA256_RE),
  sessionId: z.string().regex(SESSION_ID_RE),
  revision: z.number().int().nonnegative().max(Number.MAX_SAFE_INTEGER),
  operation: z.enum(SESSION_MAINTENANCE_OPERATIONS),
  transcriptBytes: z.number().int().nonnegative(),
  roots: z
    .array(z.string().min(1))
    .max(SESSION_MAINTENANCE_MAX_FILES)
    .readonly(),
  paths: z
    .array(SessionStorageFingerprintSchema.readonly())
    .max(SESSION_MAINTENANCE_MAX_FILES)
    .readonly(),
  referencePreview: z
    .array(
      z
        .strictObject({
          path: z.string().nullable(),
          artifactId: z.string().nullable(),
          bytes: z.number().int().nonnegative(),
          sha256: z.string().regex(SHA256_RE),
          sessionIds: z.array(z.string()).readonly(),
        })
        .readonly(),
    )
    .max(SESSION_MAINTENANCE_MAX_FILES)
    .readonly(),
  referenceProof: z.string().regex(SHA256_RE),
});
export const SessionMaintenancePlanSchema = PlanBodySchema.extend({
  planId: z.string().regex(SHA256_RE),
}).readonly();
export type SessionMaintenancePlan = z.infer<
  typeof SessionMaintenancePlanSchema
>;
export const SessionMaintenanceConfirmationSchema = z.strictObject({
  confirmed: z.literal(true),
  planId: z.string().regex(SHA256_RE),
});
export type SessionMaintenanceConfirmation = z.infer<
  typeof SessionMaintenanceConfirmationSchema
>;
export interface SessionMaintenanceResult {
  readonly operation: SessionMaintenancePlan["operation"];
  readonly sessionId: string;
  readonly deletedPaths: readonly string[];
  readonly deletedBytes: number;
}

function digest(value: unknown): string {
  return createHash("sha256").update(JSON.stringify(value)).digest("hex");
}

function artifactOwner(identity: SessionStorageIdentity): string {
  return join(
    identity.storageRoot,
    relative(getYukinoDir(), getSessionArtifactsDir(identity.sessionId)),
  );
}

interface Inspection {
  paths: SessionStorageFingerprint[];
  contents: Map<string, Buffer>;
  bytes: number;
}

function inspectTree(
  identity: SessionStorageIdentity,
  path: string,
  inspection: Inspection,
): void {
  const inspected = inspectSessionStoragePath(
    identity.storageRoot,
    path,
    MAX_SESSION_DATABASE_BYTES,
  );
  if (!inspected) {
    return;
  }
  inspection.paths.push(inspected.fingerprint);
  inspection.bytes += inspected.fingerprint.size;
  if (
    inspection.paths.length > SESSION_MAINTENANCE_MAX_FILES ||
    inspection.bytes > SESSION_MAINTENANCE_MAX_BYTES
  ) {
    throw new Error(SESSION_MAINTENANCE_LIMIT);
  }
  if (inspected.bytes) {
    inspection.contents.set(path, inspected.bytes);
    return;
  }
  for (const name of readdirSync(path).sort()) {
    inspectTree(identity, join(path, name), inspection);
  }
}

function documentAt(
  identity: SessionStorageIdentity,
  path: string,
  database?: SqliteDatabase,
): SessionDocument {
  assertSessionStoragePath(identity.storageRoot, path);
  const document = readSessionDocument(path, undefined, database);
  if (!document) {
    throw new Error(SESSION_NOT_FOUND);
  }
  return document;
}

function stringsIn(value: unknown): string[] {
  const strings: string[] = [];
  const pending: { value: unknown; depth: number }[] = [{ value, depth: 0 }];
  let references = 0;
  while (pending.length) {
    const current = pending.pop();
    if (!current) {
      break;
    }
    if (++references > MAX_JSON_REFERENCES || current.depth > MAX_JSON_DEPTH) {
      throw new Error(SESSION_MAINTENANCE_LIMIT);
    }
    const item = current.value;
    if (typeof item === "string") {
      strings.push(item);
      if (isAbsolute(item)) {
        strings.push(resolve(item));
      }
      let decoded: unknown;
      try {
        decoded = JSON.parse(item);
      } catch {
        continue;
      }
      if (decoded && typeof decoded === "object") {
        assertBoundedJson(decoded, true);
        pending.push({ value: decoded, depth: current.depth + 1 });
      }
    } else if (Array.isArray(item)) {
      const children: unknown[] = item;
      for (const child of children) {
        pending.push({ value: child, depth: current.depth + 1 });
      }
    } else if (item && typeof item === "object") {
      const values: unknown[] = Object.values(item);
      const children: unknown[] = [...Object.keys(item), ...values];
      for (const child of children) {
        pending.push({ value: child, depth: current.depth + 1 });
      }
    }
  }
  return strings;
}

function documentStrings(document: SessionDocument): string[] {
  return stringsIn([
    document.header,
    ...document.records,
    ...[...document.artifacts.values()].map((artifact) =>
      decodeArtifact(artifact).toString("utf8"),
    ),
  ]);
}

function referencesPath(text: string, path: string): boolean {
  const rawRoot = getYukinoDir();
  const root = join(canonicalPath(dirname(rawRoot)), basename(rawRoot));
  const aliases = isPathWithin(root, path)
    ? [path, join(rawRoot, relative(root, path))]
    : [path];
  return aliases.some(
    (alias) =>
      text.includes(alias) || text.includes(JSON.stringify(alias).slice(1, -1)),
  );
}

function assertKnownOwner(
  identity: SessionStorageIdentity,
  owner: string,
): void {
  assertSessionStoragePath(identity.storageRoot, owner);
  if (!lstatSync(owner, { throwIfNoEntry: false })) {
    return;
  }
  for (const name of readdirSync(owner)) {
    if (
      name !== SPILL_DIR_NAME &&
      name !== FILE_HISTORY_DIR_NAME &&
      name !== MCP_RESOURCE_ARTIFACT_DIR &&
      name !== `${TRANSCRIPT_FILENAME}.lock`
    ) {
      throw new Error(SESSION_MAINTENANCE_UNKNOWN);
    }
    assertSessionStoragePath(identity.storageRoot, join(owner, name));
    if (!lstatSync(join(owner, name)).isDirectory()) {
      throw new Error(SESSION_MAINTENANCE_UNKNOWN);
    }
  }
}

function artifactStrings(inspection: Inspection): string[] {
  return stringsIn(
    [...inspection.contents.values()].map((bytes) => bytes.toString("utf8")),
  );
}

function statePayloads(database: SqliteDatabase, sessionId: string): string[] {
  return database
    .select({ payload: taskBoard.payload })
    .from(taskBoard)
    .where(eq(taskBoard.sessionId, sessionId))
    .unionAll(
      database
        .select({ payload: backgroundTasks.payload })
        .from(backgroundTasks)
        .where(eq(backgroundTasks.sessionId, sessionId)),
    )
    .unionAll(
      database
        .select({ payload: fileHistory.payload })
        .from(fileHistory)
        .where(eq(fileHistory.sessionId, sessionId)),
    )
    .all()
    .map(({ payload }) => payload);
}

function referenceCatalog(
  identity: SessionStorageIdentity,
  database: SqliteDatabase,
  collectReferences = true,
): {
  proof: string;
  references: Map<string, string[]>;
} {
  const root = join(identity.storageRoot, SESSIONS_DIR_NAME);
  const artifacts = join(root, ARTIFACTS_DIR_NAME);
  assertSessionStoragePath(identity.storageRoot, artifacts);
  const rows = database.select().from(sessions).orderBy(sessions.key).all();
  const inspection: Inspection = { paths: [], contents: new Map(), bytes: 0 };
  const references = new Map<string, string[]>();
  const owners = new Map<string, string[]>();
  const catalog: unknown[] = [];
  function checkLimits() {
    if (
      catalog.length + inspection.paths.length >
        SESSION_MAINTENANCE_MAX_FILES ||
      inspection.bytes > SESSION_MAINTENANCE_MAX_BYTES
    ) {
      throw new Error(SESSION_MAINTENANCE_LIMIT);
    }
  }
  for (const row of rows) {
    const project =
      dirname(row.directory) === root &&
      SHA256_RE.test(basename(row.directory));
    const child =
      dirname(row.directory) === artifacts &&
      basename(row.key) === TRANSCRIPT_FILENAME;
    if (!project && !child) {
      continue;
    }
    catalog.push(row);
    const own =
      row.key === identity.transcriptPath ||
      (child && row.directory === artifactOwner(identity));
    if (own) {
      continue;
    }
    inspection.bytes += row.size;
    checkLimits();
    const texts = owners.get(row.sessionId) ?? [];
    if (collectReferences) {
      const document = documentAt(identity, row.key, database);
      if (document.header.sessionId === identity.sessionId) {
        throw new Error(SESSION_MAINTENANCE_REFERENCED);
      }
      texts.push(...documentStrings(document));
    }
    owners.set(row.sessionId, texts);
    references.set(row.key, texts);
  }
  if (lstatSync(artifacts, { throwIfNoEntry: false })) {
    for (const id of readdirSync(artifacts).sort()) {
      if (!SESSION_ID_RE.test(id)) {
        throw new Error(SESSION_MAINTENANCE_UNKNOWN);
      }
      if (id === identity.sessionId) {
        continue;
      }
      const texts = owners.get(id);
      if (!texts) {
        throw new Error(SESSION_MAINTENANCE_UNKNOWN);
      }
      const owner = join(artifacts, id);
      assertKnownOwner(identity, owner);
      const other: Inspection = { paths: [], contents: new Map(), bytes: 0 };
      inspectTree(identity, owner, other);
      inspection.paths.push(...other.paths);
      inspection.bytes += other.bytes;
      checkLimits();
      if (collectReferences) {
        texts.push(...artifactStrings(other));
      }
    }
  }
  for (const [id, texts] of owners) {
    const payloads = statePayloads(database, id);
    catalog.push([id, digest(payloads)]);
    inspection.bytes += payloads.reduce(
      (sum, payload) => sum + Buffer.byteLength(payload),
      0,
    );
    checkLimits();
    if (collectReferences) {
      texts.push(...stringsIn(payloads));
    }
  }
  return { proof: digest([catalog, inspection.paths]), references };
}

function buildPlan(
  identity: SessionStorageIdentity,
  operation: SessionMaintenancePlan["operation"],
  database: SqliteDatabase,
): SessionMaintenancePlan {
  assertNoSessionRunLeasesUnderLock(identity);
  const document = documentAt(identity, identity.transcriptPath, database);
  const owner = artifactOwner(identity);
  assertKnownOwner(identity, owner);
  const roots = [owner];
  const inspection: Inspection = { paths: [], contents: new Map(), bytes: 0 };
  inspectTree(identity, owner, inspection);
  const { proof, references } = referenceCatalog(identity, database);
  for (const texts of references.values()) {
    if (
      texts.some(
        (text) =>
          text.includes(identity.sessionId) ||
          referencesPath(text, owner) ||
          referencesPath(text, identity.transcriptPath),
      )
    ) {
      throw new Error(SESSION_MAINTENANCE_REFERENCED);
    }
  }
  const child = readSessionDocument(
    join(owner, TRANSCRIPT_FILENAME),
    undefined,
    database,
  );
  const ownStrings = [
    ...documentStrings(document),
    ...(child ? documentStrings(child) : []),
    ...artifactStrings(inspection),
    ...stringsIn(statePayloads(database, identity.sessionId)),
  ];
  const referencePreview: z.infer<
    typeof PlanBodySchema
  >["referencePreview"][number][] = [];
  for (const entry of inspection.paths) {
    if (entry.kind !== "file") {
      continue;
    }
    const referenced = ownStrings.some((text) =>
      referencesPath(text, entry.path),
    );
    if (entry.sha256) {
      referencePreview.push({
        path: entry.path,
        artifactId: null,
        bytes: entry.size,
        sha256: entry.sha256,
        sessionIds: referenced ? [identity.sessionId] : [],
      });
    }
  }
  for (const artifact of document.artifacts.values()) {
    referencePreview.push({
      path: null,
      artifactId: artifact.artifactId,
      bytes: artifact.length,
      sha256: artifact.sha256,
      sessionIds: [identity.sessionId],
    });
  }
  let selectedRoots = roots.filter((path) =>
    inspection.paths.some((entry) => entry.path === path),
  );
  let selectedPaths = inspection.paths;
  if (operation === "cleanup") {
    const spills = join(owner, SPILL_DIR_NAME);
    selectedPaths = inspection.paths.filter((entry) =>
      isPathWithin(spills, entry.path),
    );
    selectedRoots = selectedPaths.length ? [spills] : [];
    if (
      selectedPaths.some(
        (entry) =>
          entry.kind === "file" &&
          ownStrings.some((text) => referencesPath(text, entry.path)),
      )
    ) {
      selectedPaths = selectedPaths.filter(
        (entry) =>
          entry.kind === "file" &&
          !ownStrings.some((text) => referencesPath(text, entry.path)),
      );
      selectedRoots = selectedPaths.map((entry) => entry.path);
    }
  }
  const transcriptBytes =
    operation === "delete"
      ? database
          .select({ size: sessions.size })
          .from(sessions)
          .where(
            inArray(sessions.key, [
              identity.transcriptPath,
              join(owner, TRANSCRIPT_FILENAME),
            ]),
          )
          .all()
          .reduce((sum, row) => sum + row.size, 0)
      : 0;
  const body = PlanBodySchema.parse({
    version: SESSION_MAINTENANCE_VERSION,
    cwd: identity.cwd,
    storageRoot: identity.storageRoot,
    projectKey: identity.projectKey,
    sessionId: identity.sessionId,
    revision: document.revision,
    operation,
    transcriptBytes,
    roots: selectedRoots,
    paths: selectedPaths,
    referencePreview,
    referenceProof: proof,
  });
  return SessionMaintenancePlanSchema.parse({ ...body, planId: digest(body) });
}

export function planSessionMaintenance(
  target: SessionStorageTarget,
  operation: SessionMaintenancePlan["operation"],
): SessionMaintenancePlan {
  return withSessionStorageLock(target, (identity) => {
    const plan = withYukinoDatabase((database) =>
      database.transaction((transaction) =>
        buildPlan(identity, operation, transaction),
      ),
    );
    if (!plan) {
      throw new Error(SESSION_NOT_FOUND);
    }
    return plan;
  });
}

function removeVerifiedTree(
  identity: SessionStorageIdentity,
  staging: string,
  original: string,
  expected: readonly SessionStorageFingerprint[],
): void {
  const inspection: Inspection = { paths: [], contents: new Map(), bytes: 0 };
  inspectTree(identity, staging, inspection);
  const remapped = inspection.paths.map((entry) => ({
    ...entry,
    path: join(original, relative(staging, entry.path)),
  }));
  if (digest(remapped) !== digest(expected)) {
    throw new Error(SESSION_STORAGE_CHANGED);
  }
  for (const entry of [...inspection.paths].reverse()) {
    const current = inspectSessionStoragePath(
      identity.storageRoot,
      entry.path,
      MAX_SESSION_DATABASE_BYTES,
    );
    if (!current || digest(current.fingerprint) !== digest(entry)) {
      throw new Error(SESSION_STORAGE_CHANGED);
    }
    if (entry.kind === "directory") {
      rmdirSync(entry.path);
    } else {
      unlinkSync(entry.path);
    }
  }
}

export function executeSessionMaintenance(
  target: SessionStorageTarget,
  input: unknown,
  confirmation: unknown,
): SessionMaintenanceResult {
  assertBoundedJson(input);
  assertBoundedJson(confirmation);
  const plan = SessionMaintenancePlanSchema.parse(input);
  const confirmed =
    SessionMaintenanceConfirmationSchema.safeParse(confirmation);
  if (!confirmed.success || confirmed.data.planId !== plan.planId) {
    throw new Error(SESSION_MAINTENANCE_CONFIRMATION);
  }
  const identity = sessionStorageIdentity(target);
  if (
    plan.cwd !== identity.cwd ||
    plan.storageRoot !== identity.storageRoot ||
    plan.projectKey !== identity.projectKey ||
    plan.sessionId !== identity.sessionId
  ) {
    throw new Error(SESSION_MAINTENANCE_STALE);
  }
  return withSessionStorageLock(target, (current) => {
    const document = documentAt(current, current.transcriptPath);
    if (document.revision !== plan.revision) {
      throw new SessionConflictError(plan.revision, document.revision);
    }
    const staging = `${current.transcriptPath}${SESSION_MAINTENANCE_SUFFIX}${randomBytes(32).toString("hex")}`;
    const moved: {
      original: string;
      path: string;
      expected: SessionStorageFingerprint[];
    }[] = [];
    let staged = false;
    try {
      const result = withYukinoDatabase((database) =>
        database.transaction(
          (transaction) => {
            const recomputed = buildPlan(current, plan.operation, transaction);
            if (digest(recomputed) !== digest(plan)) {
              throw new Error(SESSION_MAINTENANCE_STALE);
            }
            if (recomputed.roots.length) {
              mkdirPrivateSync(staging);
              staged = true;
            }
            for (const [index, original] of recomputed.roots.entries()) {
              assertSessionStoragePath(current.storageRoot, original);
              const path = join(staging, String(index));
              renameSync(original, path);
              const expected = recomputed.paths.filter((entry) =>
                isPathWithin(original, entry.path),
              );
              moved.push({ original, path, expected });
              const inspected: Inspection = {
                paths: [],
                contents: new Map(),
                bytes: 0,
              };
              inspectTree(current, path, inspected);
              const remapped = inspected.paths.map((entry) => ({
                ...entry,
                path: join(original, relative(path, entry.path)),
              }));
              if (digest(remapped) !== digest(expected)) {
                throw new Error(SESSION_STORAGE_CHANGED);
              }
            }
            assertNoSessionRunLeasesUnderLock(current);
            if (
              staged &&
              referenceCatalog(current, transaction, false).proof !==
                recomputed.referenceProof
            ) {
              throw new Error(SESSION_MAINTENANCE_STALE);
            }
            if (plan.operation === "delete") {
              transaction
                .delete(sessions)
                .where(
                  inArray(sessions.key, [
                    current.transcriptPath,
                    join(artifactOwner(current), TRANSCRIPT_FILENAME),
                  ]),
                )
                .run();
              transaction
                .delete(contexts)
                .where(
                  and(
                    eq(contexts.projectKey, current.projectKey),
                    eq(contexts.sessionId, current.sessionId),
                  ),
                )
                .run();
              transaction
                .delete(taskBoard)
                .where(eq(taskBoard.sessionId, current.sessionId))
                .run();
              transaction
                .delete(fileHistory)
                .where(eq(fileHistory.sessionId, current.sessionId))
                .run();
              transaction
                .delete(backgroundTasks)
                .where(eq(backgroundTasks.sessionId, current.sessionId))
                .run();
            }
            return Object.freeze({
              operation: plan.operation,
              sessionId: plan.sessionId,
              deletedPaths: Object.freeze(
                recomputed.paths.map((entry) => entry.path),
              ),
              deletedBytes: recomputed.paths.reduce(
                (total, entry) => total + entry.size,
                recomputed.transcriptBytes,
              ),
            });
          },
          { behavior: "immediate" },
        ),
      );
      if (!result) {
        throw new Error(SESSION_NOT_FOUND);
      }
      for (const item of moved) {
        removeVerifiedTree(current, item.path, item.original, item.expected);
      }
      if (staged) {
        rmdirSync(staging);
      }
      return result;
    } catch (error) {
      if (!staged) {
        throw error;
      }
      throw new Error(
        `${SESSION_STORAGE_CHANGED} Preserved remaining storage at ${staging}`,
        { cause: error },
      );
    }
  });
}

export function archiveSession(
  manager: SessionManager,
  expectedRevision = manager.revision,
): SessionMetadata {
  return setArchived(manager, true, expectedRevision);
}

export function unarchiveSession(
  manager: SessionManager,
  expectedRevision = manager.revision,
): SessionMetadata {
  return setArchived(manager, false, expectedRevision);
}

function setArchived(
  manager: SessionManager,
  archived: boolean,
  expectedRevision: number,
): SessionMetadata {
  if (!manager.persistent) {
    if (manager.revision !== expectedRevision) {
      throw new SessionConflictError(expectedRevision, manager.revision);
    }
    manager.setMetadata({ ...manager.getMetadata(), archived });
    return manager.getMetadata();
  }
  const metadata = withSessionStorageLock(
    { cwd: manager.cwd, sessionId: manager.id },
    (identity) => {
      const document = documentAt(identity, identity.transcriptPath);
      if (document.revision !== expectedRevision) {
        throw new SessionConflictError(expectedRevision, document.revision);
      }
      const metadata = { ...document.metadata, archived };
      extendValidatedSession(
        document,
        [{ type: "metadata", revision: document.revision + 1, metadata }],
        identity.transcriptPath,
      );
      return metadata;
    },
  );
  manager.refresh();
  return metadata;
}
