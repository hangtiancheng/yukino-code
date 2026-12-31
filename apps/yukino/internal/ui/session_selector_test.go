package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func pickerKey(t *testing.T, m Model, keys ...tea.KeyType) Model {
	t.Helper()
	for _, key := range keys {
		next, _ := m.Update(tea.KeyMsg{Type: key})
		m = asModel(t, next)
	}
	return m
}

func pickerText(t *testing.T, m Model, value string) Model {
	t.Helper()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(value)})
	return asModel(t, next)
}

func TestSessionPickerScopeOrderSearchAndFocus(t *testing.T) {
	m, ids := newTreeTestModel(t)
	wd, _ := os.Getwd()
	other := t.TempDir()
	now := time.Now()
	p := &sessionPicker{cwd: wd, currentID: ids.id, order: "recent", rows: []session.ProjectSessionInfo{
		{ProjectKey: "other", Cwd: other, SessionInfo: session.SessionInfo{ID: ids.id, Metadata: session.Metadata{Name: "Alpha", Archived: true, Tags: []string{"foo"}}, ModTime: now}},
		{ProjectKey: "local", Cwd: wd, SessionInfo: session.SessionInfo{ID: "next", FirstMessage: "try Alpha", ModTime: now.Add(time.Hour)}},
		{ProjectKey: "local", Cwd: wd, SessionInfo: session.SessionInfo{ID: ids.id, Metadata: session.Metadata{Name: "Zulu Alpha"}, LastUserMessageTime: &now}},
	}}
	p.focusCurrent()
	m.resume = p
	m.width, m.height = 240, 26
	check := func(n int, name string) {
		t.Helper()
		rows, i, _ := p.matches()
		if len(rows) != n || n > 0 && rows[i].Name != name {
			t.Fatalf("expected %d rows focused on %s, got %d of %+v", n, name, i, rows)
		}
	}
	check(2, "Zulu Alpha")
	m = pickerKey(t, m, tea.KeyCtrlA, tea.KeyCtrlX, tea.KeyCtrlS, tea.KeyCtrlK)
	check(3, "Zulu Alpha")
	for _, part := range []string{"All projects · modified", "Ctrl+N named", "including archived", "#foo", " · archived", wd} {
		if !strings.Contains(ansi.Strip(m.renderResumeDialog()), part) {
			t.Fatalf("%q missing from %s", part, m.renderResumeDialog())
		}
	}
	m = pickerText(t, m, "Alpha")
	check(3, "")
	m = pickerKey(t, m, tea.KeyCtrlS, tea.KeyCtrlN, tea.KeyCtrlP)
	check(2, "Alpha")
	if strings.Contains(ansi.Strip(m.renderResumeDialog()), wd) {
		t.Fatal("path visible")
	}
	m = pickerKey(t, m, tea.KeyCtrlU)
	check(2, "Zulu Alpha")
	m = pickerText(t, m, "tag:")
	check(0, "")
	m = pickerKey(t, m, tea.KeyEnter)
	m = pickerText(t, m, "foo name:alpha")
	check(1, "Alpha")
	m = pickerKey(t, m, tea.KeyCtrlD)
	if p.action != "delete" {
		t.Fatal("confused same IDs across projects")
	}
	m.width = 32
	if view := ansi.Strip(m.renderResumeDialog()); !strings.Contains(view, "Delete session · Alpha") || !strings.Contains(view, "Y delete") {
		t.Fatal(view)
	}
	m = pickerKey(t, m, tea.KeyEsc, tea.KeyCtrlU, tea.KeyCtrlD)
	if p.failure != activeSessionDeleteError {
		t.Fatal(p.failure)
	}
	m = pickerKey(t, m, tea.KeyCtrlR, tea.KeyCtrlU)
	m = pickerText(t, m, strings.Repeat("🧊", 129))
	if len([]rune(p.draft)) != 128 {
		t.Fatal("name limit")
	}
	m = pickerKey(t, m, tea.KeyEsc, tea.KeyDown, tea.KeyCtrlR, tea.KeyEnter)
	if p.failure == "" || p.action != "rename" {
		t.Fatal("failed rename must remain editable")
	}
	m = pickerKey(t, m, tea.KeyEsc, tea.KeyEsc)
	if m.resume != nil {
		t.Fatal("picker did not close")
	}
}

