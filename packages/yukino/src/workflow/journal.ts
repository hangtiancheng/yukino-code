import { createHash } from "node:crypto";
import { join } from "node:path";

import { and, eq, gt, max, sql } from "drizzle-orm";

import type { CodeModeCall, WorkflowVmOutcome } from "@/code-mode/types.js";
import { workflowJournal } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";
import { tryAcquireFileSyncLock } from "@/teams/file-lock.js";
import { stableStringify } from "@/utils/json.js";
import { WORKFLOW_MAX_JOURNAL_CHARS } from "@/workflow/constants.js";
import { validateWorkflowRunId } from "@/workflow/persistence.js";
import type { JournalStore } from "@/workflow/ports.js";
import { journalEntrySchema, type JournalEntry } from "@/workflow/schema.js";
import type { WorkflowRunResult } from "@/workflow/types.js";

export function workflowFingerprint(value: unknown): string {
  return createHash("sha256")
    .update(stableStringify(value) ?? "")
    .digest("hex");
}

export interface WorkflowJournalState {
  header?: Extract<JournalEntry, { kind: "header" }>;
  calls: CodeModeCall[];
  started: Set<number>;
  completed: Set<number>;
  agentStarts: number;
  outcomes: {
    id: number;
    seq: number;
    now: number;
    outcome: WorkflowVmOutcome;
  }[];
  checkpoints: Map<number, number>;
  final?: WorkflowRunResult;
  edited?: boolean;
}
export function workflowOutcomePrefix(
  outcomes: WorkflowJournalState["outcomes"],
  from: number,
): WorkflowJournalState["outcomes"] {
  return outcomes
    .filter((item) => item.id < from)
    .map((item, index) => ({ ...item, seq: index + 1 }));
}

export function rebuildWorkflowJournal(
  entries: JournalEntry[],
): Map<string, WorkflowJournalState> {
  return indexWorkflowJournal(
    entries.values().map((entry) => journalEntrySchema.parse(entry)),
  );
}

export class WorkflowReplay {
  private readonly states: Map<string, WorkflowJournalState>;
  readonly agentStarts = 0;

  constructor(entries: JournalEntry[]) {
    this.states = rebuildWorkflowJournal(entries);
    for (const [scope, state] of this.states) {
      const unknown = [...state.started.difference(state.completed)];
      if (unknown.length) {
        throw new Error(
          `Workflow cannot resume: ${unknown.map((id) => `${scope}/c${id}`).join(", ")} started without recorded outcomes; unknown side effects will not be retried`,
        );
      }
      this.agentStarts += state.agentStarts;
    }
  }

  get(scope: string): WorkflowJournalState | undefined {
    return this.states.get(scope);
  }
}

function indexWorkflowJournal(
  entries: Iterable<JournalEntry>,
): Map<string, WorkflowJournalState> {
  const scopes = new Map<string, WorkflowJournalState>();
  for (const entry of entries) {
    let state = scopes.get(entry.scope);
    if (entry.kind === "header") {
      state ??= {
        calls: [],
        started: new Set(),
        completed: new Set(),
        agentStarts: 0,
        outcomes: [],
        checkpoints: new Map(),
      };
      if (state.header && state.header.fingerprint !== entry.fingerprint) {
        state.checkpoints.clear();
        state.edited = true;
      }
      state.header = entry;
      state.final = undefined;
      scopes.set(entry.scope, state);
      continue;
    }
    if (!state?.header) {
      throw new Error(
        "Invalid Workflow journal order; unsupported or missing VM header",
      );
    }
    switch (entry.kind) {
      case "call":
        if (entry.call.id !== state.calls.length + 1 || state.final) {
          throw new Error("Invalid Workflow call sequence");
        }
        state.calls.push(entry.call);
        break;
      case "started":
        if (
          !state.calls[entry.id - 1] ||
          state.started.has(entry.id) ||
          state.final
        ) {
          throw new Error("Invalid Workflow started record");
        }
        state.started.add(entry.id);
        if (state.calls[entry.id - 1].name === "agent") {
          state.agentStarts++;
        }
        break;
      case "outcome":
        if (
          !state.started.has(entry.id) ||
          state.completed.has(entry.id) ||
          entry.seq !== state.outcomes.length + 1 ||
          state.final
        ) {
          throw new Error("Invalid Workflow outcome sequence");
        }
        state.completed.add(entry.id);
        state.outcomes.push(entry);
        break;
      case "idle":
        if (
          entry.seq > state.outcomes.length ||
          entry.issued > state.calls.length ||
          (state.checkpoints.has(entry.seq) &&
            state.checkpoints.get(entry.seq) !== entry.issued)
        ) {
          throw new Error("Invalid Workflow checkpoint");
        }
        state.checkpoints.set(entry.seq, entry.issued);
        break;
      case "invalidate":
        if (entry.from > state.calls.length + 1) {
          throw new Error("Invalid Workflow suffix invalidation");
        }
        state.calls.length = entry.from - 1;
        for (const id of state.started) {
          if (id >= entry.from) {
            state.started.delete(id);
            state.completed.delete(id);
          }
        }
        state.outcomes = workflowOutcomePrefix(state.outcomes, entry.from);
        state.checkpoints.clear();
        state.final = undefined;
        break;
      case "final":
        if (state.final) {
          throw new Error("Duplicate Workflow final record");
        }
        state.final = entry.result;
        state.edited = false;
        break;
    }
  }
  return scopes;
}

