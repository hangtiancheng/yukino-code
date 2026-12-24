package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func (m Model) askAllAnswered() bool { return len(m.askUserAnswered) == len(m.askUserQuestions) }
func (m Model) askHideSubmit() bool {
	return len(m.askUserQuestions) == 1
}
func (m *Model) toggleAskOption(index int) {
	q := m.askUserQIdx
	selected := m.askUserSelected[q]
	delete(m.askUserAnswered, q)
	delete(m.askInvalid, q)
	selected[index] = !selected[index]
	order := m.askUserSelectionOrder[q]
	if selected[index] {
		order = append(order, index)
	} else {
		for i, value := range order {
			if value == index {
				order = append(order[:i], order[i+1:]...)
				break
			}
		}
	}
	m.askUserSelectionOrder[q] = order
}
func (m Model) selectedAskLabels() []string {
	var result []string
	for _, index := range m.askUserSelectionOrder[m.askUserQIdx] {
		result = append(result, m.askUserQuestions[m.askUserQIdx].Options[index].Label)
	}
	return result
}
func (m Model) commitAskAnswer(answer string) (tea.Model, tea.Cmd) {
	if answer == "" {
		m.askInvalid[m.askUserQIdx] = true
		return m, nil
	}
	m.askUserSubmitIdx = 0
	m.askUserAnswered[m.askUserQIdx] = answer
	m.askUserOtherMode[m.askUserQIdx] = false
	if m.askHideSubmit() {
		return m.submitAllAnswers()
	}
	if m.askUserQIdx < len(m.askUserQuestions)-1 {
		m.askUserQIdx++
	} else {
		m.askUserOnSubmit = true
	}
	return m, nil
}
func (m Model) handleAskUserDialog(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if len(m.askUserQuestions) == 0 {
		return m.cancelAskUser()
	}
	name := key.String()
	if !m.askUserOnSubmit && m.askUserOtherMode[m.askUserQIdx] {
		m.askUserTextEditor.SetWidth(max(1, m.width-11))
		action := editTextField(&m.askUserTextEditor, key, true)
		m.askUserOther[m.askUserQIdx] = m.askUserTextEditor.Value()
		switch action {
		case "escape":
			delete(m.askInvalid, m.askUserQIdx)
			m.askUserOtherMode[m.askUserQIdx] = false
		case "submit":
			parts := m.selectedAskLabels()
			if other := strings.TrimSpace(m.askUserTextEditor.Value()); other != "" {
				parts = append(parts, other)
			}
			answer := strings.Join(parts, ", ")
			return m.commitAskAnswer(answer)
		}
		return m, nil
	}
	if name == "esc" {
		return m.cancelAskUser()
	}
	if !m.askHideSubmit() {
		switch name {
		case "left", "shift+tab":
			if m.askUserOnSubmit {
				m.askUserOnSubmit = false
				m.askUserQIdx = len(m.askUserQuestions) - 1
			} else {
				m.askUserQIdx = max(0, m.askUserQIdx-1)
			}
			return m, nil
		case "right", "tab":
			if !m.askUserOnSubmit {
				if m.askUserQIdx < len(m.askUserQuestions)-1 {
					m.askUserQIdx++
				} else {
					m.askUserOnSubmit = true
				}
			}
			return m, nil
		}
	}
	if m.askUserOnSubmit {
		switch name {
		case "up":
			m.askUserSubmitIdx = 0
		case "down":
			m.askUserSubmitIdx = 1
		case "enter":
			if m.askUserSubmitIdx == 1 {
				return m.cancelAskUser()
			}
			for i := range m.askUserQuestions {
				if _, ok := m.askUserAnswered[i]; !ok {
					m.askUserQIdx = i
					m.askUserOnSubmit = false
					return m, nil
				}
			}
			return m.submitAllAnswers()
		}
		return m, nil
	}
	q := m.askUserQuestions[m.askUserQIdx]
	count := len(q.Options) + boolColumn(q.AllowCustomAnswer)
	if count == 0 {
		return m.cancelAskUser()
	}
	cursor := m.askUserCursors[m.askUserQIdx]
	if key.Type == tea.KeyRunes && !key.Alt && !key.Paste && len(key.Runes) == 1 {
		number := int(key.Runes[0] - '0')
		if number >= 1 && number <= 9 && number <= count {
			m.askUserCursors[m.askUserQIdx] = number - 1
			if number > len(q.Options) {
				return m, nil
			}
			if q.MultiSelect {
				m.toggleAskOption(number - 1)
				return m, nil
			}
			return m.commitAskAnswer(q.Options[number-1].Label)
		}
	}
	switch name {
	case "up":
		m.askUserCursors[m.askUserQIdx] = (cursor + count - 1) % count
	case "down":
		m.askUserCursors[m.askUserQIdx] = (cursor + 1) % count
	case " ":
		if q.MultiSelect && cursor < len(q.Options) {
			m.toggleAskOption(cursor)
		}
	case "enter":
		if cursor == len(q.Options) {
			delete(m.askInvalid, m.askUserQIdx)
			m.askUserOtherMode[m.askUserQIdx] = true
			m.askUserTextEditor = newInputEditor()
			m.askUserTextEditor.SetValue(m.askUserOther[m.askUserQIdx])
			return m, nil
		}
		if q.MultiSelect {
			return m.commitAskAnswer(strings.Join(m.selectedAskLabels(), ", "))
		}
		return m.commitAskAnswer(q.Options[cursor].Label)
	}
	return m, nil
}
func (m Model) submitAllAnswers() (tea.Model, tea.Cmd) {
	answers := make(map[string]string, len(m.askUserQuestions))
	for i, q := range m.askUserQuestions {
		answers[q.Text] = m.askUserAnswered[i]
	}
	m.answerAsk(tools.QuestionResponse{Answers: answers})
	return m, nil
}
func (m Model) cancelAskUser() (tea.Model, tea.Cmd) {
	m.answerAsk(tools.QuestionResponse{Answers: map[string]string{"_declined": "true"}})
	return m, nil
}
func (m Model) renderAskNav(width int) string {
	idx := m.askUserQIdx
	if m.askUserOnSubmit {
		idx = len(m.askUserQuestions)
	}
	labels := make([]string, len(m.askUserQuestions)+1)
	for i := range m.askUserQuestions {
		check := "☐"
		if _, ok := m.askUserAnswered[i]; ok {
			check = "☑"
		}
		labels[i] = check + " Q" + strconv.Itoa(i+1)
	}
	labels[len(labels)-1] = "✓ Submit"
	if visibleWidth(strings.Join(labels, "  "))+2 > m.width {
		return paint(truncateToWidth(fmt.Sprintf("%s (%d/%d)", labels[idx], idx+1, len(labels)), width, "…"), Theme.Accent)
	}
	for i, label := range labels {
		color := Theme.Dim
		if _, ok := m.askUserAnswered[i]; ok {
			color = Theme.Success
		}
		if i == idx {
			color = Theme.Accent
			label = ansiStyle(label, "\x1b[1m", "\x1b[22m")
		}
		labels[i] = paint(label, color)
	}
	return strings.Join(labels, "  ")
}

