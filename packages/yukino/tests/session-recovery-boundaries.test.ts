import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { CODE_MODE_RECOVERY_RECORD } from "@/code-mode/constants.js";
import {
  loadSession,
  rebuildFromSession,
  saveCompactBoundary,
  saveMessage,
  type SessionMessage,
} from "@/session/index.js";

const directories: string[] = [];
afterEach(() => {
  for (const directory of directories.splice(0)) {
    rmSync(directory, { recursive: true, force: true });
  }
});

describe("empty session content arrays", () => {
  it("preserves empty tree entries while replay skips them and retains paired tool-only messages", () => {
    const directory = mkdtempSync(join(tmpdir(), "yukino-session-boundary-"));
    directories.push(directory);
    const records: SessionMessage[] = [
      { role: "user", content: "task", timestamp: 1 },
      { role: "assistant", content: [], timestamp: 2 },
      { role: "user", content: [], timestamp: 3 },
      {
        role: "assistant",
        content: [],
        timestamp: 4,
        tool_uses: [{ tool_use_id: "a", tool_name: "ReadFile", arguments: {} }],
      },
      {
        role: "user",
        content: [],
        timestamp: 5,
        tool_results: [{ tool_use_id: "a", content: "ok" }],
      },
    ];
    for (const record of records) {
      saveMessage(directory, "session", record);
    }
    expect(loadSession(directory, "session")).toHaveLength(5);
    expect(rebuildFromSession(records)).toHaveLength(3);

    saveCompactBoundary(directory, "session", {
      summary: "summary",
      keep: records.map(
        ({ timestamp: _timestamp, type: _type, ...message }) => message,
      ),
    });
    const restored = rebuildFromSession(loadSession(directory, "session"));
    expect(restored).toHaveLength(4);
    expect(restored[2].toolUses?.[0].toolUseId).toBe("a");
    expect(restored[3].toolResults?.[0].content).toBe("ok");
  });
});

describe("Code Mode result recovery", () => {
  const calls = (...ids: string[]): SessionMessage => ({
    role: "assistant",
    content: "",
    timestamp: 1,
    tool_uses: ids.map((tool_use_id) => ({
      tool_use_id,
      tool_name: "CodeMode",
    })),
  });
  const recover = (id: string): SessionMessage => ({
    role: "system",
    timestamp: 2,
    type: CODE_MODE_RECOVERY_RECORD,
    content: JSON.stringify({ id, result: { output: id, isError: false } }),
  });
  it("groups late recoveries by turn, retains recorded results and ignores duplicates", () => {
    const saved: SessionMessage[] = [
      calls("a", "b"),
      calls("c", "d"),
      {
        role: "user",
        timestamp: 3,
        content: "",
        tool_results: [{ tool_use_id: "c", content: "original" }],
      },
      calls("e"),
      recover("e"),
      recover("b"),
      recover("c"),
      recover("d"),
      recover("b"),
      recover("a"),
    ];
    const snapshot = structuredClone(saved);
    const restored = rebuildFromSession(saved);
    expect(
      restored.map((message) =>
        message.toolResults?.map((result) => result.content),
      ),
    ).toEqual([
      undefined,
      ["b", "a"],
      undefined,
      ["original", "d"],
      undefined,
      ["e"],
    ]);
    expect(saved).toEqual(snapshot);
  });

  it("rejects orphan results even when a different recovery was already matched", () => {
    expect(() =>
      rebuildFromSession([calls("a"), recover("a"), recover("other")]),
    ).toThrow("orphaned recovery");
  });
});
