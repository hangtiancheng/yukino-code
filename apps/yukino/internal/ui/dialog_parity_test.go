package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestStartupTrustKeysAndResize(t *testing.T) {
	q := tools.Question{Text: "Trust project resources?\n/work/项目\nconfig: 1", Options: []tools.QuestionOption{{Label: "once", Description: "Use project resources for this run"}, {Label: "persistent", Description: "Trust these resources until they change"}, {Label: "deny", Description: "Skip project resources"}}}
	for _, test := range []struct {
		keys      []tea.KeyMsg
		want      string
		interrupt bool
	}{
		{[]tea.KeyMsg{{Type: tea.KeyEnter}}, "once", false},
		{[]tea.KeyMsg{{Type: tea.KeyDown}, {Type: tea.KeyEnter}}, "persistent", false},
		{[]tea.KeyMsg{{Type: tea.KeyUp}, {Type: tea.KeyEnter}}, "deny", false},
		{[]tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune("2")}}, "persistent", false},
		{[]tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune("2"), Paste: true}, {Type: tea.KeyRunes, Runes: []rune("1deny")}, escKey}, "", false},
		{[]tea.KeyMsg{{Type: tea.KeyCtrlC}}, "", true},
	} {
		ch := make(chan tools.QuestionResponse, 1)
		startup := startupQuestion{dialog: Model{selectorScrolls: map[string]int{}}}
		startup.dialog.enqueueAsk(tools.AskUserRequest{ResponseCh: ch, Questions: []tools.Question{q}})
		var current tea.Model = startup
		for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 28, Height: 19}, {Width: 12, Height: 7}, {Width: 80, Height: 24}} {
			current, _ = current.Update(size)
			view := current.View()
			if strings.Contains(view, "Answer questions") || strings.Contains(view, "Q1") {
				t.Fatal(view)
			}
			lines := strings.Split(view, "\n")
			if len(lines) >= size.Height {
				t.Fatal(view)
			}
			for _, line := range lines {
				if visibleWidth(line) > size.Width {
					t.Fatalf("%d: %q", size.Width, line)
				}
			}
			if size.Width == 80 && !strings.Contains(ansi.Strip(view), "/work/项目") {
				t.Fatal(view)
			}
		}
		for i, key := range test.keys {
			var cmd tea.Cmd
			current, cmd = current.Update(key)
			if (cmd != nil) != (i == len(test.keys)-1) {
				t.Fatal(key)
			}
		}
		if current.View() != "" || current.(startupQuestion).interrupted != test.interrupt || len(ch) != 1 {
			t.Fatal(test)
		}
		if got := (<-ch).Answers[q.Text]; got != test.want {
			t.Fatal(test, got)
		}
	}
}

func TestAskReviewInvalidAndRevisedAnswers(t *testing.T) {
	m := newChatModel(t)
	ch := make(chan tools.QuestionResponse, 1)
	opts := []tools.QuestionOption{{Label: "a"}, {Label: "b"}}
	m.enqueueAsk(tools.AskUserRequest{ResponseCh: ch, Questions: []tools.Question{{Text: "first", MultiSelect: true, Options: opts}, {Text: "second", Options: opts, AllowCustomAnswer: true}}})
	press := func(typ tea.KeyType, runes ...rune) {
		next, _ := m.handleAskUserDialog(tea.KeyMsg{Type: typ, Runes: runes})
		m = asModel(t, next)
	}
	expect := func(text string) {
		t.Helper()
		if view := ansi.Strip(m.renderAskUserDialog()); !strings.Contains(view, text) {
			t.Fatalf("missing %q in %s", text, view)
		}
	}
	press(tea.KeyEnter)
	expect("Choose at least one option.")
	press(tea.KeyTab)
	press(tea.KeyTab)
	expect("Answer remaining questions")
	press(tea.KeyEnter)
	press(tea.KeySpace)
	press(tea.KeyEnter)
	press(tea.KeyUp)
	press(tea.KeyEnter)
	press(tea.KeyEnter)
	expect("Enter a custom answer.")
	press(tea.KeyEsc)
	press(tea.KeyRunes, '2')
	expect("Submit answers")
	press(tea.KeyLeft)
	press(tea.KeyShiftTab)
	press(tea.KeyRunes, '2')
	press(tea.KeyTab)
	press(tea.KeyTab)
	expect("Answer remaining questions")
	press(tea.KeyEnter)
	press(tea.KeyEnter)
	press(tea.KeyTab)
	press(tea.KeyEnter)
	if len(ch) != 1 {
		t.Fatal(m.renderAskUserDialog())
	}
	answers := (<-ch).Answers
	if answers["first"] != "a, b" || answers["second"] != "b" {
		t.Fatal(answers)
	}
}