func TestSessionPickerRenameDeleteConfirmation(t *testing.T) {
	m, ids := newTreeTestModel(t)
	cwd, _ := os.Getwd()
	id := session.NewID()
	if err := session.SaveMessage(cwd, id, session.Message{Role: "user", Content: "another session"}); err != nil {
		t.Fatal(err)
	}
	next, _ := m.handleResume("--all --archived")
	m = asModel(t, next)
	m.width, m.height = 96, 18
	if m.resume == nil || !m.resume.all || !m.resume.archived {
		t.Fatal("picker flags")
	}
	m = pickerKey(t, m, tea.KeyCtrlR)
	if s := ansi.Strip(m.renderResumeDialog()); !strings.Contains(s, "Name: type a name") {
		t.Fatal(s)
	}
	m = pickerText(t, m, " New name ")
	m = pickerKey(t, m, tea.KeyEnter)
	if meta, err := session.ReadMetadata(cwd, ids.id); err != nil || meta.Name != "New name" {
		t.Fatal(meta, err, m.resume.failure)
	}
	m = pickerText(t, m, id)
	m = pickerKey(t, m, tea.KeyCtrlD, tea.KeyEnter)
	m = pickerText(t, m, "n")
	if _, err := session.Open(cwd, id); err != nil {
		t.Fatal(err)
	}
	m = pickerKey(t, m, tea.KeyCtrlD)
	m = pickerText(t, m, "Y")
	if _, err := session.Open(cwd, id); err == nil {
		t.Fatal("not deleted", m.resume.failure)
	}
	if _, err := session.Open(cwd, ids.id); err != nil {
		t.Fatal(err)
	}
}

func TestSessionPickerResponsiveWindow(t *testing.T) {
	m, _ := newTreeTestModel(t)
	wd, _ := os.Getwd()
	p := &sessionPicker{cwd: wd, order: "name", all: true}
	for i := range 40 {
		p.rows = append(p.rows, session.ProjectSessionInfo{Cwd: wd, SessionInfo: session.SessionInfo{ID: fmt.Sprintf("session%02d", i), FirstMessage: "项目"}})
	}
	m.resume = p
	m = pickerKey(t, m, tea.KeyUp, tea.KeyCtrlK)
	for _, width := range []int{12, 32, 60, 100} {
		for _, height := range []int{6, 10, 14, 20, 40} {
			m.width, m.height = width, height
			view := ansi.Strip(m.renderResumeDialog())
			if strings.Count(strings.TrimSuffix(view, "\n"), "\n")+1 > max(1, m.dialogAvailableRows()) || strings.Count(view, "0 messages ·") > 10 {
				t.Fatalf("%dx%d: %q", width, height, view)
			}
			for line := range strings.SplitSeq(view, "\n") {
				if visibleWidth(line) > width {
					t.Fatal(line)
				}
			}
			if width >= 60 && height >= 20 && !strings.Contains(view, "session39") {
				t.Fatal(view)
			}
		}
	}
}

