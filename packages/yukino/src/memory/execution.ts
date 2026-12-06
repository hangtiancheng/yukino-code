import { randomUUID } from "node:crypto";

import type { ExecutionContext } from "@/runtime/context.js";
import { newSessionId } from "@/session/index.js";

export function memoryExecutionContext(
  parent?: ExecutionContext,
): ExecutionContext {
  const scope = parent?.scope ?? { sessionId: newSessionId() };
  return {
    sessionId: scope.sessionId,
    runId: randomUUID(),
    parentRunId: parent?.runId,
    agentId: parent?.agentId ?? "memory",
    purpose: "memory",
    scope,
  };
}