func settingsModel(t *testing.T) Model {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())
	t.Cleanup(func() { _ = storage.CloseDatabase() })
	m := newChatModel(t)
	m.ConfigureRuntime(&config.AppConfig{RuntimePreferences: config.DefaultRuntimePreferences()}, ProjectResources{})
	m.ag = agent.New(nil, m.registry, "anthropic")
	t.Cleanup(func() { _ = m.Dispose() })
	return m
}

func TestSettingsAllRowsAndPersistence(t *testing.T) {
	original := GetThemeMode()
	defer SetThemeMode(original)
	m := settingsModel(t)
	next, _ := m.executeCommand("/settings", nil)
	m = asModel(t, next)
	if !m.modalActive() || !strings.Contains(m.renderActiveDialog(), "Session override") {
		t.Fatal(m.renderActiveDialog())
	}
	press := func(typ tea.KeyType, input string) {
		next, _ := m.Update(tea.KeyMsg{Type: typ, Runes: []rune(input)})
		m = asModel(t, next)
	}
	rows, _, total := m.settingsRows()
	if total != 14 {
		t.Fatal(rows)
	}
	for _, row := range rows[2:] {
		m.settings.focused = row.key
		before := m.preferences
		press(tea.KeyRight, "")
		if m.preferences == before || m.ag.Preferences() != m.preferences || m.settings.failure != "" {
			t.Fatal(row, m.settings.failure)
		}
		press(tea.KeyLeft, "")
		if m.preferences != before {
			t.Fatal(row, m.preferences)
		}
	}
	press(tea.KeyRunes, "no such row")
	if !strings.Contains(m.renderSettings(), "No matching settings") {
		t.Fatal(m.renderSettings())
	}
	press(tea.KeyCtrlU, "")
	press(tea.KeyDown, "")
	press(tea.KeyUp, "")
	press(tea.KeyRunes, "show thinking")
	press(tea.KeyEnter, "")
	if m.renderThinking("secret", 1, true) != "" || !config.LoadPreferences().Display.ShowThinking {
		t.Fatal("show thinking session scope")
	}
	press(tea.KeyCtrlU, "")
	press(tea.KeyCtrlS, "")
	press(tea.KeyRunes, "completion rows")
	press(tea.KeyEnter, "")
	if config.LoadPreferences().Display.AutocompleteMaxVisible != 12 || !config.LoadPreferences().Display.ShowThinking {
		t.Fatal(config.LoadPreferences())
	}
	press(tea.KeyEsc, "")
	if m.modalActive() {
		t.Fatal("Esc did not close settings")
	}
}

func TestReloadAsksForChangedProjectAndRemovesCommands(t *testing.T) {
	m := settingsModel(t)
	dir := filepath.Join(".yukino", "prompts")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "explain.md")
	workflows := filepath.Join(".yukino", "workflows")
	if err := os.MkdirAll(workflows, 0700); err != nil {
		t.Fatal(err)
	}
	for _, answer := range []string{"once", "deny"} {
		if err := os.WriteFile(filepath.Join(workflows, "example.js"), []byte("// "+answer), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("explain "+answer), 0600); err != nil {
			t.Fatal(err)
		}
		next, cmd := m.executeCommand("/reload", nil)
		m = asModel(t, next)
		done := make(chan tea.Msg, 1)
		go func() { done <- cmd() }()
		select {
		case q := <-m.askUserCh:
			text := q.Questions[0].Text
			if !strings.Contains(text, "prompts: 1") {
				t.Fatal(text)
			}
			q.ResponseCh <- tools.QuestionResponse{Answers: map[string]string{text: answer}}
		case msg := <-done:
			t.Fatalf("reload skipped trust: %+v", msg)
		case <-time.After(5 * time.Second):
			t.Fatal("reload did not ask")
		}
		next, cmd = m.Update(<-done)
		m = asModel(t, next)
		if cmd != nil {
			next, _ = m.Update(cmd())
			m = asModel(t, next)
		}
		if (m.authorized != nil) != (answer == "once") || m.cmdRegistry.Has("explain") != (answer == "once") || m.commandBusy {
			t.Fatal(answer, m.chatMessages)
		}
	}
	ctx, cancel := context.WithCancel(m.lifeCtx)
	cancel()
	if _, err := m.askChoice(ctx, "login", []string{"ok"}, true); err == nil {
		t.Fatal("cancelled OAuth accepted")
	}
}

