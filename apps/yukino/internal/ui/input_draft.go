package ui

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"

	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type pasteStore struct {
	counter      int
	imageCounter int
	entries      map[string]string
}

const pastePattern = `\[paste #\d+ (?:\+\d+ lines|\d+ chars)\]|\[Image #\d+\]`

var pasteMarker = regexp.MustCompile(pastePattern)
var leadingPasteMarker = regexp.MustCompile("^(" + pastePattern + ")")
var inputEscape = regexp.MustCompile("^\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\\x07\\x1b]*(?:\\x07|\\x1b\\\\)|[ -/]*[@-~])")

func collapsePaste(text string, store *pasteStore) (string, *pasteStore) {
	lineCount := strings.Count(text, "\n") + 1
	length := utils.UTF16Len(text)
	if lineCount <= 10 && length <= 1000 {
		return text, store
	}
	next := clonePasteStore(store)
	next.counter++
	detail := strconv.Itoa(length) + " chars"
	if lineCount > 10 {
		detail = "+" + strconv.Itoa(lineCount) + " lines"
	}
	marker := "[paste #" + strconv.Itoa(next.counter) + " " + detail + "]"
	next.entries[marker] = text
	return marker, next
}

func clonePasteStore(store *pasteStore) *pasteStore {
	next := &pasteStore{entries: map[string]string{}}
	if store != nil {
		next.counter, next.imageCounter = store.counter, store.imageCounter
		for k, v := range store.entries {
			next.entries[k] = v
		}
	}
	return next
}

func collapseImage(reference string, store *pasteStore) (string, *pasteStore) {
	next := clonePasteStore(store)
	next.imageCounter++
	marker := "[Image #" + strconv.Itoa(next.imageCounter) + "]"
	next.entries[marker] = reference
	return marker, next
}

func expandPastes(text string, store *pasteStore) string {
	if store == nil {
		return text
	}
	var out strings.Builder
	last := 0
	for _, loc := range pasteMarker.FindAllStringIndex(text, -1) {
		out.WriteString(text[last:loc[0]])
		marker := text[loc[0]:loc[1]]
		content, exists := store.entries[marker]
		if !exists {
			content = marker
		} else if strings.HasPrefix(marker, "[Image #") {
			if before, _ := utf8.DecodeLastRuneInString(text[:loc[0]]); loc[0] > 0 && !unicode.IsSpace(before) {
				content = " " + content
			}
			if after, _ := utf8.DecodeRuneInString(text[loc[1]:]); loc[1] < len(text) && !unicode.IsSpace(after) {
				content += " "
			}
		}
		out.WriteString(content)
		last = loc[1]
	}
	out.WriteString(text[last:])
	return out.String()
}

func inputBoundary(text string, index int, direction string, store *pasteStore) int {
	if store != nil {
		for _, loc := range pasteMarker.FindAllStringIndex(text, -1) {
			if _, ok := store.entries[text[loc[0]:loc[1]]]; !ok {
				continue
			}
			start := utf8.RuneCountInString(text[:loc[0]])
			end := start + loc[1] - loc[0]
			if direction == "next" && start <= index && index < end {
				return end
			}
			if start < index && (index < end || direction == "previous" && index == end) {
				return start
			}
		}
	}
	bounds := graphemeBounds(text)
	switch direction {
	case "next":
		return nextGraphemeBoundary(bounds, index)
	case "previous":
		return previousGraphemeBoundary(bounds, index)
	default:
		return clampToGraphemeBoundary(bounds, index)
	}
}

type inputCell struct {
	offset int
	text   string
	width  int
}
type inputRow struct {
	line  int
	cells []inputCell
	width int
}
type inputPosition struct{ row, cell, column int }

