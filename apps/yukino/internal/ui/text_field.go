package ui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func editTextField(editor *inputEditor, key tea.KeyMsg, multiline bool) string {
	if len(editor.lines) == 0 {
		*editor = newInputEditor()
	}
	name := key.String()
	if name != "up" && name != "down" {
		editor.preferredColumn = -1
	}
	switch name {
	case "esc":
		return "escape"
	case "tab":
		return "tab"
	case "shift+tab":
		return "backtab"
	}
	if key.Paste || key.Type == tea.KeyRunes && strings.ContainsAny(string(key.Runes), "\r\n") {
		value := strings.ReplaceAll(strings.ReplaceAll(string(key.Runes), "\r\n", "\n"), "\r", "\n")
		if !multiline {
			value = strings.ReplaceAll(value, "\n", " ")
		}
		editor.InsertString(value)
		return ""
	}
	if multiline && (name == "ctrl+j" || name == "shift+enter") {
		editor.InsertString("\n")
		return ""
	}
	// The reference submits on any return keypress that is not a newline
	// request, including alt/option+enter.
	if name == "enter" || name == "alt+enter" {
		return "submit"
	}
	switch name {
	case "home", "ctrl+a", "end", "ctrl+e", "left", "ctrl+b", "right", "ctrl+f", "backspace", "delete":
		editor.edit(name)
	case "up", "down":
		direction := 1
		if name == "up" {
			direction = -1
		}
		if !editor.moveVertical(direction) {
			if direction < 0 {
				return "up-boundary"
			}
			return "down-boundary"
		}
	default:
		if text, ok := textForKey(key); ok {
			editor.InsertString(text)
		}
	}
	return ""
}
func (m Model) renderTextField(editor inputEditor, indent int, prompt string) (string, int) {
	width := max(1, m.width-3-indent-visibleWidth(prompt))
	rows := editor.rows(width)
	cursor := locateInputCursor(rows, editor.line, editor.col)
	maxRows := max(1, min(m.height*3/10, m.dialogAvailableRows()-2))
	start := max(0, min(cursor.row-maxRows/2, len(rows)-maxRows))
	end := min(len(rows), start+maxRows)
	var lines []string
	if start > 0 && m.dialogAvailableRows() >= 3 {
		lines = append(lines, paint("↑ "+strconv.Itoa(start)+" more lines", Theme.Dim))
	}
	focus := len(lines) + cursor.row - start
	for i := start; i < end; i++ {
		head := ""
		if i == 0 {
			head = paint(prompt, Theme.Dim)
		}
		lines = append(lines, strings.Repeat(" ", indent)+head+renderInputRow(rows[i], i, cursor))
	}
	if end < len(rows) && m.dialogAvailableRows() >= 3 {
		lines = append(lines, paint("↓ "+strconv.Itoa(len(rows)-end)+" more lines", Theme.Dim))
	}
	return strings.Join(lines, "\n"), focus
}
