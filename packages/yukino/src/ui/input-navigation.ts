import ansiRegex from "ansi-regex";

import { MARKER, TAB_SIZE } from "@/ui/constants.js";
import type { PasteStore } from "@/ui/input-paste.js";
import { truncateToWidth, visibleWidth } from "@/ui/terminal-text.js";
import { GRAPHEME_SEGMENTER } from "@/utils/constants.js";

const ANSI_SEQUENCE = ansiRegex();
const MAX_CACHED_WIDTHS = 256;

interface InputCell {
  /** UTF-16 offset in the stored logical line, not a display column. */
  offset: number;
  text: string;
  width: number;
}

export interface InputRow {
  line: number;
  cells: InputCell[];
  width: number;
}

export function cursorRowParts(row: InputRow, index: number) {
  let before = "";
  let after = "";
  for (let i = 0; i < index; i++) {
    before += row.cells[i].text;
  }
  for (let i = index + 1; i < row.cells.length; i++) {
    after += row.cells[i].text;
  }
  return { before, caret: row.cells[index], after };
}

/** Hard-wrap editable atoms, keeping the stored draft independent of terminal size. */
export function layoutInputRows(
  lines: string[],
  width: number,
  pastes?: PasteStore,
): InputRow[] {
  const columns = Math.max(1, Math.floor(width));
  const rows: InputRow[] = [];
  const widths = new Map<string, number>();
  for (const [lineIndex, line] of lines.entries()) {
    let column = 0;
    let row: InputRow = { line: lineIndex, cells: [], width: 0 };
    rows.push(row);
    const append = (offset: number, raw: string) => {
      // A wide grapheme cannot fit a one-cell terminal. Show a placeholder, not
      // half a grapheme. Oversized paste markers are clipped as one editable atom.
      let text = raw;
      let cellWidth: number;
      if (raw === "\t") {
        cellWidth = TAB_SIZE - (column % TAB_SIZE);
        text = " ".repeat(cellWidth);
      } else {
        const cached = widths.get(raw);
        cellWidth = cached ?? visibleWidth(raw);
        if (cached === undefined && widths.size < MAX_CACHED_WIDTHS) {
          widths.set(raw, cellWidth);
        }
        if (!cellWidth) {
          text = " ";
          cellWidth = 1;
        }
      }
      if (cellWidth > columns) {
        text = truncateToWidth(text, columns);
        cellWidth = visibleWidth(text);
      }
      column += cellWidth;
      if (row.width > 0 && row.width + cellWidth > columns) {
        row = { line: lineIndex, cells: [], width: 0 };
        rows.push(row);
      }
      row.cells.push({ offset, text, width: cellWidth });
      row.width += cellWidth;
    };

    if (!pastes && /^[ -~]*$/u.test(line)) {
      for (let i = 0; i < line.length; i++) {
        append(i, line[i]);
      }
      append(line.length, " ");
      continue;
    }
    // Preserve stored offsets while skipping non-editable ANSI sequences.
    const escapes =
      line.includes("\x1b") || line.includes("\x9b")
        ? new Map(
            Array.from(line.matchAll(ANSI_SEQUENCE), (match) => [
              match.index,
              match[0].length,
            ]),
          )
        : undefined;
    let markers: Map<number, string> | undefined;
    if (pastes) {
      markers = new Map();
      for (const match of line.matchAll(MARKER)) {
        if (pastes.entries[match[0]] !== undefined) {
          markers.set(match.index, match[0]);
        }
      }
    }
    let next = 0;
    for (const part of GRAPHEME_SEGMENTER.segment(line)) {
      if (part.index < next) {
        continue;
      }
      const escapeLength = escapes?.get(part.index);
      if (escapeLength !== undefined) {
        next = part.index + escapeLength;
        continue;
      }
      const raw = markers?.get(part.index) ?? part.segment;
      next = part.index + raw.length;
      append(part.index, raw);
    }
    // Reserve the real end-of-line caret cell, including after an exactly full
    // row. Its position must not change when focus moves to another logical line.
    append(line.length, " ");
  }
  return rows;
}

export function locateInputCursor(
  rows: InputRow[],
  cursorLine: number,
  cursorCol: number,
) {
  const firstRow = Math.max(
    0,
    rows.findIndex((row) => row.line === cursorLine),
  );
  let position = { row: firstRow, cell: 0, column: 0 };
  for (let rowIndex = firstRow; rowIndex < rows.length; rowIndex++) {
    const row = rows[rowIndex];
    if (row.line !== cursorLine) {
      break;
    }
    let column = 0;
    for (const [cellIndex, cell] of row.cells.entries()) {
      if (cell.offset > cursorCol) {
        return position;
      }
      position = { row: rowIndex, cell: cellIndex, column };
      column += cell.width;
    }
  }
  return position;
}

export function moveInputVertically(
  rows: InputRow[],
  cursorLine: number,
  cursorCol: number,
  direction: -1 | 1,
  preferredColumn?: number,
) {
  const current = locateInputCursor(rows, cursorLine, cursorCol);
  const target = rows[current.row + direction];
  if (!target) {
    return undefined;
  }
  const column = preferredColumn ?? current.column;
  let offset = target.cells[0].offset;
  let displayColumn = 0;
  for (const cell of target.cells) {
    if (displayColumn > column) {
      break;
    }
    offset = cell.offset;
    displayColumn += cell.width;
  }
  return {
    cursorLine: target.line,
    cursorCol: offset,
    preferredColumn: column,
  };
}
