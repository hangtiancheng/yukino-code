package ui

import (
	"context"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type startupQuestion struct {
	dialog      Model
	interrupted bool
}

func (s startupQuestion) Init() tea.Cmd { return nil }
func (s startupQuestion) View() string {
	return strings.TrimSuffix(s.dialog.renderQuestions(max(1, s.dialog.height-1)), "\n")
}
func (s startupQuestion) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch key := msg.(type) {
	case tea.WindowSizeMsg:
		if key.Width > 0 && key.Height > 0 {
			s.dialog.width, s.dialog.height = key.Width, key.Height
		}
	case tea.KeyMsg:
		if key.Type == tea.KeyCtrlC || key.Type == tea.KeyCtrlD {
			s.interrupted = true
			s.dialog.denyAllInteractions()
			return s, tea.Quit
		}
		next, _ := s.dialog.handleAskUserDialog(key)
		s.dialog = next.(Model)
		if !s.dialog.askUserDialog {
			return s, tea.Quit
		}
	}
	return s, nil
}

func (input *TerminalInput) AskStartupQuestion(ctx context.Context, q tools.Question) (string, error) {
	reply := make(chan tools.QuestionResponse, 1)
	s := startupQuestion{dialog: Model{width: 80, height: 24, selectorScrolls: map[string]int{}}}
	s.dialog.enqueueAsk(tools.AskUserRequest{Questions: []tools.Question{q}, ResponseCh: reply})
	result, err := tea.NewProgram(s, tea.WithContext(ctx), tea.WithInput(input.Stdin), tea.WithOutput(os.Stdout)).Run()
	if err != nil {
		return "", err
	}
	if result.(startupQuestion).interrupted {
		return "", context.Canceled
	}
	select {
	case response := <-reply:
		return response.Answers[q.Text], nil
	default:
		return "", context.Canceled
	}
}
