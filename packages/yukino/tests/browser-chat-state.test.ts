import { describe, expect, it } from "vitest";

import {
  chatReducer,
  initialState,
} from "@/remote/browser/src/hooks/use-chat.js";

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
      data: { id: "ask-1", questions: [] },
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
      data: { id: "active", questions: [] },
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
        type: "ask_user",
        data: { id: "expired", questions: [] },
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
