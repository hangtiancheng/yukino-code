import { realpath, stat } from "node:fs/promises";

import { AgentSession } from "@/sdk/agent-session.js";
import type { AgentSessionOptions } from "@/sdk/types.js";
import { SessionManager } from "@/session/manager.js";

export async function createAgentSession(
  options: AgentSessionOptions = {},
): Promise<AgentSession> {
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
  return AgentSession.create(options, manager);
}