func TestImmediateRetryAndDisplayOverrides(t *testing.T) {
	m := settingsModel(t)
	m.streaming = true
	m.steeringAgent = agent.New(nil, m.registry, "anthropic")
	for _, command := range []string{"/retry off", "/retry abort"} {
		next, _ := m.submitInput(command)
		m = asModel(t, next)
	}
	if m.steeringAgent.Preferences().AutoRetry || len(m.pendingMessages) > 0 || m.chatMessages[len(m.chatMessages)-1].content != "Automatic retry: off · no retry pending" {
		t.Fatal(m.chatMessages)
	}
	m.streaming = false
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = asModel(t, next)
	if !m.ag.Preferences().Display.ExpandedTools {
		t.Fatal("missing display toggle")
	}
	reloaded := config.DefaultRuntimePreferences()
	reloaded.AutoRetry = true
	reloaded.Display.EditorPadding = 3
	for _, patch := range m.settingOverrides {
		reloaded = config.MergePreferences(reloaded, patch)
	}
	if reloaded.AutoRetry || !reloaded.Display.ExpandedTools || reloaded.Display.EditorPadding != 3 {
		t.Fatal(reloaded)
	}
}

func TestStreamBatchBoundariesAndPanelCache(t *testing.T) {
	original := GetThemeMode()
	defer SetThemeMode(original)
	ch := make(chan agent.AgentEvent, 130)
	m := Model{agentCh: ch, streaming: true, width: 80, height: 24}
	m.prepareOutput()
	m.flushScheduled = true
	for range 128 {
		ch <- agent.StreamText{Text: "雪"}
	}
	ch <- agent.UsageEvent{InputTokens: 5}
	ch <- agent.ThinkingText{Text: "thought"}
	close(ch)
	step := func() { t.Helper(); next, _ := m.handleAgentEvent(<-ch); m = asModel(t, next) }
	step()
	previous := m
	if len(ch) != 66 {
		t.Fatalf("consumed %d chunks", 130-len(ch))
	}
	step()
	if previous.streamBuf.value != strings.Repeat("雪", 64) || m.streamBuf.value != strings.Repeat("雪", 128) || m.totalInput != 0 {
		t.Fatal("incorrect delta batch")
	}
	step()
	step()
	if m.totalInput != 5 || m.thinkingBuf.value != "thought" {
		t.Fatal("lost an event at the text boundary")
	}
	for _, mode := range []ThemeMode{ThemeModeLight, ThemeModeDark} {
		SetThemeMode(mode)
		for _, cols := range []int{80, 35} {
			for _, value := range []string{"**bold**\n\npartial", "**bold**\n\npartial suffix", "different"} {
				cached := m.streamMarkdownCache.render(value, cols, 1)
				fresh := new(streamingPanel).render(value, cols, 1)
				if cached != fresh || cached != m.streamMarkdownCache.render(value, cols, 1) {
					t.Fatalf("stale panel for %s %d %q", mode, cols, value)
				}
			}
		}
	}
	m.commitOutput()
	if m.streamMarkdownCache != nil || m.streamBuf.value != "" || m.thinkingBuf.value != "" {
		t.Fatal("committed turn retained stream cache")
	}
}

