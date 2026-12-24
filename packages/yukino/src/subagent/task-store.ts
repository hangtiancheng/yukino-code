import { and, eq } from "drizzle-orm";
import { z } from "zod";

import {
  INVALID_SESSION_ID_ERROR,
  SESSION_ID_RE,
} from "@/storage/constants.js";
import { backgroundTasks } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";

const TaskId = z.string().regex(/^[\w-]+-[1-9]\d*$/u);
const TaskRecord = z.object({
  id: TaskId,
  name: z.string(),
  kind: z.enum(["agent", "shell", "workflow"]).optional(),
  originToolCallId: z.string().optional(),
  status: z.enum(["running", "completed", "failed", "cancelled"]),
  output: z.string(),
  error: z.string().optional(),
  transcriptId: z.string().optional(),
  startedAt: z.number(),
  completedAt: z.number().optional(),
  notified: z.boolean(),
});

export type StoredBackgroundTask = z.infer<typeof TaskRecord>;

export class BackgroundTaskStore {
  constructor(private readonly sessionId: string) {
    if (!SESSION_ID_RE.test(sessionId)) {
      throw new Error(INVALID_SESSION_ID_ERROR);
    }
  }

  get(id: string): StoredBackgroundTask | undefined {
    if (!TaskId.safeParse(id).success) {
      return undefined;
    }
    return withYukinoDatabase((database) => {
      const row = database
        .select()
        .from(backgroundTasks)
        .where(
          and(
            eq(backgroundTasks.sessionId, this.sessionId),
            eq(backgroundTasks.id, id),
          ),
        )
        .get();
      return row && parseTask(row.id, row.payload);
    });
  }

  load(): StoredBackgroundTask[] {
    return (
      withYukinoDatabase((database) =>
        database
          .select()
          .from(backgroundTasks)
          .where(eq(backgroundTasks.sessionId, this.sessionId))
          .all()
          .map(({ id, payload }) => parseTask(id, payload))
          .sort(
            (a, b) =>
              a.startedAt - b.startedAt ||
              Number(a.id.split("-").at(-1)) - Number(b.id.split("-").at(-1)),
          ),
      ) ?? []
    );
  }

  save(record: StoredBackgroundTask): void {
    const parsed = TaskRecord.parse(record);
    const payload = JSON.stringify(parsed);
    withYukinoDatabase((database) => {
      database
        .insert(backgroundTasks)
        .values({ sessionId: this.sessionId, id: parsed.id, payload })
        .onConflictDoUpdate({
          target: [backgroundTasks.sessionId, backgroundTasks.id],
          set: { payload },
        })
        .run();
    }, true);
  }
}

function parseTask(id: string, payload: string): StoredBackgroundTask {
  const record = TaskRecord.parse(JSON.parse(payload));
  if (record.id !== id) {
    throw new Error(
      `Background task ID does not match its database key: ${record.id}`,
    );
  }
  return record;
}
