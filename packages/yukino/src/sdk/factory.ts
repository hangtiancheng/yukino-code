import { realpath, stat } from "node:fs/promises";

import { AgentSession } from "@/sdk/agent-session.js";
import type { CreateAgentSessionOptions } from "@/sdk/types.js";
import { SessionManager } from "@/session/manager.js";

export async function createAgentSession(
  options: CreateAgentSessionOptions = {},
): Promise<{ session: AgentSession; sessionManager: SessionManager }> {
  options.signal?.throwIfAborted();
  const cwd = await realpath(
    options.cwd ?? options.sessionManager?.cwd ?? process.cwd(),
  );
  if (!(await stat(cwd)).isDirectory()) {
    throw new Error("Session cwd must be a directory");
  }
  const manager =
    options.sessionManager ??
    SessionManager.create(cwd, { persist: options.persist });
  if (manager.cwd !== cwd) {
    throw new Error("SessionManager cwd does not match session cwd");
  }
  const session = await AgentSession.create(options, manager);
  return { session, sessionManager: manager };
}
