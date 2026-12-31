package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
)

func loginModel(t *testing.T, field string) Model {
	t.Helper()
	p := &config.ProviderConfig{Name: "Anthropic", Protocol: "anthropic", Model: "deepseek-flash", BaseURL: "https://example.org/anthropic", APIKey: "sk-secret-value", Thinking: "high", ContextWindow: 1000000, MaxOutputTokens: 128000}
	m := Model{selectedProvider: p, width: 100, height: 30, lifeCtx: t.Context()}
	opened, _ := m.openLoginDialog()
	m = opened.(Model)
	for _, name := range loginFieldKeys {
		if name == field {
			return m
		}
		m.loginMoveField(1)
	}
	t.Fatalf("unknown field %q", field)
	return m
}

func loginKey(m *Model, key tea.KeyType) {
	next, _ := m.handleLoginDialog(tea.KeyMsg{Type: key})
	*m = next.(Model)
}
func loginPaste(m *Model, text string) {
	next, _ := m.handleLoginDialog(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(text)})
	*m = next.(Model)
}
func completeLogin(m *Model, ids ...string) {
	msg := loginDiscoveryDoneMsg{gen: m.loginDiscoveryGen}
	for _, id := range ids {
		msg.models = append(msg.models, llm.DiscoveredModel{ID: id})
	}
	m.handleLoginDiscoveryDone(msg)
}

func TestLoginFieldLayout(t *testing.T) {
	for width := 1; width <= 4; width++ {
		w := cursorWindow("abcdefgh", 4, width)
		value := w.before + w.current + w.after
		if w.leadingEllipsis {
			value = "…" + value
		}
		if w.trailingEllipsis {
			value += "…"
		}
		if visibleWidth(value) > width || width == 3 && value != "…e…" {
			t.Fatal(width, value)
		}
	}
	m := loginModel(t, "name")
	m.width = 24
	m.loginUpdateText("abcdefghijklmnopqrstuvwxyz", 12)
	if !strings.Contains(stripANSI(m.renderLoginFrame(28)), "…") {
		t.Fatal(m.renderLoginFrame(28))
	}
	for _, w := range []int{32, 48, 100} {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			m := loginModel(t, "name")
			m.width = w
			for range loginFieldKeys {
				view := stripANSI(m.renderLoginFrame(28))
				for _, line := range strings.Split(view, "\n") {
					if visibleWidth(line) > w {
						t.Fatalf("overflow %q", line)
					}
				}
				for _, want := range []string{"Provider login", "type/paste any ID", "Ctrl+B/F", "1000000", "128000", "high"} {
					if !strings.Contains(view, want) || strings.Contains(view, "sk-secret-value") {
						t.Fatalf("missing %s or leaked key\n%s", want, view)
					}
				}
				loginKey(&m, tea.KeyTab)
			}
			completeLogin(&m, "a", "b")
			view := stripANSI(m.renderLoginFrame(28))
			if !strings.Contains(view, "2 models available") || !strings.Contains(view, "Ctrl+U") {
				t.Fatal(view)
			}
		})
	}
}

func TestLoginCycleAtEdges(t *testing.T) {
	for _, tc := range []struct {
		key  tea.KeyType
		want []string
	}{
		{tea.KeyLeft, []string{"model-b", "model-a", "model-b"}},
		{tea.KeyRight, []string{"model-a", "model-b", "model-a"}},
	} {
		m := loginModel(t, "model")
		completeLogin(&m, "model-a", "model-b")
		if tc.key == tea.KeyLeft {
			loginKey(&m, tea.KeyHome)
		}
		for _, want := range tc.want {
			loginKey(&m, tc.key)
			if m.loginForm.model != want {
				t.Fatal(m.loginForm.model, want)
			}
		}
	}
	m := loginModel(t, "model")
	completeLogin(&m, "deepseek-flash", "deepseek-pro")
	loginKey(&m, tea.KeyLeft)
	loginPaste(&m, "X")
	loginKey(&m, tea.KeyRight)
	loginPaste(&m, "-custom")
	if m.loginForm.model != "deepseek-flasXh-custom" {
		t.Fatal(m.loginForm.model)
	}
}

func TestLoginManualInput(t *testing.T) {
	for _, status := range []string{"ready", "empty", "error", "loading"} {
		t.Run(status, func(t *testing.T) {
			m := loginModel(t, "model")
			switch status {
			case "ready":
				completeLogin(&m, "model-a")
			case "empty":
				completeLogin(&m)
			case "error":
				m.handleLoginDiscoveryDone(loginDiscoveryDoneMsg{gen: m.loginDiscoveryGen, err: errors.New("offline")})
			case "loading":
				m.handleLoginDiscoveryTick(loginDiscoveryTickMsg{m.loginDiscoveryGen})
			}
			if m.loginDiscovery.status != status {
				t.Fatal(m.loginDiscovery.status)
			}
			loginKey(&m, tea.KeyCtrlU)
			loginPaste(&m, "custom")
			loginKey(&m, tea.KeyCtrlB)
			loginPaste(&m, "X")
			loginKey(&m, tea.KeyCtrlF)
			loginPaste(&m, "-manual")
			p, err := config.ParseProviderLogin(m.loginInput())
			if err != nil || p.Model != "custoXm-manual" || p.APIKey != m.loginInitial.APIKey {
				t.Fatal(p.Model, err)
			}
			loginKey(&m, tea.KeyEsc)
			if m.loginDialog || m.loginDiscoveryCancel != nil {
				t.Fatal("dialog not closed")
			}
		})
	}
}

