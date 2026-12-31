package ui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/images"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestForegroundScope(t *testing.T) {
	for _, tc := range []struct {
		name, status, task string
		busy               bool
	}{
		{"streaming", "", "", true}, {"compaction", "", "", true}, {"synchronous", "running", "", true}, {"background", "running", "agent-1", false}, {"complete", "completed", "", false}, {"stopped", "stopped", "", false}, {"failed", "failed", "", false}, {"idle", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newChatModel(t)
			m.streaming = tc.name == "streaming"
			m.compacting = tc.name == "compaction"
			if tc.status != "" {
				m.subagents = map[string]*subagentProgress{"call": {taskID: tc.task, status: tc.status}}
			}
			if m.foregroundBusy() != tc.busy {
				t.Fatal("incorrect foreground scope")
			}
		})
	}
}

func TestInterruptSettlesActiveAndQueuedPrompts(t *testing.T) {
	m := newChatModel(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m.cancelStream = cancel
	m.planApprovalDialog = true
	stopped := 0
	m.registry.AddCleanup(func() error { stopped++; return nil })
	perms := []chan agent.PermissionReply{make(chan agent.PermissionReply, 2), make(chan agent.PermissionReply, 2)}
	asks := []chan tools.QuestionResponse{make(chan tools.QuestionResponse, 2), make(chan tools.QuestionResponse, 2)}
	for i := range perms {
		m.enqueuePermission(agent.PermissionRequestEvent{ToolName: "ReadFile", ResponseCh: perms[i]})
		m.enqueueAsk(tools.AskUserRequest{ResponseCh: asks[i]})
	}
	m.interruptForeground()
	m.interruptForeground()
	if ctx.Err() == nil || stopped != 0 || m.modalActive() || m.permissionCurrent != nil || len(m.permissionQueue)+len(m.askQueue) != 0 {
		t.Fatal("foreground interrupt left prompts or stopped background resources")
	}
	for i := range perms {
		if len(perms[i]) != 1 || (<-perms[i]).Response != agent.PermDeny || len(asks[i]) != 1 || len((<-asks[i]).Answers) != 0 {
			t.Fatal("missing or duplicate reply", i)
		}
	}
	if err := m.Dispose(); err != nil || stopped != 1 {
		t.Fatal(stopped, err)
	}
}

func TestInterruptControls(t *testing.T) {
	ctrl := tea.KeyMsg{Type: tea.KeyCtrlC}
	t.Run("repeated while busy", func(t *testing.T) {
		m := newChatModel(t)
		m.streaming = true
		calls := 0
		m.cancelStream = func() { calls++ }
		for i := 1; i <= 2; i++ {
			next, cmd := m.Update(ctrl)
			m = asModel(t, next)
			if cmd != nil || calls != i || !m.ctrlCDeadline.IsZero() {
				t.Fatal(calls, m.ctrlCDeadline)
			}
		}
	})
	for _, reset := range []string{"none", "input", "timeout"} {
		t.Run(reset, func(t *testing.T) {
			m := newChatModel(t)
			m.editor.SetValue("draft")
			m.interruptForeground()
			next, _ := m.Update(ctrl)
			m = asModel(t, next)
			if m.editor.Value() != "" || m.ctrlCDeadline.IsZero() {
				t.Fatal(m.editor)
			}
			generation := m.ctrlCGeneration
			switch reset {
			case "input":
				next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
			case "timeout":
				next, _ = m.Update(ctrlCExpiredMsg{generation})
			}
			m = asModel(t, next)
			if reset != "none" {
				if !m.ctrlCDeadline.IsZero() {
					t.Fatal("hint still active")
				}
				next, _ = m.Update(ctrl)
				m = asModel(t, next)
				next, _ = m.Update(ctrlCExpiredMsg{generation})
				m = asModel(t, next)
				if m.ctrlCDeadline.IsZero() {
					t.Fatal("old timeout cleared a new hint")
				}
			}
			_, cmd := m.Update(ctrl)
			if cmd == nil {
				t.Fatal("missing quit")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatal("expected quit")
			}
		})
	}
}

func TestModalInvalidatesClipboard(t *testing.T) {
	m := newChatModel(t)
	m.editor.SetValue("unchanged")
	m.pasteImage()
	msg := clipboardImageMsg{generation: m.pasteGeneration, result: images.SaveClipboardImageResult{OK: true, Value: "late.png"}}
	next, _ := m.Update(hostPermissionMsg{agent.PermissionRequestEvent{ToolName: "Bash", ResponseCh: make(chan agent.PermissionReply, 1)}})
	m = asModel(t, next)
	if !m.permDialog || m.pastingImage {
		t.Fatal("pending paste while composer inactive")
	}
	m = pressEsc(t, m)
	next, _ = m.Update(msg)
	m = asModel(t, next)
	if m.editor.Value() != "unchanged" {
		t.Fatal(m.editor)
	}
}
