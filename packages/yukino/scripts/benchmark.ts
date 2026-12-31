import { strict as assert } from "node:assert";

import { cjkByteSample, cjkLayoutSample } from "../tests/fixtures/cjk.js";

import { chatReducer, initialState } from "#/hooks/use-chat.js";
import { sessionConfig } from "@/acp/session-config.js";
import { CODE_MODE_RECOVERY_RECORD } from "@/code-mode/constants.js";
import { JsonlDecoder } from "@/rpc/jsonl.js";
import { sessionTreeRows } from "@/session/actions.js";
import { SessionManager } from "@/session/manager.js";
import {
  createSessionHeader,
  getDocumentTree,
  getEntryPath,
  rebuildFromSession,
  validateDocument,
  type SessionMessage,
  type SessionRecord,
} from "@/session/records.js";
import { validateTaskDependencies } from "@/todo/dependencies.js";
import { takeUtf8Prefix } from "@/tools/shell-output.js";
import { layoutInputRows } from "@/ui/input-navigation.js";
import { WORKFLOW_JOURNAL_FORMAT } from "@/workflow/constants.js";
import { rebuildWorkflowJournal } from "@/workflow/journal.js";
import type { JournalEntry } from "@/workflow/schema.js";

function measure(label: string, run: () => void) {
  run();
  const samples = Array.from({ length: 7 }, () => {
    const start = performance.now();
    run();
    return performance.now() - start;
  });
  samples.sort((a, b) => a - b);
  console.log(`${label}\t${samples[3].toFixed(3)} ms`);
}

const chunk = Buffer.alloc(256, 97);
measure("RPC 4096 x 256 B", () => {
  const decoder = new JsonlDecoder();
  for (let i = 0; i < 4096; i++) {
    decoder.push(chunk);
  }
  assert.equal(decoder.finish()[0].length, 1048576);
});

const ids = Array.from({ length: 10000 }, (_, i) => String(i + 1));
const tasks = [
  { id: "0", blocks: ids, blockedBy: [] },
  ...ids.map((id) => ({ id, blockedBy: ["0"], blocks: [] })),
];
measure("Task graph 10000 edges", () => {
  validateTaskDependencies(tasks);
});

const models = ids.slice(0, 5000).map((model) => ({
  model,
  name: "a",
  protocol: "anthropic" as const,
  base_url: "https://example.org",
  thinking: undefined,
  reasoning: undefined,
  context_window: undefined,
  max_output_tokens: undefined,
}));
measure("ACP 5000 models", () => {
  sessionConfig({
    getAvailableModels: () => models,
    getModel: () => models[models.length - 1],
  });
});

const records: SessionRecord[] = ids.slice(0, 4000).map((entryId, i) => ({
  type: "message",
  entryId,
  parentId: ids[i - 1] ?? null,
  revision: i + 1,
  timestamp: i,
  message: { role: "user", content: "hello", timestamp: i },
}));
records.push({ type: "active_leaf", leafId: "4000", revision: 4001 });
measure("Validate 4000 messages", () => {
  assert.equal(
    validateDocument(createSessionHeader(), records).entries.length,
    4000,
  );
});

const document = validateDocument(createSessionHeader(), records);
measure("Session path 300 x depth 20 in 4000 entries", () => {
  for (let i = 0; i < 300; i++) {
    assert.equal(getEntryPath(document, "20").length, 20);
  }
});
const tree = getDocumentTree(document);
const rows = sessionTreeRows(tree, document.leafId);
console.log(
  `Session tree 4000 entries\t${Buffer.byteLength(JSON.stringify(rows))} bytes`,
);

const unicode = cjkByteSample.repeat(100_000);
measure("CJK UTF-8 prefix 100 x 4 KiB", () => {
  for (let i = 0; i < 100; i++) {
    assert.equal(
      takeUtf8Prefix(unicode, 4096),
      cjkByteSample.repeat(341) + cjkByteSample[0],
    );
  }
});

let transcript = chatReducer(initialState, {
  kind: "message",
  message: {
    type: "ask_user",
    data: { id: "pending", purpose: "question", questions: [] },
  },
});
for (let i = 0; i < 1000; i++) {
  transcript = chatReducer(transcript, {
    kind: "message",
    message: { type: "replay_user", data: { content: "sample" } },
  });
}
measure("Remote 2000 deltas with a pinned question", () => {
  let state = transcript;
  for (let i = 0; i < 2000; i++) {
    state = chatReducer(state, {
      kind: "message",
      message: { type: "stream_text", data: { text: "x" } },
    });
  }
  assert.equal(state.items[0].id, "pending");
  const last = state.items.at(-1);
  assert(last?.kind === "assistant" && last.content.length === 2000);
});

const scope = "root";
const entries: JournalEntry[] = [
  {
    kind: "header",
    format: WORKFLOW_JOURNAL_FORMAT,
    scope,
    fingerprint: "a",
    source: "",
    args: null,
    environment: {
      cwd: "",
      maxConcurrency: 1,
      budgetTotal: null,
      declarations: "",
    },
    runtime: "",
    startedAt: 1,
    deadline: 9,
    budgetSpent: 0,
  },
];
for (let id = 1; id <= 10000; id++) {
  entries.push(
    { kind: "call", scope, call: { id, name: "log", args: {} } },
    { kind: "started", scope, id },
    {
      kind: "outcome",
      scope,
      id,
      seq: id,
      now: 0,
      outcome: { ok: true, value: { data: null, budgetSpent: 0 } },
    },
  );
}
measure("Journal 10000 calls", () => {
  assert.equal(
    rebuildWorkflowJournal(entries).get(scope)?.outcomes.length,
    10000,
  );
});

const manager = SessionManager.create(process.cwd(), { persist: false });
for (let i = 0; i < 2000; i++) {
  manager.append({ role: "assistant", content: "hello" });
}
measure("Navigate 200 x depth 2000", () => {
  for (let i = 0; i < 200; i++) {
    manager.resolveNavigation(manager.leafId);
  }
});

const saved = ids.slice(0, 2000).flatMap<SessionMessage>((id, timestamp) => [
  {
    role: "assistant",
    content: "",
    tool_uses: [{ tool_name: "CodeMode", tool_use_id: id }],
    timestamp,
  },
  {
    role: "system",
    type: CODE_MODE_RECOVERY_RECORD,
    content: JSON.stringify({ id, result: { output: "ok", isError: false } }),
    timestamp,
  },
]);
measure("Recover 2000 calls", () => {
  assert.equal(rebuildFromSession(saved).length, 4000);
});

const lines = Array.from({ length: 500 }, () => cjkLayoutSample.repeat(5));
measure("Layout 500 CJK and emoji lines", () => layoutInputRows(lines, 80));