func TestLoginDiscoveryLifecycle(t *testing.T) {
	for _, started := range []bool{false, true} {
		for _, edit := range []string{"untouched", "edited", "cleared"} {
			t.Run(fmt.Sprint(started, "/", edit), func(t *testing.T) {
				m := loginModel(t, "model")
				m.loginForm.model = ""
				m.loginFieldCursor = 0
				tick := loginDiscoveryTickMsg{m.loginDiscoveryGen}
				if started {
					m.handleLoginDiscoveryTick(tick)
				}
				if edit != "untouched" {
					loginPaste(&m, "custom")
				}
				if edit == "cleared" {
					loginKey(&m, tea.KeyCtrlU)
				}
				if !started {
					m.handleLoginDiscoveryTick(tick)
				}
				completeLogin(&m, "model-a")
				loginPaste(&m, "-x")
				if want := map[string]string{"untouched": "model-a-x", "edited": "custom-x", "cleared": "-x"}[edit]; m.loginForm.model != want {
					t.Fatal(m.loginForm.model, want)
				}
				if m.loginRefreshDiscovery() != nil {
					t.Fatal("refetched completed connection")
				}
			})
		}
		m := loginModel(t, "model")
		gen := m.loginDiscoveryGen
		if started {
			m.handleLoginDiscoveryTick(loginDiscoveryTickMsg{gen})
		}
		loginKey(&m, tea.KeyEsc)
		if _, cmd := m.handleLoginDiscoveryTick(loginDiscoveryTickMsg{gen}); cmd != nil || m.loginDiscoveryCancel != nil {
			t.Fatal("scheduled after close")
		}
	}
	m := loginModel(t, "model")
	m.loginForm.model = ""
	old := m.loginDiscoveryGen
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m.loginDiscoveryCancel = cancel
	m.loginMoveField(-2)
	if ctx.Err() == nil {
		t.Fatal("old discovery still running")
	}
	m.loginUpdateText("file:///tmp/models", 0)
	if m.loginMoveField(2) != nil {
		t.Fatal("invalid URL scheduled")
	}
	m.loginMoveField(-2)
	m.loginUpdateText("https://new.example/v1", 0)
	if m.loginMoveField(1) != nil || m.loginMoveField(1) == nil {
		t.Fatal("must debounce while editing credentials")
	}
	completeLogin(&m, "fresh")
	m.handleLoginDiscoveryDone(loginDiscoveryDoneMsg{gen: old, models: []llm.DiscoveredModel{{ID: "stale"}}})
	if m.loginForm.model != "fresh" || m.loginDiscovery.models[0].ID != "fresh" {
		t.Fatal(m.loginDiscovery)
	}
	m.loginMoveField(-1)
	m.loginUpdateText("another-key", 0)
	if m.loginDiscovery.status != "idle" || m.loginMoveField(1) == nil {
		t.Fatal("key change did not reset discovery")
	}
	m.handleLoginDiscoveryDone(loginDiscoveryDoneMsg{gen: m.loginDiscoveryGen, err: errors.New("unavailable")})
	m.loginMoveField(-1)
	loginPaste(&m, "-updated")
	if m.loginDiscovery.status != "idle" {
		t.Fatal("stale discovery error")
	}
	m.loginMoveField(-2)
	completeLogin(&m, "old")
	loginKey(&m, tea.KeyRight)
	if m.loginDiscovery.status != "idle" || m.loginForm.protocol != "openai" || m.loginForm.thinking != "high" {
		t.Fatal("protocol change")
	}
}

func TestLoginValidationAndCapabilities(t *testing.T) {
	m := loginModel(t, "name")
	loginKey(&m, tea.KeyCtrlU)
	loginPaste(&m, "provider name with spaces")
	p, err := config.ParseProviderLogin(m.loginInput())
	if err != nil || p.Name != "provider name with spaces" {
		t.Fatal(err)
	}
	m.loginForm.contextWindow = "-3"
	m.loginForm.model = ""
	loginKey(&m, tea.KeyEnter)
	if m.loginFieldErrors["context_window"] == "" || m.loginFieldErrors["model"] == "" {
		t.Fatal(m.loginFieldErrors)
	}
	m = loginModel(t, "thinking")
	m.loginInitial.Reasoning = new(false)
	m.loginInitial.ThinkingMode = "adaptive"
	m.loginForm.thinking = "off"
	loginKey(&m, tea.KeyRight)
	p, err = config.ParseProviderLogin(m.loginInput())
	if err != nil || p.Thinking != "off" || p.Reasoning == nil || *p.Reasoning || p.ThinkingMode != "adaptive" {
		t.Fatal(err)
	}
}

func TestLoginProtocolAndThinking(t *testing.T) {
	m := loginModel(t, "name")
	loginKey(&m, tea.KeyTab)
	loginKey(&m, tea.KeyRight)
	for range 4 {
		loginKey(&m, tea.KeyTab)
	}
	for _, want := range []string{"xhigh", "max", "off"} {
		loginKey(&m, tea.KeyRight)
		p, err := config.ParseProviderLogin(m.loginInput())
		if err != nil || p.Protocol != "openai" || p.Thinking != want {
			t.Fatal(p.Protocol, p.Thinking, want, err)
		}
	}
}
