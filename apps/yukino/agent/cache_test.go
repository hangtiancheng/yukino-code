package agent

import (
	"context"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func persistTestInput(t *testing.T, ag *Agent) {
	t.Helper()
	if err := session.SaveMessage(ag.WorkDir, ag.SessionID, session.Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
}

func TestForegroundLeaseDuringStream(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	target := session.StorageTarget{Cwd: t.TempDir(), SessionID: "foreground"}
	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{func([]conversation.Message) []llm.StreamEvent {
		leases, err := session.InspectRunLeases(target)
		if err != nil || len(leases) != 1 || leases[0].Kind != "foreground" {
			t.Errorf("leases during stream: %v, %v", leases, err)
		}
		return []llm.StreamEvent{llm.TextDelta{Text: "ok"}, llm.StreamEnd{StopReason: "end_turn"}}
	}}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	ag.WorkDir = target.Cwd
	ag.SetSessionID(target.SessionID)
	persistTestInput(t, ag)
	if text, events := runConversationRound(ag, conversation.NewManager(), "hello"); text != "ok" {
		t.Fatal(events)
	}
	if err := session.AssertNoRunLeases(target); err != nil {
		t.Fatal(err)
	}
}

func TestEnableCacheWarmingIntegration(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	registry := tools.NewRegistry()
	client := &mockClient{responses: [][]llm.StreamEvent{{
		llm.TextDelta{Text: "hi"},
		llm.StreamEnd{StopReason: "end_turn", Usage: llm.UsageInfo{InputTokens: 100, OutputTokens: 10, CacheReadTokens: 50}},
	}}}
	ag := New(client, registry, "anthropic")
	ag.SessionID = "s1"
	ag.WorkDir = t.TempDir()
	persistTestInput(t, ag)
	input, output, cacheRead, cacheWrite := 3.0, 15.0, 0.3, 3.75
	minTokens := 0
	provider := &config.ProviderConfig{
		Name: "test", Protocol: "anthropic", BaseURL: "https://api.anthropic.com", Model: "claude",
		Price: &config.ProviderPrice{
			Currency: "USD", Source: "test", EffectiveAt: "2025-01-01T00:00:00Z",
			TokenRates: config.TokenRates{Input: &input, Output: &output, CacheRead: &cacheRead, CacheWrite: &cacheWrite},
		},
		Cache: &config.ProviderCache{Mode: "short", Capabilities: &config.CacheCapabilities{
			Verified: true, Mapping: "anthropic_ephemeral", Replayable: true,
			Short: &config.CacheWindow{TTLSeconds: 300, MinTokens: &minTokens},
		}},
		Warming: &config.ProviderWarming{Mode: "idle", ReuseProbability: 1, FrequencyMS: 60_000, MaxIdleMS: 300_000},
	}
	ag.EnableCacheWarming(provider, "sys")
	if ag.Cache == nil || !llm.IsTrackedRequestClient(ag.Client) {
		t.Fatal("EnableCacheWarming must wrap the client")
	}
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	events := collectEvents(ag.Run(context.Background(), conv))
	var loop *LoopComplete
	for i := range events {
		if lc, ok := events[i].(LoopComplete); ok {
			loop = &lc
		}
	}
	if loop == nil || loop.StopReason != "end_turn" {
		t.Fatalf("run did not complete: %+v", events)
	}
	status := ag.GetCacheStatus()
	if status.SessionID != "s1" || status.Request == nil || status.Request.Usage == nil {
		t.Fatalf("bad runtime status: %+v", status)
	}
	if status.Request.Usage.InputTokens != 100 || !status.Request.UsageComplete {
		t.Fatalf("bad request usage: %+v", status.Request.Usage)
	}
	if status.Cache.WarmingMode != "idle" || status.Cache.Policy.Mode != "short" {
		t.Fatalf("bad cache status: %+v", status.Cache)
	}
}

func TestGetCacheStatusWithoutController(t *testing.T) {
	ag := New(&mockClient{}, tools.NewRegistry(), "anthropic")
	if status := ag.GetCacheStatus(); status.Request != nil {
		t.Fatal("expected empty status without a controller")
	}
}
