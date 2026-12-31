package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestTerminalRuntimeRestoration(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	t.Chdir(t.TempDir())
	provider := config.ProviderConfig{Name: "local", Protocol: "openai-compat", Model: "saved", BaseURL: "https://example.invalid/v1", APIKey: "fixture"}
	start := func(p config.ProviderConfig, policy tools.ToolPolicy) *Model {
		m := New([]config.ProviderConfig{p}, nil, nil, nil, 0, "", false)
		m.Invocation.Policy = policy
		m.Invocation.Replacement = new("custom")
		m.Invocation.Append = new("append")
		m.selectedProvider = &m.providers[0]
		m.activateInitialProvider(m.selectedProvider)
		t.Cleanup(func() {
			if err := m.Dispose(); err != nil {
				t.Error(err)
			}
		})
		if m.ag == nil || m.systemPrompt != "custom\n\nappend" {
			t.Fatal(m.activityError, m.systemPrompt)
		}
		return &m
	}
	src := start(provider, tools.ToolPolicy{Allow: map[string]bool{"ReadFile": true}})
	if err := src.saveRuntimeState(); err != nil {
		t.Fatal(err)
	}
	if err := src.saveRuntimeState(); err != nil {
		t.Fatal(err)
	}
	if saved, err := session.LoadSession(src.getWorkDir(), src.sessionID); err != nil || len(saved) != 1 || len(saved[0].State.Tools) != 1 {
		t.Fatal(saved, err)
	}
	for _, explicit := range []bool{false, true} {
		p := provider.WithModel("current")
		var policy tools.ToolPolicy
		if explicit {
			policy.Allow = map[string]bool{"Grep": true}
		}
		cur := start(p, policy)
		cur.Invocation.ExplicitProvider = explicit
		cur.StartupResume = src.sessionID
		beforeSize, _ := cur.Update(nil)
		pending := asModel(t, beforeSize)
		if pending.StartupResume != src.sessionID || pending.Invocation.ExplicitProvider != explicit {
			t.Fatal("startup resume consumed before the terminal dimensions were known")
		}
		next, _ := pending.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		got := asModel(t, next)
		if got.StartupResume != nil || got.Invocation.ExplicitProvider {
			t.Fatal("startup options were not consumed")
		}
		if got.sessionID != src.sessionID || (got.selectedProvider.Model == "current") != explicit || (got.registry.Get("Grep") != nil) != explicit || (got.registry.Get("ReadFile") != nil) == explicit || got.registry.Get("Bash") != nil {
			t.Fatal(got.selectedProvider.Model, got.activityError, got.registry.ListTools())
		}
	}
	provider.BaseURL = "https://different.invalid"
	cur := start(provider, tools.ToolPolicy{})
	next, _ := cur.doResumeSession(cur.getWorkDir(), src.sessionID)
	if got := asModel(t, next); got.sessionID != cur.sessionID || got.registry.Get("Bash") == nil {
		t.Fatal("failed restore changed runtime")
	}
}

func TestProviderChangeAndIdleNotifications(t *testing.T) {
	m := settingsModel(t)
	m.conversation.AddUserMessage("one")
	m.conversation.AddAssistantMessage("two")
	if got := (commandSkillForkHost{Model: m}).SnapshotParentMessages(1); got != "[assistant] two" || m.SnapshotParentMessages(1) != "[assistant] two" {
		t.Fatal(got)
	}
	if cmd := m.wakeNotifications(); cmd != nil || m.streaming {
		t.Fatal("idle session woke up")
	}
	m.providerDialog = true
	provider := config.ProviderConfig{Name: "local", Protocol: "openai-compat", Model: "saved", BaseURL: "https://local.invalid/v1", APIKey: "fixture"}
	m.providers = []config.ProviderConfig{provider}
	next, cmd := m.startProviderChange(provider, false)
	m = asModel(t, next)
	if !m.providerSwitching || m.providerDialog || m.wakeNotifications() != nil {
		t.Fatal("invalid transition")
	}
	batch := cmd().(tea.BatchMsg)
	change := batch[len(batch)-1]().(providerChangeDoneMsg)
	if change.err != nil {
		t.Fatal(change.err)
	}
	next, _ = m.finishProviderChange(change)
	m = asModel(t, next)
	if m.providerSwitching || m.selectedProvider.Model != "saved" || m.client != change.client || m.ag.Cache == nil || m.ag.Client != m.ag.Cache.Client || m.lastState == nil || m.lastState.Provider.Model != "saved" {
		t.Fatal(m.activityError, m.selectedProvider, m.lastState)
	}
	if m.ag.Cache != nil {
		m.ag.Cache.Dispose()
	}
}