func layoutInputRows(lines []string, width int, pastes *pasteStore) []inputRow {
	columns := max(1, width)
	rows := make([]inputRow, 0, len(lines))
	widths := map[string]int{}
	for lineIndex, line := range lines {
		column := 0
		capacity := min(utf8.RuneCountInString(line)+1, 4096)
		if pastes != nil && strings.ContainsRune(line, '[') {
			capacity = min(capacity, 2*columns)
		}
		cells := make([]inputCell, 0, capacity)
		rowStart := 0
		rows = append(rows, inputRow{line: lineIndex})
		appendCell := func(offset int, raw string) {
			display := raw
			cellWidth := 1
			if raw == "\t" {
				cellWidth = TabSize - column%TabSize
				display = strings.Repeat(" ", cellWidth)
			} else if len(raw) != 1 || raw[0] < ' ' || raw[0] > '~' {
				var ok bool
				cellWidth, ok = widths[raw]
				if !ok {
					cellWidth = visibleWidth(raw)
					if len(widths) < 256 {
						widths[raw] = cellWidth
					}
				}
				if cellWidth == 0 {
					display = " "
					cellWidth = 1
				}
			}
			if cellWidth > columns {
				display = truncateToWidth(display, columns, "…")
				cellWidth = visibleWidth(display)
			}
			column += cellWidth
			row := &rows[len(rows)-1]
			if row.width > 0 && row.width+cellWidth > columns {
				rows = append(rows, inputRow{line: lineIndex})
				row = &rows[len(rows)-1]
				rowStart = len(cells)
			}
			cells = append(cells, inputCell{offset, display, cellWidth})
			row.cells = cells[rowStart:]
			row.width += cellWidth
		}
		offset := 0
		for line != "" {
			if line[0] == '\x1b' {
				if loc := inputEscape.FindStringIndex(line); loc != nil {
					offset += utf8.RuneCountInString(line[:loc[1]])
					line = line[loc[1]:]
					continue
				}
			}
			if pastes != nil && line[0] == '[' {
				if marker := leadingPasteMarker.FindString(line); marker != "" {
					if _, ok := pastes.entries[marker]; ok {
						appendCell(offset, marker)
						offset += len(marker)
						line = line[len(marker):]
						continue
					}
				}
			}
			if line[0] >= ' ' && line[0] <= '~' && (len(line) == 1 || line[1] < utf8.RuneSelf) {
				appendCell(offset, line[:1])
				line = line[1:]
				offset++
				continue
			}
			cluster, rest, _, _ := uniseg.FirstGraphemeClusterInString(line, -1)
			appendCell(offset, cluster)
			offset += utf8.RuneCountInString(cluster)
			line = rest
		}
		appendCell(offset, " ")
	}
	return rows
}

func locateInputCursor(rows []inputRow, line, col int) inputPosition {
	// The fallback position (cursor before the first editable cell, e.g. a line
	// opening with a skipped ANSI escape) must point at the first wrapped row of
	// the cursor's logical line, mirroring the reference's firstRow.
	firstRow := 0
	for i, row := range rows {
		if row.line == line {
			firstRow = i
			break
		}
	}
	position := inputPosition{row: firstRow}
	for i := firstRow; i < len(rows); i++ {
		row := rows[i]
		if row.line != line {
			break
		}
		column := 0
		for j, cell := range row.cells {
			if cell.offset > col {
				return position
			}
			position = inputPosition{i, j, column}
			column += cell.width
		}
	}
	return position
}

type inputSnapshot struct {
	lines     []string
	line, col int
	pastes    *pasteStore
}
type draftLayout struct {
	width  int
	lines  []string
	pastes *pasteStore
	rows   []inputRow
}

func (e *inputEditor) rows(width int) []inputRow {
	l := &e.layout
	if l.width != width || e.pastes != l.pastes || !slices.Equal(e.lines, l.lines) {
		*l = draftLayout{width, slices.Clone(e.lines), e.pastes, layoutInputRows(e.lines, width, e.pastes)}
	}
	return l.rows
}

func renderInputRow(row inputRow, index int, cursor inputPosition) string {
	var text strings.Builder
	for i, cell := range row.cells {
		if index == cursor.row && i == cursor.cell {
			text.WriteString(cursorMarker)
		}
		text.WriteString(cell.text)
	}
	return text.String()
}

type inputEditor struct {
	layout                          draftLayout
	lines                           []string
	line, col                       int
	width, height                   int
	pastes                          *pasteStore
	preferredColumn, preferredWidth int
}

