package ui

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/images"
)

func checkFrame(t *testing.T, out string, width, maxRows int) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if len(lines) > maxRows || !utf8.ValidString(out) {
		t.Fatalf("invalid frame %q", out)
	}
	for _, line := range lines {
		if visibleWidth(line) > width {
			t.Errorf("row exceeds %d columns: %q", width, line)
		}
	}
}

func TestComposerFooter(t *testing.T) {
	d := footerData{contextTokens: 40000, contextWindow: 200000, inputTokens: 1250, outputTokens: 230, model: "compact-model", mode: "plan", provider: "very-long-provider-name", sessionID: "01234567-89ab-cdef-0123-456789abcdef", cwd: "/workspace/project"}
	const stats = "↑1.3K ↓230 20.0%/200K"
	t.Run("metadata", func(t *testing.T) {
		v := d
		v.provider = "provider\x1b[31mred\x1b[0m\nnext"
		v.model = "model\r\nname\twide\x07"
		v.cwd = "/project\nfolder"
		out := plainTerminalText(renderFooter(v, 150, 3))
		if !strings.Contains(out, "providerred next/model name  wide") || !strings.Contains(out, "/project folder") || lineCount(out) != 2 {
			t.Fatal(out)
		}
	})
	t.Run("wide", func(t *testing.T) {
		out := plainTerminalText(renderFooter(d, 150, 3))
		for _, part := range []string{stats, "very-long-provider-name/compact-model · Plan  Shift+Tab to cycle", d.sessionID} {
			if !strings.Contains(out, part) || lineCount(out) != 2 {
				t.Fatal(out)
			}
		}
		m := newChatModel(t)
		m.width = 150
		m.providerDialog = true
		if strings.Contains(m.renderFooter(3), "Shift+Tab") {
			t.Fatal("inactive shortcut shown while selecting provider")
		}
	})
	t.Run("priority", func(t *testing.T) {
		width := visibleWidth(stats+"  compact-model · Plan") + 2
		for w, want := range map[int]string{width: "compact-model", width - 5: "compact…"} {
			_, last, _ := strings.Cut(plainTerminalText(renderFooter(d, w, 3)), "\n")
			if strings.TrimSpace(last) != stats+"  "+want+" · Plan" {
				t.Fatalf("%d: %q", w, last)
			}
		}
	})
	t.Run("long path", func(t *testing.T) {
		v := d
		v.cwd = strings.Repeat("/工作目录/", 20)
		first, _, _ := strings.Cut(plainTerminalText(renderFooter(v, 70, 3)), "\n")
		if !strings.Contains(first, "…") || !strings.HasSuffix(first, d.sessionID) || visibleWidth(first) > 70 {
			t.Fatal(first)
		}
	})
	t.Run("tiny", func(t *testing.T) {
		out := plainTerminalText(renderFooter(d, 16, 3))
		if lineCount(out) != 3 || strings.Contains(out, d.sessionID) || !strings.Contains(out, d.model) || !strings.Contains(out, "Plan") {
			t.Fatal(out)
		}
	})
	for _, w := range []int{1, 2, 3, 8, 16, 24, 40, 80, 120} {
		t.Run(fmt.Sprintf("columns=%d", w), func(t *testing.T) {
			v := d
			v.model = strings.Repeat("模型-", 30)
			v.mode = "acceptEdits"
			v.cwd = strings.Repeat("/工作目录/项目/", 10)
			for rows := 1; rows <= 3; rows++ {
				checkFrame(t, renderFooter(v, w, rows), w, rows)
			}
		})
	}
	for mode, label := range map[string]string{"default": "Default", "acceptEdits": "Accept Edits", "plan": "Plan", "bypassPermissions": "YOLO"} {
		t.Run(mode, func(t *testing.T) {
			v := d
			v.mode = mode
			if out := renderFooter(v, 24, 3); !strings.Contains(out, label) {
				t.Fatal(out)
			}
		})
	}
	t.Run("unknown limit", func(t *testing.T) {
		v := d
		v.inputTokens = 1250000
		v.outputTokens = 12500
		v.contextWindow = 0
		out := plainTerminalText(renderFooter(v, 150, 3))
		if !strings.Contains(out, "↑1.3M ↓12.5K") || strings.Contains(out, "%/") {
			t.Fatal(out)
		}
	})
}

