import {
  RPC_COMMANDS,
  RPC_VERSION,
} from "../../../packages/yukino/src/rpc/constants.ts";
import { parseRpcRequest } from "../../../packages/yukino/src/rpc/protocol.ts";

const prompt = { text: "hello", attachments: [{ type: "text", text: "ok" }] };
const server = { server: "local" };
const page = { ...server, cursor: "page", limit: 4096 };
const restore = {
  sessionId: "test",
  cwd: "/source",
  destination: "/dest",
  copy: {
    sourceSessionId: "test",
    sourceRevision: 1,
    sourceLeafId: null,
    sourceCwd: "/source",
    destination: "/dest",
  },
};
const binding = {
  transferId: "734fb80e-f968-44b0-b6df-dd0ea008ef40",
  sessionId: "test",
  revision: 1,
};
const chunk = { ...binding, offset: 0, length: 1 };
const sha256 = "a".repeat(64);
const output = { scope: "tree", format: "html", redact: false };
const examples: Partial<
  Record<(typeof RPC_COMMANDS)[number], Record<string, unknown>>
> = {
  set_settings: {
    values: {
      theme: "light",
      display: { editor_padding: 0 },
      code_mode: { mode: "only" },
    },
    persist: true,
  },
  cycle_model: { direction: -1 },
  cycle_thinking: { direction: 1 },
  set_auto_compaction: { enabled: false },
  set_auto_retry: { enabled: true },
  prompt: { ...prompt, delivery: "steer" },
  steer: prompt,
  follow_up: prompt,
  set_queue_mode: { kind: "follow_up", mode: "all" },
  abort: { scope: "task", taskId: "task" },
  new_session: { cwd: "/tmp", persist: false },
  switch_session: restore,
  resume_session: restore,
  name_session: { name: "name" },
  set_metadata: { name: "n", tags: ["a"], archived: true },
  navigate: { entryId: null, summary: "focus" },
  label: { entryId: "e", label: null },
  fork: { entryId: "e" },
  import_session: { data: "{}", cwd: "/tmp" },
  export_session: output,
  export_session_begin: output,
  import_session_begin: { size: 4, sha256, cwd: "/tmp" },
  read_transfer_chunk: chunk,
  write_transfer_chunk: { ...chunk, data: "YQ==", sha256 },
  finish_transfer: binding,
  cancel_transfer: binding,
  set_model: { provider: "p", model: "m" },
  set_thinking: { level: "high" },
  compact: { instructions: "focus" },
  bash: { command: "pwd", excludeFromContext: true },
  stop_task: { taskId: "task" },
  stop_workflow: { runId: "run" },
  mcp_resources: page,
  mcp_templates: page,
  mcp_read: { ...server, uri: "file:///a" },
  mcp_register: { config: { name: "local" } },
  mcp_unregister: server,
  mcp_connect: server,
  mcp_disconnect: server,
  mcp_login: { ...server, callbackUrl: "http://localhost/" },
  mcp_logout: server,
  mcp_exposure: { ...server, tool: "read", exposure: "deferred" },
  diagnostics: { includeTranscript: true },
  interaction_response: {
    interactionId: "request",
    sessionId: "test",
    response: null,
  },
};
const cases = [];
for (const command of RPC_COMMANDS) {
  const args = examples[command] ?? {};
  const request = {
    type: "request",
    version: RPC_VERSION,
    commandId: "1",
    command,
    args,
  };
  parseRpcRequest(request);
  const variants: unknown[] = [args, {}, null, { ...args, unknown: true }];
  for (const key of Object.keys(args)) {
    if (key === "transferId") {
      for (const id of [
        "00000000-0000-0000-0000-000000000000",
        "ffffffff-ffff-ffff-ffff-ffffffffffff",
        "11111111-1111-1111-1111-111111111111",
      ]) {
        variants.push({ ...args, transferId: id });
      }
    }
    for (const value of [
      undefined,
      null,
      false,
      {},
      [],
      0,
      -1,
      1.5,
      4097,
      2 ** 32,
      Number.MAX_SAFE_INTEGER,
      2 ** 53,
      "",
      "😀".repeat(65),
      "😀".repeat(129),
    ]) {
      variants.push(JSON.parse(JSON.stringify({ ...args, [key]: value })));
    }
  }
  for (const args of variants) {
    const input = { ...request, args };
    let expected = null;
    try {
      expected = parseRpcRequest(input).args;
    } catch (error) {
      if (!(error instanceof Error) || error.name !== "ZodError") {
        throw error;
      }
    }
    cases.push({ input, expected });
  }
}
process.stdout.write(JSON.stringify({ commands: RPC_COMMANDS, cases }));