func newInputEditor() inputEditor {
	return inputEditor{lines: []string{""}, width: 78, height: 1, preferredColumn: -1}
}
func (e inputEditor) Value() string { return strings.Join(e.lines, "\n") }
func (e *inputEditor) SetValue(value string) {
	e.lines = strings.Split(strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n"), "\n")
	e.line = len(e.lines) - 1
	e.col = len([]rune(e.lines[e.line]))
	e.preferredColumn = -1
}
func (e *inputEditor) Reset() {
	width, height := e.width, e.height
	*e = newInputEditor()
	e.width = width
	e.height = height
}
func (e *inputEditor) SetWidth(width int)   { e.width = max(1, width) }
func (e *inputEditor) SetHeight(height int) { e.height = max(1, height) }
func (e inputEditor) Height() int           { return e.height }
func (e inputEditor) snapshot() inputSnapshot {
	return inputSnapshot{append([]string(nil), e.lines...), e.line, e.col, e.pastes}
}
func (e *inputEditor) restore(s inputSnapshot) {
	e.lines = append([]string(nil), s.lines...)
	e.line = s.line
	e.col = s.col
	e.pastes = s.pastes
	e.preferredColumn = -1
}
func (e *inputEditor) InsertString(text string) {
	if len(e.lines) == 0 {
		e.lines = []string{""}
	}
	line := []rune(e.lines[e.line])
	col := inputBoundary(e.lines[e.line], e.col, "clamp", e.pastes)
	insert := strings.Split(text, "\n")
	lastLen := len([]rune(insert[len(insert)-1]))
	insert[0] = string(line[:col]) + insert[0]
	insert[len(insert)-1] += string(line[col:])
	next := append([]string(nil), e.lines[:e.line]...)
	next = append(next, insert...)
	next = append(next, e.lines[e.line+1:]...)
	e.lines = next
	e.line += len(insert) - 1
	e.col = lastLen
	if len(insert) == 1 {
		e.col += col
	}
	e.preferredColumn = -1
}
func (e *inputEditor) paste(text string, image bool) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if text == "" {
		return
	}
	if image {
		text, e.pastes = collapseImage(text, e.pastes)
		before := []rune(e.lines[e.line])[:e.col]
		if len(before) > 0 && !unicode.IsSpace(before[len(before)-1]) {
			text = " " + text
		}
		text += " "
	} else {
		text, e.pastes = collapsePaste(text, e.pastes)
	}
	e.InsertString(text)
}
func (e *inputEditor) moveVertical(direction int) bool {
	rows := e.rows(e.width)
	current := locateInputCursor(rows, e.line, e.col)
	index := current.row + direction
	if index < 0 || index >= len(rows) {
		return false
	}
	column := current.column
	if e.preferredColumn >= 0 && e.preferredWidth == e.width {
		column = e.preferredColumn
	}
	target := rows[index]
	offset, displayColumn := target.cells[0].offset, 0
	for _, cell := range target.cells {
		if displayColumn > column {
			break
		}
		offset = cell.offset
		displayColumn += cell.width
	}
	e.line, e.col = target.line, offset
	e.preferredColumn, e.preferredWidth = column, e.width
	return true
}

func (editor *inputEditor) edit(name string) {
	text := editor.lines[editor.line]
	length := utf8.RuneCountInString(text)
	col := editor.col
	switch name {
	case "home", "ctrl+a":
		editor.col = 0
	case "end", "ctrl+e":
		editor.col = length
	case "left", "ctrl+b":
		if col > 0 {
			editor.col = inputBoundary(text, col, "previous", editor.pastes)
		} else if editor.line > 0 {
			editor.line--
			editor.col = len([]rune(editor.lines[editor.line]))
		}
	case "right", "ctrl+f":
		if col < length {
			editor.col = inputBoundary(text, col, "next", editor.pastes)
		} else if editor.line < len(editor.lines)-1 {
			editor.line++
			editor.col = 0
		}
	case "backspace", "delete":
		editor.lines = slices.Clone(editor.lines)
		line := []rune(text)
		if name == "delete" && col < length {
			next := inputBoundary(text, col, "next", editor.pastes)
			editor.lines[editor.line] = string(line[:col]) + string(line[next:])
		} else if name == "backspace" && col > 0 {
			previous := inputBoundary(text, col, "previous", editor.pastes)
			editor.lines[editor.line] = string(line[:previous]) + string(line[col:])
			editor.col = previous
		} else if name == "backspace" && editor.line > 0 {
			length := len([]rune(editor.lines[editor.line-1]))
			editor.lines[editor.line-1] += text
			editor.lines = append(editor.lines[:editor.line], editor.lines[editor.line+1:]...)
			editor.line--
			editor.col = length
		} else if name == "delete" && editor.line < len(editor.lines)-1 {
			editor.lines[editor.line] += editor.lines[editor.line+1]
			editor.lines = append(editor.lines[:editor.line+1], editor.lines[editor.line+2:]...)
		}
	}
}