func TestComposerBorders(t *testing.T) {
	for _, w := range []int{1, 2, 3, 4, 5, 8, 12, 20, 28, 40, 80, 100} {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			for _, status := range []string{"", "\x1b[35m思考 e\u0301\x1b[0m"} {
				for _, down := range []bool{true, false} {
					if out := statusBorder(w, status, "⠋", 123, down); visibleWidth(out) != w || strings.Contains(out, "\n") {
						t.Fatalf("width %d: %q", w, out)
					}
				}
			}
		})
	}
	for _, tc := range []struct {
		width                    int
		status, prefix, overflow string
		hidden                   int
		down                     bool
	}{
		{80, "思考 é", "── ⠋ 思考 é ", " ↑ 4 more ", 4, false},
		{30, "A status too long to share the border", "── ⠋ ", " ↑ 3 more ", 3, false},
		{40, "", "────", " ↓ 5 more ", 5, true},
	} {
		t.Run(tc.overflow, func(t *testing.T) {
			out := statusBorder(tc.width, tc.status, "⠋", tc.hidden, tc.down)
			before, _, ok := strings.Cut(out, tc.overflow)
			if !ok || !strings.HasPrefix(out, tc.prefix) || visibleWidth(before) != (tc.width-visibleWidth(tc.overflow))/2 || strings.Contains(out, "A status") || tc.down && strings.Contains(out, "⠋") {
				t.Fatal(out)
			}
		})
	}
	if out := statusBorder(24, "Retrying: service unavailable", "⠋", 0, false); !strings.Contains(out, "Retrying:") || !strings.Contains(out, "…") || visibleWidth(out) != 24 {
		t.Fatal(out)
	}
	m := newChatModel(t)
	m.width = 60
	m.streaming = true
	m.editor.SetValue(strings.Repeat("line\n", 19) + "end")
	m.editor.line = 10
	out := plainTerminalText(m.renderComposer(12))
	if lineCount(out) != 9 || !strings.Contains(out, " ↑ 7 more ") || !strings.Contains(out, " ↓ 6 more ") || strings.Contains(out, "Shift+Tab") {
		t.Fatal(out)
	}
}

func TestComposerViewport(t *testing.T) {
	for _, w := range []int{1, 2, 4, 7, 20, 40, 80} {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			m := newReadyChatModel(t)
			m.width = w
			text := strings.Repeat("中😁é", 200)
			m.editor.SetValue(text)
			m.editor.col = len([]rune(text)) / 2
			frame := m.renderComposer(12)
			checkFrame(t, frame, w, 9)
			if lineCount(frame) != 9 || strings.Count(frame, cursorMarker) != 1 || strings.Contains(frame, "\x1b[7m") || m.editor.Value() != text {
				t.Fatal(frame)
			}
			if w >= 20 && (!strings.Contains(frame, "中") || strings.Count(frame, "more") != 2) {
				t.Fatal(frame)
			}
		})
	}
}

func composerKeys(t *testing.T, m Model, keys ...tea.KeyType) Model {
	t.Helper()
	for _, key := range keys {
		next, _ := m.handleComposerKey(tea.KeyMsg{Type: key})
		m = asModel(t, next)
	}
	return m
}

