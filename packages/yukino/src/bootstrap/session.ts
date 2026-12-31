import type { InvocationOptions } from "@/cli.js";
import { listSessions } from "@/session/index.js";

export function resolveSessionId(
  cwd: string,
  options: InvocationOptions,
): string | undefined {
  if (!options.continue) {
    return options.sessionId;
  }
  const session = listSessions(cwd).find(
    (entry) =>
      !entry.metadata.archived && !entry.error && entry.messageCount > 0,
  );
  if (!session) {
    throw new Error(
      "No session is available to continue in this directory. Use --cwd to select a project with saved sessions.",
    );
  }
  return session.id;
}
