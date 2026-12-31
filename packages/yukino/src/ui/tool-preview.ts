import { Chalk } from "chalk";

import { toolOutputPreview } from "@/theme/tool-preview.js";
import { isDiffTool } from "@/tools/is-diff-tool.js";
import { THEME } from "@/ui/constants.js";
import { expandTabs, wrapToLines } from "@/ui/terminal-text.js";
import { plainTerminalText } from "@/utils/index.js";

const colors = new Chalk({ level: 3 });

function colorDiff(line: string): string {
  return colors.hex(
    line.startsWith("+ ")
      ? THEME.toolDiffAdded
      : line.startsWith("- ")
        ? THEME.toolDiffRemoved
        : THEME.toolDiffContext,
  )(line);
}

function renderDiffLines(text: string): string {
  return text.split("\n").map(colorDiff).join("\n");
}

function fitsPlainLines(text: string, width: number): boolean {
  if (/[^\x20-\x7e\n]/u.test(text)) {
    return false;
  }
  let start = 0;
  for (
    let end = text.indexOf("\n");
    end !== -1;
    end = text.indexOf("\n", start)
  ) {
    if (end - start > width) {
      return false;
    }
    start = end + 1;
  }
  return text.length - start <= width;
}

export function formatToolOutputPreview(
  toolName: string,
  text: string,
  width = 80,
  expanded = false,
): string {
  const normalized = expandTabs(plainTerminalText(text).trimEnd());
  const diff = isDiffTool(toolName);
  if (expanded) {
    return diff ? renderDiffLines(normalized) : normalized;
  }
  const fits = fitsPlainLines(normalized, width);
  // Color before wrapping so continuation rows inherit their diff color.
  const rows = fits
    ? normalized
    : wrapToLines(diff ? renderDiffLines(normalized) : normalized, width).join(
        "\n",
      );
  const { text: preview, hidden } = toolOutputPreview(toolName, rows);
  const visible = fits && diff ? renderDiffLines(preview) : preview;
  return hidden > 0
    ? `${visible}\n… (${String(hidden)} more lines, Ctrl+O to expand)`
    : visible;
}