func TestComposerCompletion(t *testing.T) {
	for _, tag := range []string{"[skill]", "[custom]"} {
		t.Run(tag, func(t *testing.T) {
			m := newChatModel(t)
			m.slashMatches = []*commands.Command{{Name: "help", Description: "Show all available commands"}, {Name: "model", Description: "Choose the active model " + tag}}
			m.width = 30
			if out := m.renderSlashMenu(8); !strings.Contains(out, Icons.Arrow+" /help") || !strings.Contains(out, "/model") || strings.Contains(out, "Show all") || strings.Contains(out, tag) {
				t.Fatal(out)
			}
			m.width = 80
			if out := m.renderSlashMenu(8); !strings.Contains(out, "Show all available commands") || !strings.Contains(out, "Choose the active model "+tag) {
				t.Fatal(out)
			}
			m.slashMatches = []*commands.Command{{Name: "commit-push", Description: strings.Repeat("提交全部改动并推送到远程仓库", 10) + " " + tag}}
			out := plainTerminalText(m.renderSlashMenu(8))
			checkFrame(t, out, 80, 2)
			if !strings.Contains(out, "…") || !strings.HasSuffix(strings.TrimSpace(out), tag) {
				t.Fatal(out)
			}
		})
	}
	t.Run("ghost text", func(t *testing.T) {
		m := newChatModel(t)
		m.editor.SetValue("/he")
		m.editor.col = 1
		m.slashMatches = []*commands.Command{{Name: "help"}}
		if out := m.renderComposer(10); strings.Contains(out, "lp") {
			t.Fatal(out)
		}
		m.editor.SetValue("abc")
		m.editor.col = 1
		out := m.renderComposer(10)
		if !strings.Contains(plainTerminalText(out), "abc") || strings.Contains(out, "\x1b[7m") {
			t.Fatal(out)
		}
	})
	for _, at := range []bool{false, true} {
		t.Run(fmt.Sprintf("wide text at=%t", at), func(t *testing.T) {
			m := newChatModel(t)
			m.width = 18
			name := strings.Repeat("很长的文件路径/", 8)
			if at {
				m.editor.SetValue("@")
				m.atMenuOpen = true
				m.atMatches = []string{name}
			} else {
				m.editor.SetValue("/")
				m.slashMenuOpen = true
				m.slashMatches = []*commands.Command{{Name: name}}
			}
			out := m.renderComposer(10)
			checkFrame(t, out, 18, 5)
			if lineCount(out) != 5 || !strings.Contains(out, "…") {
				t.Fatal(out)
			}
		})
	}
	t.Run("short terminal", func(t *testing.T) {
		m := newChatModel(t)
		m.height = 11
		m.editor.SetValue("/")
		m.slashMenuOpen = true
		for i := range 16 {
			m.slashMatches = append(m.slashMatches, &commands.Command{Name: fmt.Sprintf("command-%02d", i)})
		}
		for range 5 {
			m = composerKeys(t, m, tea.KeyDown)
		}
		_, _, dock := m.terminalBudgets()
		out := m.renderComposer(dock)
		checkFrame(t, out, m.width, dock)
		if strings.Contains(out, "command-08") || !strings.Contains(out, Icons.Arrow+" /command-05") {
			t.Fatal(out)
		}
		if m = composerKeys(t, m, tea.KeyTab); m.editor.Value() != "/command-05 " {
			t.Fatal(m.editor)
		}
	})
	t.Run("file token at caret", func(t *testing.T) {
		m := newChatModel(t)
		m.width = 30
		m.editor.SetValue("check @one suffix")
		m.editor.col = 9
		m.atMenuOpen = true
		m.atMatches = []string{"one.ts", "two.ts"}
		m.fileCache = m.atMatches
		m.fileCacheCwd = m.getWorkDir()
		m.fileCacheTime = time.Now()
		row := strings.Split(m.renderAtMenu(3), "\n")[1]
		if visibleWidth(row) != 30 || !strings.HasPrefix(plainTerminalText(row), " "+Icons.Arrow+" @one.ts") {
			t.Fatal(row)
		}
		dismissed := composerKeys(t, m, tea.KeyEsc)
		if dismissed.atMenuOpen || !reflect.DeepEqual(dismissed.editor.snapshot(), m.editor.snapshot()) {
			t.Fatal(dismissed.editor)
		}
		dismissed = composerKeys(t, dismissed, tea.KeyEnter)
		if len(dismissed.pendingMessages) != 1 || dismissed.pendingMessages[0].text != "check @one suffix" {
			t.Fatal(dismissed.pendingMessages)
		}
		m = composerKeys(t, m, tea.KeyEnter)
		if m.editor.Value() != "check @one.ts suffix" || m.editor.col != 14 || len(m.pendingMessages) != 0 {
			t.Fatal(m.editor)
		}
	})
}

