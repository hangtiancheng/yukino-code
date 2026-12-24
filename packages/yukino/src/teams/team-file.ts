import { basename, join } from "node:path";

import { eq } from "drizzle-orm";
import z from "zod";

import { projectKey, yukinoPath } from "@/storage/index.js";
import { roster } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";
import {
  TEAM_NAME_EMPTY_ERROR,
  TEAM_NAME_SLUG_PATTERN,
  TEAMS_DIR_NAME,
} from "@/teams/constants.js";

/** Metadata for a single team member. */
export const TeamMemberEntrySchema = z.object({
  agentId: z.string(),
  name: z.string(),
  agentType: z.string().optional(),
  model: z.string().optional(),
  joinedAt: z.number(),
  worktreePath: z.string().optional(),
  isActive: z.boolean(),
});

export type TeamMemberEntry = z.infer<typeof TeamMemberEntrySchema>;

/**
 * On-disk team roster, stored in the team database.
 *
 * The in-memory Member carries a mailbox, cancel callback, and UI state — none of
 * which can be serialized — so what gets persisted is this pure-metadata structure,
 * with both sides correlated by member name.
 *
 * This file serves Leader-side cross-restart continuity: TeamManager.get()
 * hydrates the roster and marks interrupted runtimes inactive.
 */
const TeamFileSchema = z.object({
  name: z.string(),
  description: z.string().optional(),
  createdAt: z.number(),
  leaderAgentId: z.string(),
  permissionMode: z.enum([
    "default",
    "acceptEdits",
    "plan",
    "bypassPermissions",
  ]),
  members: z.array(TeamMemberEntrySchema),
});

export type TeamFile = z.infer<typeof TeamFileSchema>;

/**
 * Project-scoped root directory for team data. The canonical cwd is
 * hashed so unrelated projects cannot restore, list, mutate, or delete each
 * other's teams.
 */
export function teamsBaseDir(cwd: string): string {
  return yukinoPath(TEAMS_DIR_NAME, projectKey(cwd));
}

/**
 * Compresses a team name into a valid directory name: all non-alphanumeric characters
 * are replaced with hyphens and the result is lowercased. This slug is also the
 * canonical identity used by TeamManager, while the roster retains the display name.
 */
export function sanitizeTeamName(name: string): string {
  if (!name.trim()) {
    throw new Error(TEAM_NAME_EMPTY_ERROR);
  }
  return name.replace(TEAM_NAME_SLUG_PATTERN, "-").toLowerCase();
}

export function teamDir(cwd: string, name: string): string {
  return join(teamsBaseDir(cwd), sanitizeTeamName(name));
}

/**
 * Lists every team in one project namespace, identified by its (already
 * sanitized) directory name. Returns an empty list when the base dir does
 * not exist. Used to sweep residual teams left behind by previous sessions.
 */
export function listTeamNames(cwd: string): string[] {
  return (
    withYukinoDatabase((database) =>
      database
        .select({ team: roster.team })
        .from(roster)
        .where(eq(roster.namespace, teamsBaseDir(cwd)))
        .all()
        .map(({ team }) => basename(team)),
    ) ?? []
  );
}

/**
 * Reads team configuration. Returns null when the file does not exist or fails to
 * parse/validate, allowing the caller to treat it as "team not found" rather than
 * propagating an exception.
 */
export function readTeamFile(cwd: string, name: string): TeamFile | null {
  try {
    return (
      withYukinoDatabase((database) => {
        const payload = database
          .select({ payload: roster.payload })
          .from(roster)
          .where(eq(roster.team, teamDir(cwd, name)))
          .get()?.payload;
        return typeof payload === "string"
          ? TeamFileSchema.parse(JSON.parse(payload))
          : null;
      }) ?? null
    );
  } catch {
    return null;
  }
}

export function writeTeamFile(
  cwd: string,
  name: string,
  file: TeamFile,
  removedMembers: string[] = [],
): void {
  try {
    const team = teamDir(cwd, name);
    withYukinoDatabase((database) => {
      database.transaction(
        (transaction) => {
          const payload = transaction
            .select({ payload: roster.payload })
            .from(roster)
            .where(eq(roster.team, teamDir(cwd, name)))
            .get()?.payload;
          let next = file;
          if (typeof payload === "string") {
            try {
              const current = TeamFileSchema.parse(JSON.parse(payload));
              const incomingNames = new Set(
                file.members.map((member) => member.name),
              );
              next = {
                ...file,
                members: [
                  ...current.members.filter(
                    (member) =>
                      !incomingNames.has(member.name) &&
                      !removedMembers.includes(member.name),
                  ),
                  ...file.members,
                ],
              };
            } catch {
              // Replace a malformed roster with the in-memory snapshot.
            }
          }
          const nextPayload = JSON.stringify(next);
          transaction
            .insert(roster)
            .values({
              team,
              namespace: teamsBaseDir(cwd),
              payload: nextPayload,
            })
            .onConflictDoUpdate({
              target: roster.team,
              set: { payload: nextPayload },
            })
            .run();
        },
        { behavior: "immediate" },
      );
    }, true);
  } catch {
    // Team roster persistence is best-effort.
  }
}
