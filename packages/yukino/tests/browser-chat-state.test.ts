import { describe, expect, it } from "vitest";

import { incomingMessages } from "@/remote/browser/src/hooks/incoming.js";
import {
  chatReducer,
  initialState,
} from "@/remote/browser/src/hooks/use-chat.js";
import type { ServerMessage } from "@/remote/protocol.js";

describe("browser transcript identity", () => {
  it("keeps actual runtime status separate from UI token counters and clears stale session data", () => {
    const snapshot = {
      observedAt: 1,
      sessionId: "s1",
      model: "local",
      contextWindow: 1000,
      request: null,
      run: null,
      session: null,
      history: [],
      cache: {
        policy: { mode: "off" as const, bestEffort: true as const },
        warmingMode: "off" as const,
        warming: { state: "off" as const, skipReason: "disabled" },
      },
    };
    const state = chatReducer(initialState, {
      kind: "message",
      message: { type: "runtime_status", data: snapshot },
    });
    expect(state.runtimeStatus).toEqual(snapshot);
    expect(state.usage).toBeNull();
    const cleared = chatReducer(state, {
      kind: "message",
      message: { type: "clear", data: null },
    });
    expect(cleared.runtimeStatus).toBeNull();
  });
  it("does not close a new plan approval when an older request settles", () => {
    const state = chatReducer(initialState, {
      kind: "message",
      message: {
        type: "plan_approval_request",
        data: {
          id: "new-plan",
          planPath: "/plan",
          planContent: "current plan",
        },
      },
    });
    const unchanged = chatReducer(state, {
      kind: "message",
      message: { type: "plan_approval_closed", data: { id: "old-plan" } },
    });
    expect(unchanged.planApproval?.id).toBe("new-plan");
    const settled = chatReducer(unchanged, {
      kind: "message",
      message: { type: "plan_approval_closed", data: { id: "new-plan" } },
    });
    expect(settled.planApproval).toBeNull();
  });
  it("deduplicates replayed questions and keeps the actual permission decision", () => {
    const request = {
      type: "permission_request",
      data: {
        id: "permission-1",
        toolName: "WriteFile",
        description: "write a file",
      },
    } as const;
    let state = chatReducer(initialState, {
      kind: "message",
      message: request,
    });
    state = chatReducer(state, { kind: "message", message: request });
    expect(
      state.items.filter((item) => item.kind === "permission"),
    ).toHaveLength(1);
    state = chatReducer(state, {
      kind: "message",
      message: {
        type: "request_expired",
        data: { id: "permission-1", kind: "permission", response: "allow" },
      },
    });
    expect(
      state.items.find((item) => item.kind === "permission"),
    ).toMatchObject({ responded: true, response: "allow" });
    const ask = {
      type: "ask_user" as const,
      data: { purpose: "question" as const, id: "ask-1", questions: [] },
    };
    state = chatReducer(state, { kind: "message", message: ask });
    state = chatReducer(state, { kind: "message", message: ask });
    expect(state.items.filter((item) => item.kind === "askUser")).toHaveLength(
      1,
    );
  });
  it("keeps the scroll reset identity when history rolls over", () => {
    let state = initialState;
    for (let index = 0; index <= 1000; index++) {
      state = chatReducer(state, {
        kind: "message",
        message: {
          type: "replay_user",
          data: { content: `message ${String(index)}` },
        },
      });
    }
    expect(state.items).toHaveLength(1000);
    expect(state.items[0]).toMatchObject({ content: "message 1" });
    expect(state.transcriptRevision).toBe(initialState.transcriptRevision);
    const cleared = chatReducer(state, {
      kind: "message",
      message: { type: "clear", data: null },
    });
    expect(cleared.transcriptRevision).toBe(state.transcriptRevision + 1);
    expect(cleared.items).toHaveLength(1);
    expect(cleared.currentAssistantId).toBeNull();
  });

  it("reconciles pending requests after reconnecting without replacing the active question", () => {
    const question = {
      type: "ask_user" as const,
      data: { purpose: "question" as const, id: "active", questions: [] },
    };
    const beforeReconnect = chatReducer(initialState, {
      kind: "message",
      message: question,
    });
    const replayed = chatReducer(beforeReconnect, {
      kind: "message",
      message: question,
    });
    expect(replayed).toBe(beforeReconnect);
    const state = chatReducer(replayed, {
      kind: "message",
      message: {
        type: "ask_user" as const,
        data: { purpose: "question" as const, id: "expired", questions: [] },
      },
    });
    const synced = chatReducer(state, {
      kind: "message",
      message: {
        type: "interaction_snapshot",
        data: { pendingIds: ["active"], planId: null },
      },
    });
    expect(synced.items).toMatchObject([
      { id: "active", status: "pending" },
      { id: "expired", status: "closed" },
    ]);
    const answered = chatReducer(synced, {
      kind: "message",
      message: {
        type: "request_expired",
        data: { id: "active", kind: "ask", answered: true },
      },
    });
    expect(answered.items[0]).toMatchObject({ status: "answered" });
  });
});

