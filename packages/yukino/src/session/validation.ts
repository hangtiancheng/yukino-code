import {
  INVALID_SESSION_RECORD,
  MAX_SESSION_DEPTH,
} from "@/session/constants.js";
import type { SessionDocument, SessionEntry } from "@/session/records.js";

export interface ToolPathState {
  pending: Set<string>;
  depth: number;
}

interface DocumentValidation {
  entries: Map<string, SessionEntry>;
  states: Map<string, ToolPathState>;
  toolIds: Set<string>;
  artifactBytes: number;
  referenceBudget: { bytes: number; references: number };
  bytes: number;
  hasActiveLeaf: boolean;
}

export const documentValidation = new WeakMap<
  SessionDocument,
  DocumentValidation
>();

export function validatedIndex(document: SessionDocument): DocumentValidation {
  const index = documentValidation.get(document);
  if (!index) {
    throw new Error(INVALID_SESSION_RECORD);
  }
  return index;
}

export function entryPath(
  byId: ReadonlyMap<string, SessionEntry>,
  leafId: string | null,
): SessionEntry[] {
  const path: SessionEntry[] = [];
  let current = leafId;
  while (current !== null) {
    const entry = byId.get(current);
    if (!entry || path.length >= MAX_SESSION_DEPTH) {
      throw new Error(`${INVALID_SESSION_RECORD}: invalid path.`);
    }
    path.push(entry);
    current = entry.parentId;
  }
  return path.reverse();
}
