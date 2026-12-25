package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
)

func newPermDialogModel(t *testing.T) (Model, chan agent.PermissionReply) {
	t.Helper()
	m := newChatModel(t)
	ch := make(chan agent.PermissionReply, 1)
	m, _ = m.handleAgentEvent(agent.PermissionRequestEvent{ToolName: "Bash", Desc: "rm -rf build", ResponseCh: ch})
	return m, ch
}
func pressKey(m Model, key tea.KeyMsg) Model { next, _ := m.handlePermDialog(key); return next.(Model) }
func TestPermissionOptionsRequireRememberScopes(t *testing.T) {
	m, ch := newPermDialogModel(t)
	if len(m.permissionOptions()) != 2 {
		t.Fatal("offered remember without a scope")
	}
	m = pressKey(m, tea.KeyMsg{Type: tea.KeyUp})
	m = pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if reply := <-ch; reply.Response != agent.PermDeny {
		t.Fatal(reply)
	}
	m, ch = newPermDialogModel(t)
	m.permissionCurrent.Decision = permissions.Decision{RememberPatterns: []string{"Bash(go test*)"}}
	if len(m.permissionOptions()) != 3 {
		t.Fatal("remember scope omitted")
	}
	m = pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	m = pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if reply := <-ch; reply.Response != agent.PermAllowAlways {
		t.Fatal(reply)
	}
}
func TestPermissionRequestsStayFIFOAndCancel(t *testing.T) {
	m, first := newPermDialogModel(t)
	second := make(chan agent.PermissionReply, 1)
	third := make(chan agent.PermissionReply, 1)
	ctx, cancel := context.WithCancel(context.Background())
	m.enqueuePermission(agent.PermissionRequestEvent{Context: ctx, ToolName: "second", ResponseCh: second})
	m.enqueuePermission(agent.PermissionRequestEvent{ToolName: "third", ResponseCh: third})
	if m.permToolName != "Bash" {
		t.Fatal("active request overwritten")
	}
	cancel()
	m = pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if (<-first).Response != agent.PermAllow || (<-second).Response != agent.PermDeny || m.permToolName != "third" {
		t.Fatal("FIFO/cancellation mismatch")
	}
	m.streaming = true
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	m = asModel(t, next)
	if m.permDialog || m.permRespCh != nil || (<-third).Response != agent.PermDeny {
		t.Fatal("interrupt left pending permission")
	}
}
func TestPermissionFrameShowsScopeAndKeepsFocusVisible(t *testing.T) {
	m, _ := newPermDialogModel(t)
	m.width = 40
	m.height = 12
	m.permissionCurrent.Decision.RememberPatterns = []string{"Bash(go test*)", "Bash(go vet*)"}
	m.permCursor = 2
	rendered := plainTerminalText(m.renderPermDialog())
	if !strings.Contains(rendered, "→ Deny") || !strings.Contains(rendered, "Allow Bash?") {
		t.Fatalf("focus/title missing: %q", rendered)
	}
	if strings.Contains(rendered, "what to do differently") {
		t.Fatal("obsolete feedback editor")
	}
}

func TestPermissionDialogShowsSourceAndArgs(t *testing.T) {
	m := newReadyChatModel(t)
	callback := m.newRunAgent(t.Context()).OnPermissionRequest
	ch := make(chan agent.PermissionReply, 1)
	go func() {
		ch <- callback(t.Context(), agent.PermissionRequestEvent{
			AgentName: "plan", Cwd: "/tmp/project", ToolName: "Bash", Args: map[string]any{"command": "go test"},
			Decision: permissions.Decision{Reason: "Approval required", RememberPatterns: []string{"Bash(go test*)"}}, Desc: "ignored",
		})
	}()
	next, _ := m.Update(m.listenForHostPermission()())
	m = asModel(t, next)
	m.width = 80
	m.height = 24
	rendered := plainTerminalText(m.renderPermDialog())
	if !strings.Contains(rendered, "Allow Bash? (plan)") || !strings.Contains(rendered, "/tmp/project") || !strings.Contains(rendered, "go test") {
		t.Fatalf("source/args missing: %q", rendered)
	}
	if !strings.Contains(rendered, "Approval required") || !strings.Contains(rendered, "Bash(go test*)") {
		t.Fatalf("approval context missing: %q", rendered)
	}
	m = pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if reply := <-ch; reply.Response != agent.PermAllowAlways {
		t.Fatal(reply)
	}
}

func TestPermissionDialogShowsPatchTargetsAndReason(t *testing.T) {
	args := map[string]any{"patch": "--- old.txt\n+++ /dev/null\n@@ -1,1 +0,0 @@\n-old\n--- source.txt\n+++ destination.txt\n@@ -1,1 +1,1 @@\n-old\n+new\n"}
	for _, extraPath := range []string{"", "misleading.txt"} {
		desc := permissions.DescribeToolAction("ApplyPatch", args)
		if extraPath != "" {
			args["file_path"] = extraPath
			desc = ""
		}
		m := newChatModel(t)
		m, _ = m.handleAgentEvent(agent.PermissionRequestEvent{
			ToolName: "ApplyPatch", Args: args, Desc: desc,
			Decision: permissions.Decision{Reason: "Mode: default", RememberPatterns: []string{"ApplyPatch(src/*)"}},
		})
		rendered := plainTerminalText(m.renderPermDialog())
		for _, detail := range []string{"Delete old.txt", "Move source.txt → destination.txt", "Mode: default", "ApplyPatch(src/*)"} {
			if !strings.Contains(rendered, detail) || strings.Contains(rendered, "misleading.txt") {
				t.Fatalf("incorrect patch details: %q", rendered)
			}
		}
	}
}
