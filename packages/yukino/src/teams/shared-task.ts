import { eq } from "drizzle-orm";
import z, { parse } from "zod";

import { createChildLogger } from "@/logger/index.js";
import { sharedTaskBoard } from "@/storage/schema.js";
import type { SqliteDatabase } from "@/storage/sqlite.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";
import {
  SHARED_TASK_INVALID_ID_COUNTER_ERROR,
  SHARED_TASK_UNREADABLE_ERROR,
} from "@/teams/constants.js";
import { validateTaskDependencies } from "@/todo/dependencies.js";
import type { Task } from "@/todo/index.js";
import { StoredTaskSchema, TaskSnapshotSchema } from "@/todo/store.js";
import {
  applyTodoWrite,
  TodoWriteSchema,
  type TodoWriteInput,
} from "@/todo/write.js";

export interface SharedTask extends Task {
  createdBy: string;
}

const SerializedTaskSchema = StoredTaskSchema.extend({
  createdBy: z.string(),
});

const StoreDataSchema = TaskSnapshotSchema.extend({
  tasks: z.array(SerializedTaskSchema),
});

type StoreData = z.infer<typeof StoreDataSchema>;
const log = createChildLogger({ module: "shared-tasks" });

export interface SharedTodoWriteOptions {
  actor?: string;
  createdBy?: string;
  validateOwner?: (owner: string) => void;
}

export class SharedTaskStore {
  private nextId = 1;
  private tasks: SharedTask[] = [];
  private listeners = new Set<(tasks: SharedTask[]) => void>();

  constructor(private readonly path: string) {
    this.load();
  }

  subscribe(listener: (tasks: SharedTask[]) => void): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  private load(database?: SqliteDatabase): void {
    const read = (db: SqliteDatabase) =>
      db
        .select({ payload: sharedTaskBoard.payload })
        .from(sharedTaskBoard)
        .where(eq(sharedTaskBoard.team, this.path))
        .get()?.payload;
    try {
      const payload = database ? read(database) : withYukinoDatabase(read);
      if (payload === undefined) {
        this.tasks = [];
        this.nextId = 1;
        return;
      }
      const data = parse(StoreDataSchema, JSON.parse(payload));
      validateTaskDependencies(data.tasks);
      if (data.tasks.some((task) => Number(task.id) >= data.nextId)) {
        throw new Error(SHARED_TASK_INVALID_ID_COUNTER_ERROR);
      }
      this.nextId = data.nextId;
      this.tasks = data.tasks;
    } catch (error) {
      throw new Error(SHARED_TASK_UNREADABLE_ERROR, { cause: error });
    }
  }

  private save(database: SqliteDatabase): void {
    const data: StoreData = { nextId: this.nextId, tasks: this.tasks };
    const payload = JSON.stringify(data);
    database
      .insert(sharedTaskBoard)
      .values({ team: this.path, payload })
      .onConflictDoUpdate({ target: sharedTaskBoard.team, set: { payload } })
      .run();
  }

  private mutate<T>(operation: () => T): T {
    const { result } = withYukinoDatabase(
      (database) =>
        database.transaction(
          (transaction) => {
            this.load(transaction);
            const previousTasks = this.tasks;
            const previousId = this.nextId;
            this.tasks = structuredClone(previousTasks);
            try {
              const value = operation();
              if (value !== undefined && value !== false) {
                validateTaskDependencies(this.tasks);
                this.save(transaction);
              }
              return { result: structuredClone(value) };
            } catch (error) {
              this.tasks = previousTasks;
              this.nextId = previousId;
              throw error;
            }
          },
          { behavior: "immediate" },
        ),
      true,
    );
    if (result !== undefined && result !== false) {
      for (const listener of this.listeners) {
        try {
          listener(structuredClone(this.tasks));
        } catch (error) {
          log.error({ error }, "shared task subscriber failed");
        }
      }
    }
    return result;
  }

  write(
    input: TodoWriteInput,
    options: SharedTodoWriteOptions = {},
  ): SharedTask[] {
    const parsed = TodoWriteSchema.parse(input);
    if (!parsed.todos?.length && !parsed.deleteIds?.length) {
      return this.listTasks();
    }
    return this.mutate(() => {
      const result = applyTodoWrite(this.tasks, this.nextId, parsed, {
        actor: options.actor,
        validateOwner: options.validateOwner,
        createTask: (task) => ({ ...task, createdBy: options.createdBy ?? "" }),
      });
      this.tasks = result.tasks;
      this.nextId = result.nextId;
      return this.tasks;
    });
  }

  /** Retrieves a task by id; reloads from disk first to get the latest state. Returns undefined if not found. */
  get(id: string): SharedTask | undefined {
    this.load();
    return structuredClone(this.tasks.find((t) => t.id === id));
  }

  listTasks(status?: string, owner?: string): SharedTask[] {
    this.load();
    return structuredClone(
      this.tasks.filter((t) => {
        if (status && t.status !== status) {
          return false;
        }
        if (owner && t.owner !== owner) {
          return false;
        }
        return true;
      }),
    );
  }

  releaseOwner(owner: string): SharedTask[] {
    return (
      this.mutate(() => {
        const released: SharedTask[] = [];
        for (const task of this.tasks) {
          if (
            task.owner === owner &&
            task.status !== "completed" &&
            task.status !== "cancelled"
          ) {
            task.owner = "";
            task.status = "pending";
            released.push(task);
          }
        }
        return released.length ? released : undefined;
      }) ?? []
    );
  }

  /** Clears the task store and persists the empty state; used for initialization when creating a new team. */
  initEmpty(): void {
    this.mutate(() => {
      this.tasks = [];
      this.nextId = 1;
      return true;
    });
  }
}