it("keeps separate tools whose names and IDs collide when joined with underscores", () => {
  const a = { toolName: "srv_search", toolId: "item" };
  const b = { toolName: "srv", toolId: "search_item" };
  const first = chatReducer(initialState, {
    kind: "message",
    message: { type: "tool_use", data: { ...a, args: { path: "a" } } },
  });
  const second = chatReducer(first, {
    kind: "message",
    message: { type: "tool_use", data: { ...b, args: { path: "b" } } },
  });
  expect(second.items).toHaveLength(2);
  expect(
    chatReducer(second, {
      kind: "message",
      message: { type: "tool_use", data: { ...a, args: {} } },
    }),
  ).toBe(second);
  const updated = chatReducer(second, {
    kind: "message",
    message: {
      type: "tool_result",
      data: { ...a, output: "result", elapsed: 1, isError: false },
    },
  });
  expect(updated.items[0]).toMatchObject({
    id: first.items[0].id,
    args: { path: "a" },
    output: "result",
    status: "ok",
  });
  expect(updated.items[1]).toBe(second.items[1]);
  expect(first.items[0]).toMatchObject({ status: "running" });
  const orphan = chatReducer(first, {
    kind: "message",
    message: {
      type: "tool_result",
      data: { ...b, output: "error", elapsed: 1, isError: true },
    },
  });
  expect(orphan.items[1]).toMatchObject({ status: "err", args: null });
});

it("updates only the active stream across interleaved transcript entries", () => {
  const send = (
    state: typeof initialState,
    type: "thinking_text" | "stream_text" | "stream_end",
    text: string,
  ) =>
    chatReducer(state, { kind: "message", message: { type, data: { text } } });
  const thinking = send(
    send(initialState, "thinking_text", "a"),
    "thinking_text",
    "b",
  );
  const first = send(thinking, "stream_text", "c");
  const replay = chatReducer(first, {
    kind: "message",
    message: { type: "replay_assistant", data: { content: "other" } },
  });
  const done = send(send(replay, "stream_text", "d"), "stream_end", "cd");
  expect(done.items).toMatchObject([
    { kind: "thinking", content: "ab", done: true },
    { kind: "assistant", content: "cd", streaming: false },
    { content: "other" },
  ]);
  expect(done.items[2]).toBe(replay.items[2]);
  expect(first.items[1]).toMatchObject({ content: "c", streaming: true });
  expect(done.currentAssistantId).toBeNull();
});

it("updates only live tool output, ignoring repeated and late frames", () => {
  const tool = { toolId: "a", toolName: "Bash" };
  const first = chatReducer(initialState, {
    kind: "message",
    message: { type: "tool_use", data: { ...tool, args: {} } },
  });
  const frame = {
    kind: "message",
    message: { type: "tool_output", data: { toolId: "a", output: "line" } },
  } as const;
  const streamed = chatReducer(first, frame);
  expect(streamed.items[0]).toMatchObject({ output: "line" });
  expect(first.items[0]).toMatchObject({ output: "" });
  expect(chatReducer(streamed, frame)).toBe(streamed);
  const final = chatReducer(streamed, {
    kind: "message",
    message: {
      type: "tool_result",
      data: { ...tool, output: "done", elapsed: 1, isError: false },
    },
  });
  expect(chatReducer(final, frame)).toBe(final);
});