func TestResumeConfirmationAndSessionReset(t *testing.T) {
	for _, action := range []string{"cancel", "shutdown", "stale", "copy"} {
		t.Run(action, func(t *testing.T) {
			m, ids := newTreeTestModel(t)
			cwd, _ := os.Getwd()
			other := t.TempDir()
			save := func() {
				t.Helper()
				if err := session.SaveMessage(other, ids.id, session.Message{Role: "user", Content: "saved in other project"}); err != nil {
					t.Fatal(err)
				}
			}
			save()
			m.totalInput = 42
			next, wait := m.resumeTarget(cwd, session.ResumeTargetPayload{ID: ids.id, Cwd: other, Destination: cwd, Copy: true})
			m = asModel(t, next)
			if !m.askUserDialog || wait == nil || len(m.askUserQuestions) != 1 {
				t.Fatal("missing confirmation")
			}
			if action == "shutdown" {
				m.lifeCancel()
				if wait() != nil {
					t.Fatal("continued after shutdown")
				}
				return
			}
			answer := "copy"
			if action == "stale" {
				save()
			}
			if action == "cancel" {
				answer = "cancel"
			}
			m.askUserRespCh <- tools.QuestionResponse{Answers: map[string]string{m.askUserQuestions[0].Text: answer}}
			next, _ = m.Update(wait())
			m = asModel(t, next)
			if action == "copy" {
				if m.sessionID == ids.id || m.totalInput != 0 || len(session.ListSessions(cwd)) != 2 {
					t.Fatal(m.sessionID, m.totalInput, m.chatMessages)
				}
			} else if m.sessionID != ids.id || m.totalInput != 42 || len(session.ListSessions(cwd)) != 1 {
				t.Fatal("unexpected state change")
			}
			if _, err := session.Open(other, ids.id); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func BenchmarkSessionSearch(b *testing.B) {
	p := sessionPicker{cwd: b.TempDir(), all: true, query: "feature", order: "name"}
	for i := range 2048 {
		p.rows = append(p.rows, session.ProjectSessionInfo{Cwd: p.cwd, SessionInfo: session.SessionInfo{ID: fmt.Sprintf("session-%d", i), FirstMessage: fmt.Sprintf("Implement feature %d", i)}})
	}
	for _, mode := range []string{"navigate", "type"} {
		b.Run(mode, func(b *testing.B) {
			for b.Loop() {
				if mode == "type" {
					if p.query == "feature" {
						p.query = "featur"
					} else {
						p.query = "feature"
					}
				}
				rows, _, _ := p.matches()
				if len(rows) != len(p.rows) {
					b.Fatal(len(rows))
				}
				p.focused = sessionKey(rows[len(rows)-1])
			}
		})
	}
}

func TestInteractiveRestoration(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprintf("missing=%t", missing), func(t *testing.T) {
			m, ids := newTreeTestModel(t)
			defer m.Dispose()
			wd, _ := os.Getwd()
			other := t.TempDir()
			if err := session.SaveMessage(other, ids.id, session.Message{Role: "user", Content: "external"}); err != nil {
				t.Fatal(err)
			}
			if missing {
				if err := os.Remove(other); err != nil {
					t.Fatal(err)
				}
			}
			next, wait := m.resumeTarget(wd, session.ResumeTargetPayload{ID: ids.id, Cwd: other})
			m = asModel(t, next)
			answer := func(action string) {
				t.Helper()
				if !m.askUserDialog || wait == nil || len(m.askUserQuestions) != 1 || m.askUserQuestions[0].Options[0].Label != action {
					t.Fatalf("expected %s: %+v", action, m.askUserQuestions)
				}
				next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
				m = asModel(t, next)
				next, wait = m.Update(wait())
				m = asModel(t, next)
			}
			if missing {
				answer("copy here")
				if len(session.ListSessions(wd)) != 1 {
					t.Fatal("published before confirmation")
				}
				answer("copy")
				if m.ProjectSwitch != nil || m.sessionID == ids.id || len(session.ListSessions(wd)) != 2 {
					t.Fatal("did not copy into current directory", m.chatMessages)
				}
			} else {
				answer("restore")
				// Restoration canonicalizes symlinked paths (macOS TMPDIR is /var -> /private/var).
				canonical, err := filepath.EvalSymlinks(other)
				if err != nil {
					t.Fatal(err)
				}
				if m.ProjectSwitch == nil || m.ProjectSwitch.SourceSessionID != ids.id || m.ProjectSwitch.Copy || m.ProjectSwitch.Destination != canonical || len(session.ListSessions(wd)) != 1 {
					t.Fatalf("incorrect switch %+v", m.ProjectSwitch)
				}
			}
		})
	}
}
