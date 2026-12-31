package ui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
)

func (m Model) openThinkingDialog() (tea.Model, tea.Cmd) {
	control, ok := m.client.(llm.ThinkingLevelControl)
	if !ok {
		return m, nil
	}
	m.thinkingDialog = true
	m.thinkingFocus = control.GetThinkingLevel()
	return m, nil
}

func (m Model) thinkingChoices() ([]string, int) {
	control, ok := m.client.(llm.ThinkingLevelControl)
	if !ok {
		return nil, 0
	}
	levels := control.GetSupportedThinkingLevels()
	return levels, max(0, slices.Index(levels, m.thinkingFocus))
}

func (m Model) handleThinkingDialog(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	levels, cursor := m.thinkingChoices()
	switch key.String() {
	case "esc":
		m.thinkingDialog = false
	case "up", "left", "down", "right":
		if len(levels) > 0 {
			direction := 1
			if key.String() == "up" || key.String() == "left" {
				direction = -1
			}
			m.thinkingFocus = levels[(cursor+direction+len(levels))%len(levels)]
		}
	case "enter":
		if len(levels) > 0 {
			level := levels[cursor]
			// The reference dialog closes and replays the selection through
			// handleSlashCommand(`/thinking ${level}`).
			m.thinkingDialog = false
			return m.executeCommand("/thinking "+level, nil)
		}
	}
	return m, nil
}
func (m Model) renderThinkingDialog() string {
	levels, cursor := m.thinkingChoices()
	rows := m.dialogAvailableRows()
	width := max(1, m.width-boolColumn(m.width > 2)*2)
	count := max(0, min(len(levels), rows-selectorChrome(rows, true).height))
	start := getListWindowStart(len(levels), cursor, count)
	subtitle := "No levels available"
	if len(levels) > 0 {
		subtitle = ThinkingDescriptions[levels[cursor]]
	}
	var lines []string
	if count == 0 && len(levels) > 0 {
		lines = append(lines, paint(truncateToWidth(TerminalTooShort, width, "…"), Theme.Muted))
	}
	for i := start; i < min(len(levels), start+count); i++ {
		level := levels[i]
		focused := i == cursor
		pointer := ""
		if width > 2 {
			pointer = "  "
			if focused {
				pointer = Icons.Arrow + " "
			}
		}
		marker := ""
		if level == m.thinkingLevel() && width >= len(level)+4 {
			marker = " " + Icons.Success
		}
		labelWidth := max(0, width-visibleWidth(pointer+marker))
		descriptionWidth := labelWidth - visibleWidth(level) - 2
		label := truncateToWidth(level, labelWidth, "…")
		if focused {
			label = ansiStyle(label, "\x1b[1m", "\x1b[22m")
		}
		line := paint(pointer, Theme.Accent) + paint(label, string(thinkingLevelColor(level))) + paint(marker, Theme.Success)
		if descriptionWidth >= 12 {
			line += paint("  "+truncateToWidth(ThinkingDescriptions[level], descriptionWidth, "…"), Theme.Muted)
		}
		if focused {
			line = lipgloss.NewStyle().Background(lipgloss.Color(Theme.SelectedBg)).Width(width).Render(line)
		}
		lines = append(lines, line)
	}
	return m.renderSelectorFrame(selectorFrameParams{title: "Thinking level", subtitle: subtitle, hint: "↑↓/←→ navigate · Enter select · Esc cancel", content: strings.Join(lines, "\n"), width: m.width, rows: rows, scrollKey: "thinking"})
}
