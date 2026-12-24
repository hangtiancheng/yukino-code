import { randomUUID } from "node:crypto";

import { createChildLogger } from "@/logger/index.js";
import { PRIVATE_BOARD_ID_PREFIX } from "@/todo/constants.js";
import { validateTaskDependencies } from "@/todo/dependencies.js";
import type { StoredTask, TaskStore } from "@/todo/store.js";
import {
  applyTodoWrite,
  TodoWriteSchema,
  type TodoWriteInput,
} from "@/todo/write.js";

export * from "@/todo/constants.js";
export * from "@/todo/dependencies.js";
export * from "@/todo/progress.js";
export * from "@/todo/prompts.js";
export * from "@/todo/store.js";
export * from "@/todo/tools.js";
export * from "@/todo/write.js";

export type Task = StoredTask;
export type { TodoInput, TodoWriteInput } from "@/todo/write.js";

export interface TaskBoard {
  readonly boardId: string;
  write(input: TodoWriteInput): Task[];
}

const log = createChildLogger({ module: "todo" });

export class TaskList implements TaskBoard {
  private tasks: Task[] = [];
  private nextId = 1;
  private store?: TaskStore;
  private listeners = new Set<(tasks: Task[]) => void>();
  private memoryId = `${PRIVATE_BOARD_ID_PREFIX}${randomUUID()}`;

  constructor(store?: TaskStore) {
    if (store) {
      this.useStore(store);
    }
  }

  get boardId(): string {
    return this.store?.boardId ?? this.memoryId;
  }

  useStore(store?: TaskStore): void {
    const loaded = store?.load() ?? { tasks: [], nextId: 1 };
    validateTaskDependencies(loaded.tasks);
    if (!store) {
      this.memoryId = `${PRIVATE_BOARD_ID_PREFIX}${randomUUID()}`;
    }
    this.store = store;
    this.tasks = loaded.tasks;
    this.nextId = loaded.nextId;
    this.emitChange();
  }

  subscribe(listener: (tasks: Task[]) => void): () => void {
    this.listeners.add(listener);
    listener(this.list());
    return () => {
      this.listeners.delete(listener);
    };
  }

  private emitChange(): void {
    for (const listener of this.listeners) {
      try {
        listener(this.list());
      } catch (error) {
        log.error({ error }, "task subscriber failed");
      }
    }
  }

  get(id: string): Task | undefined {
    return structuredClone(this.tasks.find((task) => task.id === id));
  }

  list(): Task[] {
    return structuredClone(this.tasks);
  }

  write(input: TodoWriteInput): Task[] {
    const parsed = TodoWriteSchema.parse(input);
    if (!parsed.todos?.length && !parsed.deleteIds?.length) {
      return this.list();
    }
    const apply = ({ tasks, nextId }: { tasks: Task[]; nextId: number }) =>
      applyTodoWrite(tasks, nextId, parsed, { createTask: (task) => task });
    const result = this.store
      ? this.store.update(apply)
      : apply({ tasks: this.tasks, nextId: this.nextId });
    this.tasks = result.tasks;
    this.nextId = result.nextId;
    this.emitChange();
    return this.list();
  }
}
