import { describe, expect, it } from "vitest";

import { cjkByteSample } from "./fixtures/cjk.js";

import { sessionTreeLabel } from "@/session/tree-label.js";
import {
  contextStatus,
  nextPermissionMode,
  permissionModeStatus,
} from "@/theme/status.js";
import { toolOutputPreview } from "@/theme/tool-preview.js";
import { takeUtf8Prefix } from "@/tools/shell-output.js";
import { countLines } from "@/utils/format.js";

describe("shared presentation", () => {
  it("keeps the title visible even thousands of levels deep", () => {
    const row = {
      id: "id",
      current: true,
      onCurrentPath: true,
      label: "新分支",
      depth: 4095,
      detail: "",
      folded: true,
      hasChildren: true,
    };
    expect(sessionTreeLabel(row, 18)).toBe("      …▸ 新分支");
    expect(sessionTreeLabel({ ...row, depth: 0, folded: false })).toBe(
      "▾ 新分支",
    );
    expect(sessionTreeLabel({ ...row, depth: 1, hasChildren: false })).toBe(
      "  · 新分支",
    );
  });
  it("cycles only interactive modes and keeps risk levels consistent", () => {
    expect(
      ["default", "acceptEdits", "bypassPermissions", "plan"].map(
        nextPermissionMode,
      ),
    ).toEqual(["acceptEdits", "bypassPermissions", "default", "default"]);
    expect(permissionModeStatus("plan")).toEqual({
      label: "Plan",
      tone: "warning",
    });
    expect(permissionModeStatus("bypassPermissions")).toEqual({
      label: "YOLO",
      tone: "error",
    });
    expect(permissionModeStatus("acceptEdits").tone).toBe("success");
    expect(permissionModeStatus("toString").label).toBe("toString");
    expect(contextStatus(2, 0).label).toBe("");
    expect(contextStatus(700, 1000)).toEqual({
      label: "70.0%/1K",
      tone: "warning",
    });
    expect(contextStatus(900, 1000).tone).toBe("error");
  });
});
it("preserves UTF-8 code point boundaries for every byte budget", () => {
  const text = "a界😀b";
  for (let size = 0; size <= 10; size++) {
    const prefix = takeUtf8Prefix(text, size);
    expect(prefix).toBe(
      size === 0
        ? ""
        : size < 4
          ? "a"
          : size < 8
            ? "a界"
            : size < 9
              ? "a界😀"
              : text,
    );
  }
  expect(takeUtf8Prefix(cjkByteSample, 5)).toBe("中");
  expect(takeUtf8Prefix(cjkByteSample, 9)).toBe("中文");
  expect(takeUtf8Prefix(cjkByteSample, 10)).toBe("中文😀");
  expect(takeUtf8Prefix("a\ud800x", 4)).toBe("a\ud800");
});

describe("tool output windows", () => {
  it.each([
    ["Grep", 15, false],
    ["Glob", 20, false],
    ["ReadFile", 10, false],
    ["Bash", 5, true],
    ["PowerShell", 5, true],
    ["AskUserQuestion", 25, false],
  ] as const)("selects the right lines for %s", (name, limit, tail) => {
    const lines = Array.from({ length: 25 }, (_, index) =>
      index % 3 ? String(index) : "中文",
    );
    expect(toolOutputPreview(name, lines.join("\n") + "\n")).toEqual({
      text: (tail ? lines.slice(-limit) : lines.slice(0, limit)).join("\n"),
      hidden: 25 - limit,
    });
  });
  it("retains internal blank lines and counts pasted line breaks", () => {
    expect(countLines("a\n\n")).toBe(3);
    expect(countLines("")).toBe(1);
    expect(toolOutputPreview("Bash", "x\n1\n\n2\n\n3")).toEqual({
      text: "1\n\n2\n\n3",
      hidden: 1,
    });
  });
});
