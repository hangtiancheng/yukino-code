import { join } from "node:path";

import { and, eq } from "drizzle-orm";
import { z } from "zod";

import { projectPath } from "@/storage/index.js";
import { writePrivateFileAtomically } from "@/storage/private.js";
import { workflowMetadata } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";
import {
  RUN_ID_RE,
  SCRIPT_FILENAME,
  WORKFLOW_RUNS_DIR,
} from "@/workflow/constants.js";
import { workflowRunSchema, type WorkflowRun } from "@/workflow/progress.js";

export const savedWorkflowSchema = z.object({
  workflowName: z.string(),
  args: z.json().optional(),
  maxConcurrency: z.number().int().positive().optional(),
});
export type SavedWorkflow = z.infer<typeof savedWorkflowSchema>;
const SavedWorkflowRequestSchema = savedWorkflowSchema.extend({
  source: z.string(),
});

export function validateWorkflowRunId(runId: string): void {
  if (!RUN_ID_RE.test(runId)) {
    throw new Error("Invalid workflow run ID");
  }
}

export class WorkflowPersistence {
  readonly directory: string;
  constructor(cwd: string) {
    this.directory = projectPath(cwd, WORKFLOW_RUNS_DIR);
  }
  path(runId: string, filename: string): string {
    validateWorkflowRunId(runId);
    return join(this.directory, runId, filename);
  }
  async saveRequest(
    runId: string,
    script: string,
    request: SavedWorkflow,
  ): Promise<string> {
    const path = this.path(runId, SCRIPT_FILENAME);
    await writePrivateFileAtomically(path, script);
    withYukinoDatabase((database) => {
      const requestPayload = JSON.stringify({ ...request, source: script });
      database
        .insert(workflowMetadata)
        .values({ directory: this.directory, runId, request: requestPayload })
        .onConflictDoUpdate({
          target: [workflowMetadata.directory, workflowMetadata.runId],
          set: { request: requestPayload },
        })
        .run();
    }, true);
    return path;
  }
  readRequest(runId: string): SavedWorkflow & { source: string } {
    validateWorkflowRunId(runId);
    const payload = withYukinoDatabase(
      (database) =>
        database
          .select({ request: workflowMetadata.request })
          .from(workflowMetadata)
          .where(
            and(
              eq(workflowMetadata.directory, this.directory),
              eq(workflowMetadata.runId, runId),
            ),
          )
          .get()?.request,
    );
    if (typeof payload !== "string") {
      throw new Error(`Saved workflow request not found: ${runId}`);
    }
    return SavedWorkflowRequestSchema.parse(JSON.parse(payload));
  }
  writeState(run: WorkflowRun): void {
    validateWorkflowRunId(run.runId);
    withYukinoDatabase((database) => {
      const statePayload = JSON.stringify(run);
      database
        .insert(workflowMetadata)
        .values({
          directory: this.directory,
          runId: run.runId,
          state: statePayload,
        })
        .onConflictDoUpdate({
          target: [workflowMetadata.directory, workflowMetadata.runId],
          set: { state: statePayload },
        })
        .run();
    }, true);
  }
  async list(): Promise<WorkflowRun[]> {
    const rows =
      withYukinoDatabase((database) =>
        database
          .select({ state: workflowMetadata.state })
          .from(workflowMetadata)
          .where(eq(workflowMetadata.directory, this.directory))
          .all(),
      ) ?? [];
    return Promise.resolve(
      rows
        .flatMap(({ state }) => {
          try {
            return typeof state === "string"
              ? [workflowRunSchema.parse(JSON.parse(state))]
              : [];
          } catch {
            return [];
          }
        })
        .sort((a, b) => b.startedAt - a.startedAt),
    );
  }
}
