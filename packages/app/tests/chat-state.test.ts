import assert from "node:assert/strict";

import {
  chatReducer,
  initialChatState,
  type ChatItem,
  type ChatState,
} from "@renderer/lib/chat-state.ts";
import type { BridgeEvent, ToolContentBlock } from "@shared/ipc-types.ts";
import { test } from "vitest";

type ToolItem = Extract<ChatItem, { kind: "tool" }>;
type UserItem = Extract<ChatItem, { kind: "user" }>;

const reduce = (events: BridgeEvent[]): ChatState =>
  events.reduce(
    (state, event) => chatReducer(state, { type: "event", event }),
    initialChatState,
  );

function toolItem(state: ChatState, index: number): ToolItem {
  const item = state.items[index];
  assert.ok(item?.kind === "tool");
  return item;
}

function userItem(state: ChatState, index: number): UserItem {
  const item = state.items[index];
  assert.ok(item?.kind === "user");
  return item;
}

test("project trust stays out of chat while ordinary questions remain after resolution", () => {
  const requests: BridgeEvent[] = (["project_trust", "question"] as const).map(
    (purpose) => ({
      type: "ask_request",
      data: {
        id: purpose,
        purpose,
        questions: [
          {
            question: "Trust project resources?",
            multiSelect: false,
            options: [{ label: "deny" }],
          },
        ],
      },
    }),
  );
  const state = reduce(requests);
  assert.equal(state.approvals.length, 2);
  assert.equal(state.items.length, 1);
  const settled = reduce([
    ...requests,
    { type: "ask_resolved", data: { id: "project_trust" } },
    { type: "ask_resolved", data: { id: "question" } },
  ]);
  assert.deepEqual(settled.approvals, []);
  assert.equal(settled.items.length, 1);
  const item = settled.items[0];
  assert.ok(
    item.kind === "ask" && item.answered && item.payload.purpose === "question",
  );
});

test("stopping a run settles every pending tool and streaming row", () => {
  const state = reduce([
    { type: "run_state", data: { streaming: true } },
    { type: "thinking_text", data: { text: "checking" } },
    {
      type: "tool_use",
      data: { toolId: "read", toolName: "ReadFile", args: {} },
    },
    { type: "stream_text", data: { text: "partial" } },
    { type: "run_state", data: { streaming: false } },
  ]);
  assert.equal(state.streaming, false);
  assert.ok(
    state.items.every((item) =>
      item.kind === "tool"
        ? !item.running
        : item.kind === "assistant"
          ? !item.streaming
          : true,
    ),
  );
});

test("preserves full tool output and structured image results", () => {
  const output = "a".repeat(12_000);
  const image: ToolContentBlock = {
    type: "image",
    source: { type: "base64", data: "AA==", media_type: "image/png" },
  };
  const state = reduce([
    {
      type: "tool_use",
      data: { toolId: "tool", toolName: "ReadFile", args: {} },
    },
    {
      type: "tool_result",
      data: {
        toolId: "tool",
        toolName: "ReadFile",
        output,
        contentBlocks: [image],
        isError: false,
        elapsed: 5,
      },
    },
  ]);
  const item = toolItem(state, 0);
  assert.equal(item.output, output);
  assert.deepEqual(item.contentBlocks, [image]);
});

test("session replay pairs tool results without showing tool carriers as user prompts", () => {
  const state = reduce([
    {
      type: "history",
      data: {
        sessionId: "resumed",
        messages: [
          { role: "user", content: "inspect file", timestamp: 0 },
          {
            role: "assistant",
            content: "",
            timestamp: 1,
            toolUses: [
              {
                toolUseId: "read",
                toolName: "ReadFile",
                arguments: { file_path: "a.ts" },
              },
            ],
          },
          {
            role: "user",
            content: "tool result",
            timestamp: 2,
            toolResults: [
              { toolUseId: "read", content: "file body", isError: false },
            ],
          },
        ],
      },
    },
  ]);
  assert.deepEqual(
    state.items.map((item) => item.kind),
    ["user", "tool"],
  );
  assert.equal(toolItem(state, 1).output, "file body");
});