it("retains pending requests beyond the limit until they settle and drops evicted stream ids", () => {
  let state = chatReducer(initialState, {
    kind: "message",
    message: {
      type: "ask_user",
      data: { purpose: "question" as const, id: "pending", questions: [] },
    },
  });
  state = chatReducer(state, {
    kind: "message",
    message: { type: "stream_text", data: { text: "first" } },
  });
  for (let i = 0; i < 1000; i++) {
    state = chatReducer(state, {
      kind: "message",
      message: { type: "replay_user", data: { content: "x" } },
    });
  }
  expect(state.currentAssistantId).toBeNull();
  expect(state.items).toHaveLength(1001);
  expect(state.items[0].id).toBe("pending");
  state = chatReducer(state, {
    kind: "message",
    message: { type: "stream_text", data: { text: "new" } },
  });
  const streamed = chatReducer(state, {
    kind: "message",
    message: { type: "stream_text", data: { text: " text" } },
  });
  expect(streamed.items.at(-1)).toMatchObject({ content: "new text" });
  expect(
    chatReducer(streamed, {
      kind: "message",
      message: { type: "command_done", data: null },
    }),
  ).toBe(streamed);
  const closed = chatReducer(streamed, {
    kind: "message",
    message: {
      type: "request_expired",
      data: { id: "pending", kind: "ask", answered: false },
    },
  });
  expect(closed.items).toHaveLength(1000);
  expect(closed.currentAssistantId).toBe(streamed.currentAssistantId);
  expect(closed.items.at(-1)).toBe(streamed.items.at(-1));
});

it("keeps project trust outside the conversation through replay, expiry and resolution", () => {
  const request = {
    type: "ask_user" as const,
    data: { id: "trust", purpose: "project_trust" as const, questions: [] },
  };
  const pending = chatReducer(initialState, {
    kind: "message",
    message: request,
  });
  expect(pending.projectTrust?.id).toBe("trust");
  expect(pending.items).toEqual([]);
  const replay = chatReducer(pending, {
    kind: "message",
    message: {
      type: "interaction_snapshot",
      data: { pendingIds: ["trust"], planId: null },
    },
  });
  expect(replay.projectTrust).toBe(pending.projectTrust);
  for (const message of [
    {
      type: "interaction_snapshot" as const,
      data: { pendingIds: [], planId: null },
    },
    {
      type: "request_expired" as const,
      data: {
        id: "trust",
        kind: "ask" as const,
        answered: true,
        selection: "once",
      },
    },
    {
      type: "request_expired" as const,
      data: { id: "trust", kind: "ask" as const },
    },
    { type: "clear" as const, data: null },
  ]) {
    const settled = chatReducer(replay, { kind: "message", message });
    expect(settled.projectTrust).toBeNull();
    expect(settled.items.some((item) => item.kind === "askUser")).toBe(false);
  }
});

it("hides internal context in replay, queued prompts and input history", () => {
  const events: ServerMessage[] = [];
  const incoming = incomingMessages((message) => {
    events.push(message);
  });
  const privateText = "<system-reminder>internal</system-reminder>";
  const content = "Visible" + privateText;
  incoming.receive({
    type: "replay_assistant",
    data: { content: privateText },
  });
  incoming.receive({ type: "replay_user", data: { content } });
  incoming.receive({ type: "system", data: { message: privateText } });
  incoming.receive({ type: "steering_queued", data: { text: content } });
  incoming.receive({
    type: "followups",
    data: { list: [content, privateText] },
  });
  incoming.receive({
    type: "history",
    data: { entries: [content, privateText] },
  });
  incoming.receive({ type: "input_prefill", data: { content } });
  expect(events).toEqual([
    { type: "replay_user", data: { content: "Visible" } },
    { type: "steering_queued", data: { text: "Visible" } },
    { type: "followups", data: { list: ["Visible"] } },
    { type: "history", data: { entries: ["Visible"] } },
    { type: "input_prefill", data: { content: "Visible" } },
  ]);
});
