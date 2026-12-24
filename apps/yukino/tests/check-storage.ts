import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";

import {
  appendCodeModeRecord,
  codeModeStore,
  readCodeModeRuns,
} from "../../../packages/yukino/src/code-mode/persistence.ts";
import { persistPreferences } from "../../../packages/yukino/src/config/preferences.ts";
import { FileHistory } from "../../../packages/yukino/src/file-history/index.ts";
import {
  getCommandUsage,
  loadInputTexts,
  recordInput,
} from "../../../packages/yukino/src/history/index.ts";
import { MCPTokenStore } from "../../../packages/yukino/src/mcp/oauth.ts";
import {
  readProjectTrust,
  writeProjectTrust,
} from "../../../packages/yukino/src/project/trust.ts";
import {
  loadSession,
  saveMessage,
} from "../../../packages/yukino/src/session/index.ts";
import {
  branchSummaryPayload,
  extendValidatedSession,
  getSessionLockPath,
  makeArtifact,
  readSessionDocument,
} from "../../../packages/yukino/src/session/records.ts";
import { FileMailbox } from "../../../packages/yukino/src/teams/file-mailbox.ts";
import { TaskStore } from "../../../packages/yukino/src/todo/store.ts";
import { ReadFileTool } from "../../../packages/yukino/src/tools/read-file.ts";
import { ToolRegistry } from "../../../packages/yukino/src/tools/registry.ts";

const home = process.env.HOME;
assert.ok(home);
const sessionId = "bridge";
const cwd = process.cwd();
persistPreferences({
  display: { show_thinking: false },
  code_mode: { inline_budget: 73 },
});
const runtime = loadSession(cwd, "runtime")[0].state;
assert.ok(runtime);
assert.equal(runtime.provider.model, "go-model");
assert.equal(runtime.thinking, "low");
const registry = new ToolRegistry();
registry.register(new ReadFileTool());
assert.deepEqual(
  runtime.tools,
  registry.snapshotDeclarations(() => "b".repeat(64)),
);
saveMessage(cwd, "runtime", {
  role: "system",
  content: "",
  type: "session_runtime_state",
  timestamp: 1001,
  state: {
    ...runtime,
    provider: { ...runtime.provider, model: "ts-model" },
    thinking: "high",
  },
});
const branch = loadSession(cwd, "branch");
assert.equal(branch.length, 1);
const summary = branchSummaryPayload(branch[0]);
assert.equal(summary.sourceSessionId, "branch");
assert.equal(summary.sourcePathEntryIds.length, 1);
assert.equal(summary.targetLeafId, null);
assert.equal(summary.description, "decisions");
assert.equal(summary.summary, "reference <data>");
assert.deepEqual(summary.details, {
  readFiles: ["[workspace]/read.go"],
  modifiedFiles: ["[workspace]/edited.ts"],
});
const compacted = loadSession(cwd, "compacted");
assert.deepEqual(compacted[0].type, "compact_boundary");
assert.ok(typeof compacted[0].content === "string");
assert.deepEqual(JSON.parse(compacted[0].content), {
  summary: "saved",
  keep: [],
  details: {
    readFiles: ["[workspace]/read.go", "[workspace]/edited.ts"],
    modifiedFiles: ["[workspace]/edited.ts"],
  },
});
const messages = loadSession(cwd, sessionId);
assert.equal(messages[0].content, "from Go");
assert.equal(messages[2].tool_results?.[0].content, "result");
const files = new FileHistory(sessionId);
const first = files.getSnapshots()[0];
assert.equal(first.entryId, process.argv[2]);
assert.equal(new TaskStore(sessionId).load().tasks[0].subject, "bridge test");
assert.equal(new FileMailbox(home, "bob").receiveSync()[0].text, "from Go");
assert.equal(getCommandUsage()['a<"&'].usageCount, 1);
assert.deepEqual(loadInputTexts(), ["from Go"]);
new FileMailbox(home, "alice").sendSync("bob", "from TS");
recordInput({ cwd, sessionId, source: "sdk", text: "from TS" });
const next = saveMessage(cwd, sessionId, {
  role: "assistant",
  content: "from TS",
  timestamp: 1000.125,
  file_operations: { readFiles: ["[workspace]/来自.ts"], modifiedFiles: [] },
});
files.makeSnapshot(next, "from TS");
files.rewind(first.id);
assert.equal(readFileSync(process.argv[3], "utf8"), "v1");
const path = getSessionLockPath(cwd, sessionId);
const doc = readSessionDocument(path);
assert.ok(doc);
assert.deepEqual(doc.metadata, { name: "跨平台", tags: ["go"] });
const updated = extendValidatedSession(
  doc,
  [
    {
      type: "metadata",
      revision: doc.revision + 1,
      metadata: { tags: ["ts"] },
    },
  ],
  path,
);
const artifact = makeArtifact(
  Buffer.from(JSON.stringify({ output: "artifact output" })),
  "application/json",
  updated.revision + 1,
);
extendValidatedSession(updated, [artifact], path);
saveMessage(cwd, sessionId, {
  role: "assistant",
  content: "",
  timestamp: 1001,
  tool_uses: [{ tool_use_id: "call2", tool_name: "ReadFile" }],
});
saveMessage(cwd, sessionId, {
  role: "user",
  content: "",
  timestamp: 1002,
  tool_results: [
    {
      tool_use_id: "call2",
      content: "preview",
      artifact: {
        id: artifact.artifactId,
        hash: artifact.sha256,
        size: artifact.length,
        mimeType: artifact.mimeType,
      },
    },
  ],
});

const identity = createHash("sha256").update(cwd).digest("hex");
assert.equal(readProjectTrust(identity)?.fingerprint, "a".repeat(64));
writeProjectTrust(cwd, identity, "b".repeat(64));
const tokens = new MCPTokenStore(home, "interop<&>");
assert.equal((await tokens.read())?.tokens?.access_token, "synthetic");
await tokens.write({
  binding: "interop<&>",
  tokens: { access_token: "from-ts", token_type: "Bearer" },
});
const codePath = getSessionLockPath(cwd, "code");
const runs = readCodeModeRuns(codePath);
assert.equal(codeModeStore(runs).value, "go-value");
const run = runs.get("go-call");
assert.ok(run);
const { outcome } = run.journal[0];
assert.ok(outcome.ok);
assert.partialDeepStrictEqual(outcome.value, { output: "go-value" });
saveMessage(cwd, "code", {
  role: "assistant",
  timestamp: 3,
  content: "",
  tool_uses: [{ tool_use_id: "ts-call", tool_name: "CodeMode" }],
});
appendCodeModeRecord(codePath, {
  kind: "start",
  id: "ts-call",
  start: run.start,
  fingerprint: "ts-test",
});
appendCodeModeRecord(codePath, {
  kind: "finished",
  id: "ts-call",
  result: { output: "done", isError: false },
  store: { value: "ts-value" },
});