func TestComposerDraft(t *testing.T) {
	for _, prefix := range []string{"!", "!!"} {
		t.Run(prefix, func(t *testing.T) {
			m := newChatModel(t)
			m.editor.SetValue(prefix + " echo @one")
			m.updateAtMenu()
			if m.atMenuOpen {
				t.Fatal("file completion in bash")
			}
			m.editor.SetValue(prefix)
			m = composerKeys(t, m, tea.KeyEnter)
			if m.editor.Value() != prefix || m.editor.col != len(prefix) {
				t.Fatal(m.editor)
			}
		})
	}
	t.Run("rejected command", func(t *testing.T) {
		m := newChatModel(t)
		m.editor.SetValue("!! ")
		m.editor.paste(strings.Repeat("echo line\n", 12), false)
		before := m.editor.snapshot()
		m.userBash = &userBashRun{}
		m = composerKeys(t, m, tea.KeyEnter)
		if !reflect.DeepEqual(before, m.editor.snapshot()) {
			t.Fatal(m.editor)
		}
	})
	t.Run("home end and grapheme deletion", func(t *testing.T) {
		m := newChatModel(t)
		m.editor.SetValue("中👩🏾‍💻é")
		m = composerKeys(t, m, tea.KeyHome)
		if m.editor.col != 0 {
			t.Fatal(m.editor)
		}
		m = composerKeys(t, m, tea.KeyEnd)
		if m.editor.col != len([]rune("中👩🏾‍💻é")) || m.editor.Value() != "中👩🏾‍💻é" {
			t.Fatal(m.editor)
		}
		m = composerKeys(t, m, tea.KeyLeft, tea.KeyBackspace)
		if m.editor.Value() != "中é" || m.editor.col != 1 {
			t.Fatal(m.editor)
		}
		m = composerKeys(t, m, tea.KeyDelete)
		if m.editor.Value() != "中" {
			t.Fatal(m.editor)
		}
	})
	for _, paste := range []bool{true, false} {
		t.Run(fmt.Sprintf("normalize bracketed=%t", paste), func(t *testing.T) {
			m := newChatModel(t)
			next, _ := m.handleComposerKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a\r\nb\rc"), Paste: paste})
			m = asModel(t, next)
			if m.editor.Value() != "a\nb\nc" || len(m.pendingMessages) != 0 {
				t.Fatal(m.editor)
			}
		})
	}
	for _, draft := range []string{"draft", " ", "first\nsecond", "\n"} {
		t.Run("no recall "+draft, func(t *testing.T) {
			m := newChatModel(t)
			m.editor.SetValue(draft)
			m.pendingMessages = []queuedMessage{{text: "queued"}}
			m = composerKeys(t, m, tea.KeyUp)
			if m.editor.Value() != draft || len(m.pendingMessages) != 1 {
				t.Fatal(m.editor)
			}
		})
	}
	for _, draft := range []string{"/help", "@one", "edit\nthis"} {
		t.Run("recall "+draft, func(t *testing.T) {
			m := newChatModel(t)
			m.pendingMessages = []queuedMessage{{text: draft}}
			m.editor.paste(strings.Repeat("x", 1001), false)
			m.editor.SetValue("")
			m.pasteImage()
			generation := m.pasteGeneration
			m = composerKeys(t, m, tea.KeyUp, tea.KeyUp)
			m.handleClipboard(clipboardImageMsg{generation: generation, result: images.SaveClipboardImageResult{OK: true, Value: "ignored"}})
			if m.editor.Value() != draft || len(m.pendingMessages) != 0 || m.editor.pastes != nil || m.pastingImage || m.atMenuOpen || m.slashMenuOpen {
				t.Fatal(m.editor)
			}
			m.editor.InsertString("!")
			m = composerKeys(t, m, tea.KeyEnter)
			if len(m.pendingMessages) != 1 || strings.Count(m.pendingMessages[0].text, "!") != 1 {
				t.Fatal(m.pendingMessages)
			}
		})
	}
	t.Run("paste history round trip", func(t *testing.T) {
		m := newChatModel(t)
		m.historyEntries = []string{"[paste #1 +124 lines]"}
		text := strings.Repeat("雪\n", 123) + "end"
		m.editor.paste(text, false)
		if m.editor.Value() != "[paste #1 +124 lines]" {
			t.Fatal(m.editor)
		}
		m = composerKeys(t, m, tea.KeyUp)
		if m.editor.pastes != nil || m.historyIndex != 1 {
			t.Fatal(m.editor)
		}
		m = composerKeys(t, m, tea.KeyDown)
		m.editor.paste(strings.Repeat("x", 1001), false)
		if !strings.HasSuffix(m.editor.Value(), "[paste #2 1001 chars]") {
			t.Fatal(m.editor)
		}
		m = composerKeys(t, m, tea.KeyLeft, tea.KeyDelete, tea.KeyEnter)
		if len(m.pendingMessages) != 1 || m.pendingMessages[0].text != text || m.editor.pastes != nil {
			t.Fatal(m.editor)
		}
	})
	t.Run("one pass", func(t *testing.T) {
		m := newChatModel(t)
		first := strings.Repeat("a", 1001)
		second := "[paste #1 1001 chars]" + strings.Repeat("b", 1001)
		m.editor.paste(first, false)
		m.editor.paste(second, false)
		m = composerKeys(t, m, tea.KeyEnter)
		if len(m.pendingMessages) != 1 || m.pendingMessages[0].text != first+second {
			t.Fatal(m.pendingMessages)
		}
	})
	t.Run("clipboard", func(t *testing.T) {
		m := newChatModel(t)
		m.editor.SetValue("look")
		cwd := t.TempDir()
		m.pasteImage()
		generation := m.pasteGeneration
		m = composerKeys(t, m, tea.KeyEnter)
		if len(m.pendingMessages) != 0 {
			t.Fatal(m.pendingMessages)
		}
		msg := clipboardImageMsg{generation: generation, cwd: cwd, result: images.SaveClipboardImageResult{OK: true, Value: filepath.Join(cwd, "file name.png")}}
		m.handleClipboard(msg)
		if m.editor.Value() != "look [Image #1] " {
			t.Fatal(m.editor)
		}
		m = composerKeys(t, m, tea.KeyEnter)
		if len(m.pendingMessages) != 1 || m.pendingMessages[0].text != "look '@file name.png'" {
			t.Fatal(m.pendingMessages)
		}
		m.pasteImage()
		msg.generation = m.pasteGeneration
		m.clearDraft()
		m.handleClipboard(msg)
		if m.editor.Value() != "" || m.pastingImage {
			t.Fatal(m.editor)
		}
	})
}
