import assert from "node:assert/strict";

import * as root from "@yukino.js/yukino";
import pkg from "@yukino.js/yukino/package.json" with { type: "json" };

const runtime: Record<keyof typeof root, string> = {
  SessionBusyError: "function",
  SessionDisposedError: "function",
  createAgentSession: "function",
  version: "string",
};
assert.deepEqual(
  Object.fromEntries(
    Object.entries(root).map(([key, value]) => [key, typeof value]),
  ),
  runtime,
);
assert.equal(root.version, pkg.version);

export async function run(
  options: root.AgentSessionOptions,
  input: root.PromptInput,
): Promise<root.PromptResult> {
  const session: root.AgentSession = await root.createAgentSession(options);
  try {
    return await session.prompt(input);
  } finally {
    await session.dispose();
  }
}
