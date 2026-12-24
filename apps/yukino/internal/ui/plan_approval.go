package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/plan_file"
	"github.com/hangtiancheng/yukino-code/apps/yukino/prompt"
)

func (m Model) handlePlanApproval(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.Type == tea.KeyEsc {
		return m.deferPlanApproval()
	}
	if m.planEditingFeedback {
		m.planApprovalEditor.SetWidth(max(1, m.width-6))
		action := editTextField(&m.planApprovalEditor, msg, true)
		if strings.TrimSpace(m.planApprovalEditor.Value()) != "" {
			m.planFeedbackRequired = false
		}
		switch action {
		case "escape":
			return m.deferPlanApproval()
		case "submit":
			return m.sendPlanFeedback(m.planApprovalEditor.Value())
		case "up-boundary":
			m.planEditingFeedback = false
		}
		return m, nil
	}
	count := len(plan_file.ApprovalOptions)
	switch msg.Type {
	case tea.KeyUp:
		m.planApprovalCursor = (m.planApprovalCursor + count - 1) % count
	case tea.KeyDown:
		m.planApprovalCursor = (m.planApprovalCursor + 1) % count
	case tea.KeyEnter:
		choice := plan_file.ApprovalOptions[m.planApprovalCursor].Choice
		switch choice {
		case "feedback":
			m.planEditingFeedback = true
		case "defer":
			return m.deferPlanApproval()
		case "manual", "yolo":
			return m.executePlanApproval(choice)
		}
	}
	return m, nil
}

func (m Model) deferPlanApproval() (tea.Model, tea.Cmd) {
	m.planApprovalDialog = false
	m.planEditingFeedback = false
	m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: plan_file.ApprovalDeferred})
	return m, nil
}

func (m Model) executePlanApproval(choice string) (tea.Model, tea.Cmd) {
	m.planApprovalDialog = false
	if m.ag == nil || m.ag.Checker == nil {
		return m, nil
	}
	checker := m.ag.Checker
	planPath, _ := plan_file.GetOrCreatePlanPath(checker)
	planContent, _ := plan_file.LoadPlan(checker)
	mode, message := permissions.ModeDefault, plan_file.ApprovalManual
	if choice == "yolo" {
		mode, message = permissions.ModeBypass, plan_file.ApprovalYOLO
	}
	checker.ExitPlanMode(mode)
	m.conversation.AddSystemReminder(prompt.BuildPlanModeExitReminder(planPath, planContent != ""))
	m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: message})
	if planContent == "" {
		return m, nil
	}
	return m.sendMessage("Execute this plan:\n\n"+planContent, nil)
}

func (m Model) sendPlanFeedback(feedback string) (tea.Model, tea.Cmd) {
	feedback = strings.TrimSpace(feedback)
	if feedback == "" {
		m.planFeedbackRequired = true
		return m, nil
	}
	m.planApprovalDialog = false
	m.planEditingFeedback = false
	m.planApprovalEditor = newInputEditor()
	m.planFeedbackRequired = false
	return m.sendMessage(feedback, nil)
}

func (m Model) renderPlanApprovalDialog() string {
	width := max(1, m.width-boolColumn(m.width > 2)*2)
	var lines []string
	focus := m.planApprovalCursor
	focusHeight := 1
	hint := "↑↓ move · Enter select · Esc keep planning"
	if !m.planEditingFeedback {
		for i, option := range plan_file.ApprovalOptions {
			if width <= 2 {
				continue
			}
			prefix, color := "  ", Theme.Muted
			if i == m.planApprovalCursor {
				prefix, color = Icons.Arrow+" ", Theme.Accent
			}
			line := " " + paint(truncateToWidth(prefix+option.Label, max(0, width-2), "…"), color)
			if i == m.planApprovalCursor {
				line = lipgloss.NewStyle().Background(lipgloss.Color(Theme.SelectedBg)).Width(width).Render(line)
			}
			lines = append(lines, line)
		}
	} else {
		hint = "Enter send · Esc keep planning"
		lines = append(lines, " "+paint("What should change?", Theme.Muted))
		text, row := m.renderTextField(m.planApprovalEditor, 1, Icons.Arrow+" ")
		focus = len(lines) + row
		fieldLines := strings.Split(text, "\n")
		focusHeight = len(fieldLines)
		lines = append(lines, fieldLines...)
		if m.planFeedbackRequired {
			focusHeight++
			lines = append(lines, " "+paint("Enter feedback to send it.", Theme.Error))
		}
	}
	return m.renderSelectorFrame(selectorFrameParams{
		title:       "Plan complete",
		hint:        hint,
		content:     strings.Join(lines, "\n"),
		width:       m.width,
		rows:        m.dialogAvailableRows(),
		focusRow:    focus,
		focusHeight: focusHeight,
	})
}