func TestSettingsCustomConfig(t *testing.T) {
	m := settingsModel(t)
	m.configPath = filepath.Join(t.TempDir(), "custom.yaml")
	m.settings = &settingsDialog{focused: "auto_retry", persist: true}
	next, _ := m.handleSettings(tea.KeyMsg{Type: tea.KeyEnter})
	m = asModel(t, next)
	cfg, err := config.LoadConfig(m.configPath, config.LoadOptions{AllowEmptyProviders: true})
	if err != nil || m.settings.failure != "" || cfg.AutoRetry || !config.LoadPreferences().AutoRetry {
		t.Fatal(m.settings.failure, err, cfg)
	}
}

func TestMCPCommandEscapeAndQueueStatus(t *testing.T) {
	m := newChatModel(t)
	m.width = 130
	m.pendingMessages = []queuedMessage{{text: "queued input"}}
	m.ag = nil
	if status := ansi.Strip(m.renderUIStatus(10)); !strings.Contains(status, "Waiting for initialization: queued input") || !strings.Contains(status, "Input waits until initialization succeeds") {
		t.Fatal(status)
	}
	m.ag = agent.New(nil, m.registry, "anthropic")
	m.queuePaused = true
	m.streaming = true
	if status := ansi.Strip(m.renderUIStatus(10)); !strings.Contains(status, "Follow-up: queued input") {
		t.Fatal(status)
	}
	m.streaming = false
	next, cmd := m.runMCPCommand("status")
	m = asModel(t, next)
	if status := ansi.Strip(m.renderUIStatus(10)); !strings.Contains(status, "Queued: queued input") {
		t.Fatal(status)
	}
	if view := ansi.Strip(m.renderComposer(10)); !strings.Contains(view, "Managing MCP... (Esc to cancel)") {
		t.Fatal(view)
	}
	next, _ = m.Update(escKey)
	m = asModel(t, next)
	if m.mcpCommandCtx.Err() == nil || m.lifeCtx.Err() != nil {
		t.Fatal("Escape did not isolate command cancellation")
	}
	next, _ = m.Update(cmd())
	m = asModel(t, next)
	if m.commandBusy || m.cancelMCPCommand != nil || m.mcpCommandCtx != nil {
		t.Fatal("command state retained")
	}
}

func TestBufferedCompletionWaitsForChannelCleanup(t *testing.T) {
	m := newChatModel(t)
	ch := make(chan agent.AgentEvent, 1)
	m.streaming, m.agentCh = true, ch
	ch <- agent.LoopComplete{}
	next, cmd := m.Update(agentEventMsg{ch: ch, event: agent.StreamText{Text: "answer"}})
	m = asModel(t, next)
	if cmd == nil || m.streaming || m.settlingCh != ch || !m.settleWaiting || !m.foregroundBusy() {
		t.Fatal("dropped cleanup on batched completion")
	}
	close(ch)
	next, _ = m.Update(foregroundSettledMsg{ch: ch})
	if asModel(t, next).foregroundBusy() {
		t.Fatal("did not settle")
	}
}

func TestFailedInitializationPreservesDraftAndAllowsRetry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := newChatModel(t)
	m.width = 120
	if !strings.Contains(ansi.Strip(m.renderComposer(10)), "Initializing agent...") {
		t.Fatal(m.renderComposer(10))
	}
	queued, _ := m.submitInput("first")
	m = asModel(t, queued)
	m.hookConfigs = []config.HookConfig{{}}
	m.activateInitialProvider(m.selectedProvider)
	if !strings.Contains(ansi.Strip(m.renderComposer(10)), "Initialization failed · /mcp reload to retry") {
		t.Fatal(m.renderComposer(10))
	}
	status := ansi.Strip(m.renderUIStatus(10))
	if !strings.Contains(status, "Initialization failed: first") || !strings.Contains(status, "/mcp reload retries initialization") {
		t.Fatal(status)
	}
	m.editor.SetValue("second")
	declined, _ := m.submitInput("second")
	m = asModel(t, declined)
	if len(m.pendingMessages) != 1 || m.editor.Value() != "second" {
		t.Fatal(m.pendingMessages, m.editor.Value())
	}
	retry, cmd := m.submitInput("/mcp reload")
	m = asModel(t, retry)
	if cmd == nil || !m.commandBusy || m.editor.Value() != "" || len(m.pendingMessages) != 1 {
		t.Fatal("retry queued behind pending input")
	}
	m.cancelMCPCommand()
}
