package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
)

type thinkingClient struct {
	llm.Client
	current string
	levels  []string
}

func (c *thinkingClient) GetSupportedThinkingLevels() []string { return c.levels }
func (c *thinkingClient) GetThinkingLevel() string             { return c.current }
func (c *thinkingClient) SetThinkingLevel(level string) string { c.current = level; return level }

func TestThinkingSelection(t *testing.T) {
	m := settingsModel(t)
	c := &thinkingClient{current: "medium", levels: []string{"low", "medium", "high"}}
	m.client = c
	open := func() { next, _ := m.openThinkingDialog(); m = next.(Model) }
	press := func(key tea.KeyType) { next, _ := m.handleChat(tea.KeyMsg{Type: key}); m = next.(Model) }
	open()
	if m.thinkingFocus != "medium" || !strings.Contains(stripANSI(m.renderThinkingDialog()), ThinkingDescriptions["medium"]) {
		t.Fatal(m.renderThinkingDialog())
	}
	for _, tc := range []struct {
		key  tea.KeyType
		want string
	}{
		{tea.KeyLeft, "low"}, {tea.KeyUp, "high"}, {tea.KeyRight, "low"}, {tea.KeyDown, "medium"}, {tea.KeyDown, "high"}, {tea.KeyCtrlT, "high"},
	} {
		press(tc.key)
		if m.thinkingFocus != tc.want || c.current != "medium" {
			t.Fatal(m.thinkingFocus, c.current)
		}
	}
	press(tea.KeyEsc)
	if m.thinkingDialog || c.current != "medium" {
		t.Fatal("cancel committed")
	}
	open()
	press(tea.KeyDown)
	c.levels = []string{"low", "high"}
	if _, i := m.thinkingChoices(); i != 1 {
		t.Fatal("focus lost on reorder")
	}
	c.levels = []string{"off", "low"}
	if _, i := m.thinkingChoices(); i != 0 {
		t.Fatal("missing choice did not fall back")
	}
	c.levels = nil
	press(tea.KeyEnter)
	if !m.thinkingDialog || !strings.Contains(stripANSI(m.renderThinkingDialog()), "No levels available") {
		t.Fatal(m.renderThinkingDialog())
	}
	c.levels = []string{"off", "low"}
	press(tea.KeyRight)
	press(tea.KeyEnter)
	if m.thinkingDialog || c.current != "low" {
		t.Fatal(c.current, m.chatMessages)
	}
}

func TestThinkingLayout(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	m := newChatModel(t)
	defer m.Dispose()
	m.client = &thinkingClient{current: "max", levels: config.ThinkingLevels}
	next, _ := m.openThinkingDialog()
	m = next.(Model)
	for _, profile := range []termenv.Profile{termenv.Ascii, termenv.TrueColor} {
		lipgloss.SetColorProfile(profile)
		for _, w := range []int{1, 20, 32, 48, 80, 120} {
			t.Run(fmt.Sprintf("%v/%d", profile, w), func(t *testing.T) {
				for _, h := range []int{24, 12, 10, 8, 5, 2} {
					m.width, m.height = w, h
					view := strings.TrimSuffix(stripANSI(m.renderThinkingDialog()), "\n")
					lines := strings.Split(view, "\n")
					if len(lines) > m.dialogAvailableRows() {
						t.Fatal(h, m.dialogAvailableRows(), view)
					}
					for _, line := range lines {
						if visibleWidth(line) > w {
							t.Fatalf("width %d: %q", w, line)
						}
					}
					if w >= 48 && h >= 10 && (!strings.Contains(view, "max") || !strings.Contains(view, "Esc cancel")) {
						t.Fatalf("lost focus or footer at %dx%d\n%s", w, h, view)
					}
				}
			})
		}
	}
}
