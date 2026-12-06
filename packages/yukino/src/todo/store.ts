import { eq } from "drizzle-orm";
import z, { parse } from "zod";

import { createChildLogger } from "@/logger/index.js";
import { taskBoard } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";
import type { SqliteDatabase } from "@/storage/sqlite.js";
import { PRIVATE_BOARD_ID_PREFIX } from "@/todo/constants.js";
import { validateTaskDependencies } from "@/todo/dependencies.js";

const log = createChildLogger({ module: "todo" });

export const StoredTaskStatusSchema = z.enum([
  "pending",
  "in_progress",
  "completed",
  "blocked",
  "cancelled",
]);

const TaskIdSchema = z.string().regex(/^[1-9]\d*$/u);

export const StoredTaskSchema = z.object({
  id: TaskIdSchema,
  subject: z.string().trim().min(1),
  description: z.string(),
  status: StoredTaskStatusSchema,
  owner: z.string().optional(),
  blocks: z.array(TaskIdSchema),
  blockedBy: z.array(TaskIdSchema),
  metadata: z.record(z.string(), z.unknown()),
  priority: z.enum(["high", "medium", "low"]).optional(),
});

export type StoredTask = z.infer<typeof StoredTaskSchema>;

export const TaskSnapshotSchema = z.object({
  nextId: z.number().int().positive().max(Number.MAX_SAFE_INTEGER),
  tasks: z.array(StoredTaskSchema),
});

export class TaskStore {
  readonly boardId: string;

  constructor(private readonly listId: string) {
    if (!/^[A-Za-z0-9_-]+$/u.test(listId)) {
      throw new Error("Invalid task list ID");
    }
    this.boardId = `${PRIVATE_BOARD_ID_PREFIX}${listId}`;
  }

  load(): z.infer<typeof TaskSnapshotSchema> {
    try {
      return (
        withYukinoDatabase((database) => this.read(database)) ?? {
          nextId: 1,
          tasks: [],
        }
      );
    } catch (err) {
      log.error({ err }, "todo operation failed");
      throw new Error("Cannot load an unreadable task list", { cause: err });
    }
  }

  private read(database: SqliteDatabase): z.infer<typeof TaskSnapshotSchema> {
    const data = database
      .select({ payload: taskBoard.payload })
      .from(taskBoard)
      .where(eq(taskBoard.sessionId, this.listId))
      .get()?.payload;
    if (data === undefined) {
      return { nextId: 1, tasks: [] };
    }
    const parsed = parse(TaskSnapshotSchema, JSON.parse(data));
    if (parsed.tasks.some((task) => Number(task.id) >= parsed.nextId)) {
      throw new Error("Invalid task ID counter");
    }
    validateTaskDependencies(parsed.tasks);
    return parsed;
  }

  update(
    apply: (
      state: z.infer<typeof TaskSnapshotSchema>,
    ) => z.infer<typeof TaskSnapshotSchema>,
  ): z.infer<typeof TaskSnapshotSchema> {
    const state = withYukinoDatabase(
      (database) =>
        database.transaction(
          (transaction) => {
            const next = apply(this.read(transaction));
            this.save(transaction, next);
            return next;
          },
          { behavior: "immediate" },
        ),
      true,
    );
    if (!state) {
      throw new Error("Cannot open task list storage");
    }
    return state;
  }

  private save(
    database: SqliteDatabase,
    state: z.infer<typeof TaskSnapshotSchema>,
  ): void {
    const payload = JSON.stringify(state);
    database
      .insert(taskBoard)
      .values({ sessionId: this.listId, payload })
      .onConflictDoUpdate({ target: taskBoard.sessionId, set: { payload } })
      .run();
  }
}
