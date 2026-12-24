import { Chalk } from "chalk";

import { isShellTool, toolPreviewLimit } from "@/theme/tool-preview.js";
import { isDiffTool } from "@/tools/is-diff-tool.js";
import { THEME } from "@/ui/constants.js";
import { expandTabs, wrapToLines } from "@/ui/terminal-text.js";
import { plainTerminalText } from "@/utils/index.js";

const colors = new Chalk({ level: 3 });

export function formatToolOutputPreview(
  toolName: string,
  text: string,
  width = 80,
): string {
  const normalized = expandTabs(plainTerminalText(text).trimEnd());
  const styled = isDiffTool(toolName)
    ? normalized
        .split("\n")
        .map((line) =>
          colors.hex(
            line.startsWith("+ ")
              ? THEME.toolDiffAdded
              : line.startsWith("- ")
                ? THEME.toolDiffRemoved
                : THEME.toolDiffContext,
          )(line),
        )
        .join("\n")
    : normalized;
  const lines = wrapToLines(styled, width);
  const limit = toolPreviewLimit(toolName);
  if (lines.length <= limit) {
    return lines.join("\n");
  }
  const visible = isShellTool(toolName)
    ? lines.slice(-limit)
    : lines.slice(0, limit);
  return `${visible.join("\n")}\n… (${String(lines.length - limit)} more lines, Ctrl+O to expand)`;
}
