import { parentPort } from "node:worker_threads";

import type { SessionSummary } from "@shared/ipc-types";
import { listAllSessions } from "@yukino.js/yukino/session";
import { displayMessage } from "@yukino.js/yukino/utils";

const port = parentPort!;
port.on("message", () => {
  const sessions: SessionSummary[] = listAllSessions().map((session) => ({
    id: session.id,
    firstMessage: session.metadata.name || displayMessage(session.firstMessage),
    archived: session.metadata.archived ?? false,
    tags: session.metadata.tags ?? [],
    messageCount: session.messageCount,
    modTime: session.modTime.getTime(),
    cwd: session.cwd,
    projectKey: session.projectKey,
    lastUserMessageTime: session.lastUserMessageTime?.getTime() ?? null,
  }));
  port.postMessage(sessions);
});