func (m Model) renderAskUserDialog() string { return m.renderQuestions(m.dialogAvailableRows()) }

func (m Model) renderQuestions(rows int) string {
	if !m.askUserDialog || len(m.askUserQuestions) == 0 {
		return ""
	}
	width := max(1, m.width-boolColumn(m.width > 2)*2)
	var lines []string
	title := ""
	if !m.askHideSubmit() {
		title = "Answer questions"
		lines = append(lines, m.renderAskNav(width))
	}
	focus, focusHeight := 0, 1
	hint := "Enter select"
	appendWrapped := func(text, color string, indent int, bold bool) {
		for _, line := range wrapTerminalTextOptions(plainTerminalText(text), max(1, width-indent), true, false) {
			if bold {
				line = ansiStyle(line, "\x1b[1m", "\x1b[22m")
			}
			if color != "" {
				line = paint(line, color)
			}
			lines = append(lines, strings.Repeat(" ", indent)+line)
		}
	}
	if m.askUserOnSubmit {
		appendWrapped("Review your answers", "", 0, true)
		lines = append(lines, "")
		for i, q := range m.askUserQuestions {
			appendWrapped(q.Text, "", 0, false)
			answer, ok := m.askUserAnswered[i]
			color := Theme.Success
			if !ok {
				answer = "Unanswered"
				color = Theme.Dim
			}
			appendWrapped(Icons.Arrow+" "+answer, color, 0, false)
		}
		lines = append(lines, "")
		action := "Submit answers"
		if !m.askAllAnswered() {
			action = "Answer remaining questions"
		}
		focus = len(lines) + m.askUserSubmitIdx
		for i, label := range []string{action, "Cancel"} {
			pointer, color := " ", Theme.Muted
			if i == m.askUserSubmitIdx {
				pointer, color = Icons.Arrow, Theme.Accent
			}
			lines = append(lines, paint(pointer+" "+label, color))
		}
	} else {
		idx := m.askUserQIdx
		q := m.askUserQuestions[idx]
		heading, detail, hasDetail := strings.Cut(q.Text, "\n")
		appendWrapped(heading, "", 0, true)
		if hasDetail {
			appendWrapped(detail, Theme.Muted, 0, false)
		}
		lines = append(lines, "")
		if q.MultiSelect {
			hint = "Space toggle · Enter confirm"
		}
		for i := range len(q.Options) + boolColumn(q.AllowCustomAnswer) {
			label, description := OtherLabel, ""
			pointer, color := " ", Theme.Text
			if i < len(q.Options) {
				label, description = q.Options[i].Label, q.Options[i].Description
				selected := m.askUserSelected[idx][i] || m.askUserAnswered[idx] == label
				if selected {
					color = Theme.Success
				}
				if q.MultiSelect {
					if selected {
						label = "☑ " + label
					} else {
						label = "☐ " + label
					}
				}
			}
			active := i == m.askUserCursors[idx]
			if active {
				focus = len(lines)
				pointer, color = Icons.Arrow, Theme.Accent
			}
			if i < 9 {
				label = strconv.Itoa(i+1) + ". " + label
			}
			line := truncateToWidth(pointer+" "+plainTerminalLine(label), max(1, width-1), "…")
			if active {
				line = ansiStyle(line, "\x1b[1m", "\x1b[22m")
			}
			lines = append(lines, " "+paint(line, color))
			if description != "" {
				appendWrapped(description, Theme.Muted, 3, false)
			}
			if active {
				focusHeight = len(lines) - focus
			}
		}
		if m.askUserOtherMode[idx] {
			text, row := m.renderTextField(m.askUserTextEditor, 4, Icons.Arrow+" ")
			focus, focusHeight = len(lines)+row, 1
			lines = append(lines, strings.Split(text, "\n")...)
		}
		if m.askInvalid[idx] {
			warning := "Choose at least one option."
			if m.askUserOtherMode[idx] {
				warning = "Enter a custom answer."
			}
			appendWrapped(warning, Theme.Warning, 1, false)
		}
	}
	hint += " · ↑↓ move"
	if !m.askHideSubmit() {
		hint += " · ←→/Tab switch"
	}
	hint += " · Esc cancel"
	if !m.askUserOnSubmit && m.askUserOtherMode[m.askUserQIdx] {
		hint = "Enter confirm · Esc back to choices"
	}
	return m.renderSelectorFrame(selectorFrameParams{title: title, hint: hint, content: strings.Join(lines, "\n"), width: m.width, rows: rows, focusRow: focus, focusHeight: focusHeight, scrollKey: "ask"})
}
