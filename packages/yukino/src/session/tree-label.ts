import type { SessionTreeRow } from "@/session/actions.js";
import { MAX_TREE_INDENT_LEVELS } from "@/session/constants.js";

export function sessionTreeLabel(row: SessionTreeRow, width = 80): string {
  const maxDepth = Math.min(
    MAX_TREE_INDENT_LEVELS,
    Math.max(0, Math.floor(width / 6)),
  );
  const indent = "  ".repeat(Math.min(row.depth, maxDepth));
  const marker = row.hasChildren ? (row.folded ? "▸" : "▾") : "·";
  return `${indent}${row.depth > maxDepth ? "…" : ""}${marker} ${row.label}`;
}
