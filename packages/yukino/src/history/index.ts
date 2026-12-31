import { randomUUID } from "node:crypto";
import { isAbsolute } from "node:path";

import { lte, sql } from "drizzle-orm";
import { z } from "zod";

import { MAX_HISTORY_ENTRIES } from "@/history/constants.js";
import { projectKey } from "@/storage/index.js";
import { commandUsage, inputs, projects } from "@/storage/schema.js";
import { withYukinoDatabase, type SqliteDatabase } from "@/storage/sqlite.js";
import { canonicalPath } from "@/utils/paths.js";

export * from "@/history/constants.js";

const TimestampSchema = z.number().int().nonnegative();
export const UserInputSchema = z.object({
  id: z.uuid(),
  timestamp: TimestampSchema,
});
export type UserInput = z.infer<typeof UserInputSchema>;
const ProjectInfoSchema = z.strictObject({
  projectKey: z.string().regex(/^[a-f0-9]{64}$/u),
  cwd: z.string().refine(isAbsolute),
  createdAt: TimestampSchema,
});
export type ProjectInfo = z.infer<typeof ProjectInfoSchema>;
const InputEntrySchema = z.strictObject({
  type: z.literal("input"),
  id: z.uuid(),
  timestamp: TimestampSchema,
  cwd: z.string().refine(isAbsolute),
  sessionId: z
    .string()
    .regex(/^[A-Za-z0-9_-]+$/u)
    .nullable(),
  source: z.enum(["cli", "ws", "print", "rpc", "acp", "sdk"]),
  text: z.string().min(1),
  commandName: z.string().min(1).nullable(),
});
export type InputEntry = z.infer<typeof InputEntrySchema>;
export type InputOptions = Pick<
  InputEntry,
  "cwd" | "sessionId" | "source" | "text"
> & { commandName?: string | null };
const CommandUsageSchema = z.strictObject({
  usageCount: z.number().int().nonnegative(),
  lastUsedAt: TimestampSchema,
});
export type CommandUsage = z.infer<typeof CommandUsageSchema>;
function activityStore<T>(
  operation: (database: SqliteDatabase) => T,
  create = false,
): T | undefined {
  return withYukinoDatabase(operation, create);
}

function updateActivity(operation: (database: SqliteDatabase) => void): void {
  activityStore((database) => {
    database.transaction(operation, { behavior: "immediate" });
  }, true);
}

export function insertProject(database: SqliteDatabase, cwd: string): void {
  database
    .insert(projects)
    .values({ projectKey: projectKey(cwd), cwd, createdAt: Date.now() })
    .onConflictDoNothing({ target: projects.projectKey })
    .run();
}

export function registerProject(cwd: string): void {
  const canonical = canonicalPath(cwd);
  withYukinoDatabase((database) => {
    insertProject(database, canonical);
  }, true);
}

export function recordInput(options: InputOptions): InputEntry {
  const input = InputEntrySchema.parse({
    ...options,
    type: "input",
    id: randomUUID(),
    timestamp: Date.now(),
    cwd: canonicalPath(options.cwd),
    commandName: options.commandName ?? null,
  });
  updateActivity((database) => {
    insertProject(database, input.cwd);
    const { type: _type, ...values } = input;
    const row = database
      .insert(inputs)
      .values(values)
      .returning({ seq: inputs.seq })
      .get();
    database
      .delete(inputs)
      .where(lte(inputs.seq, row.seq - MAX_HISTORY_ENTRIES))
      .run();
    if (input.commandName !== null) {
      database
        .insert(commandUsage)
        .values({
          name: input.commandName,
          usageCount: 1,
          lastUsedAt: input.timestamp,
        })
        .onConflictDoUpdate({
          target: commandUsage.name,
          set: {
            usageCount: sql`${commandUsage.usageCount} + 1`,
            lastUsedAt: sql`max(${commandUsage.lastUsedAt}, ${input.timestamp})`,
          },
        })
        .run();
    }
  });
  return input;
}

export function loadInputs(): InputEntry[] {
  return (
    activityStore((database) =>
      database
        .select()
        .from(inputs)
        .orderBy(inputs.seq)
        .all()
        .map(({ seq: _seq, ...row }) =>
          InputEntrySchema.parse({ type: "input", ...row }),
        ),
    ) ?? []
  );
}
export function loadInputTexts(): string[] {
  return loadInputs()
    .map((input) => input.text)
    .filter((text, index, texts) => index === 0 || text !== texts[index - 1]);
}
export function getCommandUsage(): Record<string, CommandUsage> {
  return (
    activityStore((database) =>
      Object.fromEntries(
        database
          .select()
          .from(commandUsage)
          .all()
          .map(({ name, ...usage }) => [
            z.string().parse(name),
            CommandUsageSchema.parse(usage),
          ]),
      ),
    ) ?? {}
  );
}
export function listProjects(): ProjectInfo[] {
  return (
    activityStore((database) =>
      database
        .select()
        .from(projects)
        .orderBy(projects.projectKey)
        .all()
        .map((row) => ProjectInfoSchema.parse(row)),
    ) ?? []
  );
}