test("resuming a session clears activity indicators from the previous session", () => {
  const state = reduce([
    {
      type: "subagent",
      data: {
        type: "started",
        toolCallId: "agent",
        role: "reviewer",
        background: true,
      },
    },
    { type: "history", data: { sessionId: "restored", messages: [] } },
  ]);
  assert.equal(state.activeSubagents, 0);
  assert.equal(state.activeSessionId, "restored");
});

test("initialization failures stay in the recovery screen instead of accumulating chat errors", () => {
  const failure: BridgeEvent = {
    type: "init_state",
    data: { ok: false, kind: "project", error: "The project no longer exists" },
  };
  const state = reduce([failure, failure, failure]);
  assert.equal(state.items.length, 0);
  assert.equal(state.initializing, false);
});

test("live shell output is replaced by the complete final result and keeps elapsed seconds", () => {
  const state = reduce([
    {
      type: "tool_use",
      data: { toolId: "shell", toolName: "Bash", args: { command: "pwd" } },
    },
    { type: "tool_output", data: { toolId: "shell", output: "first" } },
    { type: "tool_output", data: { toolId: "shell", output: " second" } },
    {
      type: "tool_result",
      data: {
        toolId: "shell",
        toolName: "Bash",
        output: "complete",
        isError: false,
        elapsed: 1.2,
      },
    },
  ]);
  const item = toolItem(state, 0);
  assert.equal(item.output, "complete");
  assert.equal(item.elapsed, 1.2);
  assert.equal(item.running, false);
});

test("session replay restores excluded shell commands and structured tool content", () => {
  const image: ToolContentBlock = {
    type: "image",
    source: { type: "base64", data: "AA==", media_type: "image/png" },
  };
  const state = reduce([
    {
      type: "history",
      data: {
        sessionId: "resumed",
        messages: [
          {
            role: "user",
            content: "shell context",
            timestamp: 0,
            userBash: {
              command: "pwd",
              output: "/project",
              isError: false,
              excludeFromContext: true,
              elapsed: 0.1,
              status: "completed",
            },
          },
          {
            role: "assistant",
            content: "",
            timestamp: 1,
            toolUses: [
              { toolUseId: "read", toolName: "ReadFile", arguments: {} },
            ],
          },
          {
            role: "user",
            content: "",
            timestamp: 2,
            toolResults: [
              {
                toolUseId: "read",
                content: "image",
                isError: false,
                contentBlocks: [image],
              },
            ],
          },
        ],
      },
    },
  ]);
  assert.equal(userItem(state, 0).text, "!!pwd");
  assert.equal(toolItem(state, 1).output, "/project");
  assert.deepEqual(toolItem(state, 2).contentBlocks, [image]);
});

test("loop completion preserves the busy state until all queued SDK runs settle", () => {
  const state = reduce([
    { type: "run_state", data: { streaming: true } },
    { type: "stream_text", data: { text: "First run" } },
    { type: "loop_complete", data: { stopReason: "end_turn" } },
    { type: "stream_text", data: { text: "Queued run" } },
  ]);
  assert.equal(state.streaming, true);
  const settled = chatReducer(state, {
    type: "event",
    event: { type: "run_state", data: { streaming: false } },
  });
  assert.equal(settled.streaming, false);
});

test("reminders and attachments stay in history but do not appear in chat", () => {
  const messages: import("@shared/ipc-types").HistoryMessage[] = [
    {
      role: "user",
      content: "<system-reminder>\nprivate\n</system-reminder>",
      timestamp: 1,
    },
    {
      role: "user",
      content: 'Read @a.ts\n\n<file path="a.ts">\nsource\n</file>',
      timestamp: 2,
    },
    { role: "assistant", content: "Use <div> for HTML", timestamp: 3 },
  ];
  const original = structuredClone(messages);
  const state = reduce([
    { type: "history", data: { sessionId: "one", messages } },
    { type: "user_input", data: { id: "blank", text: "\u200B " } },
    {
      type: "user_input",
      data: {
        id: "reminder",
        text: "<system-reminder>secret</system-reminder>",
      },
    },
  ]);
  assert.deepEqual(
    state.items.map((item) => "text" in item && item.text),
    ["Read @a.ts", "Use <div> for HTML"],
  );
  assert.deepEqual(messages, original);
});
