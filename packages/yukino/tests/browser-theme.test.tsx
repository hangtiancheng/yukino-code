import { load } from "cheerio";
import type { ComponentType } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import type { ToolItem } from "#/types.js";
import { DARK_THEME, LIGHT_THEME } from "@/theme/constants.js";

// Browser components are typechecked separately, without adding DOM globals to Node.
const { ToolBlock } = await vi.importActual<{
  ToolBlock: ComponentType<{ item: ToolItem }>;
}>("#/components/tool-block.js");

describe("browser tool state colors", () => {
  it.each(["dark", "light"] as const)(
    "uses distinct %s state surfaces without losing tool output",
    (mode) => {
      const palette = mode === "dark" ? DARK_THEME : LIGHT_THEME;
      const backgrounds: string[] = [];
      for (const [status, backgroundClass, background] of [
        ["running", "bg-tool-pending", palette.toolPendingBg],
        ["ok", "bg-tool-success", palette.toolSuccessBg],
        ["err", "bg-tool-error", palette.toolErrorBg],
      ] as const) {
        const $ = load(
          renderToStaticMarkup(
            <ToolBlock
              item={{
                kind: "tool",
                id: "tool-state",
                toolId: "tool-state",
                toolName: "ReadFile",
                args: { file_path: "example.ts" },
                status,
                output: "Tool output",
                isError: status === "err",
                elapsed: 0.5,
              }}
            />,
          ),
        );
        expect($(".tool-card").hasClass(backgroundClass)).toBe(true);
        expect($(".tool-card").text()).toContain("ReadFile");
        expect($(".tool-card").text()).toContain("Tool output");
        expect($(".tool-card > button").attr("aria-expanded")).toBe("false");
        backgrounds.push(background);
      }
      expect(new Set(backgrounds).size).toBe(3);
    },
  );
});

it("renders patch markers and keeps ordinary +/- text neutral", () => {
  const $ = load(
    renderToStaticMarkup(
      <ToolBlock
        item={{
          kind: "tool",
          id: "edit",
          toolId: "edit",
          toolName: "ApplyPatch",
          args: null,
          status: "ok",
          isError: false,
          elapsed: 0.2,
          output: "+   1  new\n-   1  old\n+++ name\n--- name",
        }}
      />,
    ),
  );
  expect($(".text-diff-added").text()).toBe("+   1  new");
  expect($(".text-diff-removed").text()).toBe("-   1  old");
  expect($(".text-diff-context")).toHaveLength(2);
});

it("shows the end of a running shell command without formatting collapsed details", () => {
  const $ = load(
    renderToStaticMarkup(
      <ToolBlock
        item={{
          kind: "tool",
          id: "shell",
          toolId: "shell",
          toolName: "Bash",
          args: { command: "ls", details: "only when open" },
          status: "running",
          isError: false,
          elapsed: 0,
          output: "first\nsecond\n3\n4\n5\nlast\n",
        }}
      />,
    ),
  );
  expect($(".tool-card").text()).not.toContain("first");
  expect($(".tool-card").text()).toContain("second\n3\n4\n5\nlast");
  expect($(".tool-card").text()).not.toContain("only when open");
});