export function createSqliteJournalStore(runsDir: string): JournalStore {
  return {
    acquire(runId) {
      validateWorkflowRunId(runId);
      const release = tryAcquireFileSyncLock(
        join(runsDir, `.workflow-${runId}`),
        0,
      );
      if (!release) {
        throw new Error("Workflow is already executing in another process");
      }
      return release;
    },
    read(runId) {
      return Promise.resolve().then(() => {
        validateWorkflowRunId(runId);
        const entries =
          withYukinoDatabase((database) =>
            database.transaction((transaction) => {
              const maxChars = sql.placeholder("maxChars");
              const query = transaction
                .select({
                  seq: workflowJournal.seq,
                  // UTF-8 uses at most three bytes per UTF-16 code unit.
                  payload: sql<string | null>`CASE
                    WHEN octet_length(${workflowJournal.payload}) > 3 * ${maxChars} THEN NULL
                    WHEN length(${workflowJournal.payload}) <= ${maxChars} THEN ${workflowJournal.payload}
                  END`,
                })
                .from(workflowJournal)
                .orderBy(workflowJournal.seq)
                .limit(1);
              const scope = and(
                eq(workflowJournal.directory, runsDir),
                eq(workflowJournal.runId, runId),
              );
              const first = query.where(scope).prepare();
              const next = query
                .where(
                  and(scope, gt(workflowJournal.seq, sql.placeholder("after"))),
                )
                .prepare();
              const result: JournalEntry[] = [];
              let remaining = WORKFLOW_MAX_JOURNAL_CHARS;
              let row = first.get({ maxChars: remaining - 1 });
              while (row) {
                const { seq, payload } = row;
                if (
                  typeof payload !== "string" ||
                  seq !== result.length + 1 ||
                  payload.length >= remaining
                ) {
                  throw new Error("Incomplete or oversized Workflow journal");
                }
                result.push(journalEntrySchema.parse(JSON.parse(payload)));
                remaining -= payload.length + 1;
                row = next.get({ after: seq, maxChars: remaining - 1 });
              }
              return result;
            }),
          ) ?? [];
        indexWorkflowJournal(entries);
        return entries;
      });
    },
    append(runId, entry) {
      return Promise.resolve().then(() => {
        const parsed = journalEntrySchema.parse(entry);
        validateWorkflowRunId(runId);
        withYukinoDatabase((database) => {
          database.transaction(
            (transaction) => {
              const lastSeq =
                transaction
                  .select({ seq: max(workflowJournal.seq) })
                  .from(workflowJournal)
                  .where(
                    and(
                      eq(workflowJournal.directory, runsDir),
                      eq(workflowJournal.runId, runId),
                    ),
                  )
                  .get()?.seq ?? 0;
              transaction
                .insert(workflowJournal)
                .values({
                  directory: runsDir,
                  runId,
                  seq: lastSeq + 1,
                  payload: JSON.stringify(parsed),
                })
                .run();
            },
            { behavior: "immediate" },
          );
        }, true);
      });
    },
  };
}
