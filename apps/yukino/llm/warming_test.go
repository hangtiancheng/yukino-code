package llm

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

type fakeResponse struct {
	events []StreamEvent
	err    error
	block  bool
}

type fakeRequest struct {
	ctx   context.Context
	conv  *conversation.Manager
	tools []map[string]any
}

type fakeClient struct {
	mu        sync.Mutex
	responses []fakeResponse
	requests  []fakeRequest
	thinking  string
	system    string
	warming   bool
	maxOutput int
}

func (f *fakeClient) Stream(ctx context.Context, conv *conversation.Manager, tools []map[string]any) (<-chan StreamEvent, <-chan error) {
	f.mu.Lock()
	f.requests = append(f.requests, fakeRequest{ctx: ctx, conv: conv, tools: tools})
	response := fakeResponse{}
	if len(f.responses) > 0 {
		response = f.responses[0]
		f.responses = f.responses[1:]
	}
	f.mu.Unlock()
	if response.block {
		events := make(chan StreamEvent)
		errs := make(chan error, 1)
		go func() {
			<-ctx.Done()
			close(events)
			close(errs)
		}()
		return events, errs
	}
	events := make(chan StreamEvent, len(response.events))
	errs := make(chan error, 1)
	for _, event := range response.events {
		events <- event
	}
	if response.err != nil {
		errs <- response.err
	}
	close(events)
	close(errs)
	return events, errs
}

func (f *fakeClient) SetSystemPrompt(prompt string) {
	f.mu.Lock()
	f.system = prompt
	f.mu.Unlock()
}

func (f *fakeClient) SetMaxOutputTokens(tokens int) {
	f.mu.Lock()
	f.maxOutput = tokens
	f.mu.Unlock()
}

func (f *fakeClient) SetThinkingLevel(level string) string {
	f.mu.Lock()
	f.thinking = level
	f.mu.Unlock()
	return level
}

func (f *fakeClient) GetThinkingLevel() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.thinking
}

func (f *fakeClient) GetSupportedThinkingLevels() []string { return []string{"off", "high"} }

func (f *fakeClient) Protocol() string { return "anthropic" }

func (f *fakeClient) SupportsCacheWarming() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.warming
}

func (f *fakeClient) recorded() []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeRequest(nil), f.requests...)
}

type fakeTimer struct {
	at        int64
	callback  func()
	cancelled bool
	fired     bool
}

type fakeClock struct {
	mu     sync.Mutex
	now    int64
	timers []*fakeTimer
}

func (c *fakeClock) Now() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Schedule(callback func(), delayMS int64) func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := &fakeTimer{at: c.now + max(0, delayMS), callback: callback}
	c.timers = append(c.timers, timer)
	return func() {
		c.mu.Lock()
		timer.cancelled = true
		c.mu.Unlock()
	}
}

func (c *fakeClock) advance(ms int64) {
	c.mu.Lock()
	c.now += ms
	var due []*fakeTimer
	for _, timer := range c.timers {
		if !timer.cancelled && !timer.fired && timer.at <= c.now {
			timer.fired = true
			due = append(due, timer)
		}
	}
	c.mu.Unlock()
	for _, timer := range due {
		timer.callback()
	}
}

func warmingTestProvider(mode string) *config.ProviderConfig {
	minTokens := 0
	return &config.ProviderConfig{
		Name: "test", Protocol: "anthropic", BaseURL: "https://api.anthropic.com", Model: "claude",
		Cache: &config.ProviderCache{Mode: "short", Capabilities: &config.CacheCapabilities{
			Verified: true, Mapping: "anthropic_ephemeral", Replayable: true,
			Short: &config.CacheWindow{TTLSeconds: 300, MinTokens: &minTokens},
		}},
		Warming: &config.ProviderWarming{Mode: mode, ReuseProbability: 1, FrequencyMS: 60_000, MaxIdleMS: 300_000},
		Price:   testPrice(),
	}
}

func warmingTestCandidate(now int64) WarmingCandidate {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	return WarmingCandidate{
		WarmingRequest: WarmingRequest{
			Conversation: conv,
			Tools:        []map[string]any{{"name": "Bash"}},
			SystemPrompt: "sys",
			Options:      ReplayOptions{CacheMode: "short", CacheScope: &CacheScope{Project: "p", Branch: "b"}},
		},
		Project: "p", Branch: "b", InputTokens: 1000,
		CachedAt: now - 1000, LastActivityAt: now, Price: testPrice(),
	}
}

func waitForWarmingState(t *testing.T, s *CacheWarmingScheduler, state string) WarmingStatus {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status := s.GetStatus()
		if status.State == state {
			return status
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for warming state %q, got %+v", state, s.GetStatus())
	return WarmingStatus{}
}

func waitForWarmRequests(t *testing.T, client *fakeClient, s *CacheWarmingScheduler, count int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		running := s.running
		s.mu.Unlock()
		if len(client.recorded()) >= count && running == nil {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d warming requests, got %d", count, len(client.recorded()))
}

func TestWarmingBenefit(t *testing.T) {
	usd := func(amount float64) PriceEstimate { return PriceEstimate{Currency: "USD", Amount: &amount} }
	decision := warmingBenefit(1, usd(0.003), usd(0.000375), usd(0.00039), 0)
	if !decision.Allowed || decision.Currency != "USD" || decision.NetBenefit == nil || decision.WarmCost == nil {
		t.Fatalf("expected allowed benefit, got %+v", decision)
	}
	decision = warmingBenefit(1, usd(0.003), usd(0.000375), usd(0.00039), 1)
	if decision.Allowed || decision.Reason != "below_threshold" {
		t.Fatalf("expected below_threshold, got %+v", decision)
	}
	decision = warmingBenefit(0, usd(0.003), usd(0.000375), usd(0.00039), 0)
	if decision.Allowed || decision.Reason != "below_threshold" {
		t.Fatalf("zero probability must not warm, got %+v", decision)
	}
	decision = warmingBenefit(1, usd(0.003), PriceEstimate{Currency: "EUR", Amount: decision.WarmCost}, usd(0.00039), 0)
	if decision.Allowed || decision.Reason != "unknown_price_or_currency" {
		t.Fatalf("mixed currencies must be rejected, got %+v", decision)
	}
	decision = warmingBenefit(1, PriceEstimate{Currency: "USD"}, usd(0.000375), usd(0.00039), 0)
	if decision.Allowed || decision.Reason != "unknown_price_or_currency" {
		t.Fatalf("unknown amount must be rejected, got %+v", decision)
	}
}

func TestWarmingScheduleGuards(t *testing.T) {
	now := mustParseInstant(t, "2025-06-01T00:00:00Z")
	cases := []struct {
		name   string
		mutate func(*config.ProviderConfig, *WarmingCandidate)
		guard  func() string
		reason string
	}{
		{"disabled", func(p *config.ProviderConfig, _ *WarmingCandidate) { p.Warming.Mode = "off" }, nil, "disabled"},
		{"mode_mismatch", func(p *config.ProviderConfig, _ *WarmingCandidate) { p.Warming.Mode = "idle" }, nil, "mode_mismatch"},
		{"unsupported_replay", func(p *config.ProviderConfig, _ *WarmingCandidate) { p.Cache.Capabilities.Replayable = false }, nil, "unsupported_replay"},
		{"below_min_length", func(p *config.ProviderConfig, _ *WarmingCandidate) {
			minTokens := 2000
			p.Cache.Capabilities.Short.MinTokens = &minTokens
		}, nil, "below_min_length"},
		{"max_idle", func(_ *config.ProviderConfig, c *WarmingCandidate) { c.LastActivityAt = now - 300_000 }, nil, "max_idle"},
		{"expired_or_unknown_cache", func(_ *config.ProviderConfig, c *WarmingCandidate) { c.CachedAt = 0 }, nil, "expired_or_unknown_cache"},
		{"unknown_price", func(_ *config.ProviderConfig, c *WarmingCandidate) { c.Price = nil }, nil, "unknown_price_or_currency"},
		{"below_threshold", func(p *config.ProviderConfig, _ *WarmingCandidate) { p.Warming.NetBenefitThreshold = 1000 }, nil, "below_threshold"},
		{"host_guard", func(*config.ProviderConfig, *WarmingCandidate) {}, func() string { return "trust_revoked" }, "trust_revoked"},
		{"unsafe_snapshot", func(_ *config.ProviderConfig, c *WarmingCandidate) {
			c.Tools = []map[string]any{{"name": make(chan int)}}
		}, nil, "unsafe_snapshot"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := warmingTestProvider("streaming")
			candidate := warmingTestCandidate(now)
			tc.mutate(provider, &candidate)
			clock := &fakeClock{now: now}
			client := &fakeClient{warming: true}
			scheduler := NewCacheWarmingScheduler(CacheWarmingSchedulerOptions{Provider: provider, Client: client, Clock: clock, Guard: tc.guard})
			decision := scheduler.Schedule(candidate, "streaming")
			if decision.Allowed || decision.Reason != tc.reason {
				t.Fatalf("expected %s, got %+v", tc.reason, decision)
			}
			if status := scheduler.GetStatus(); status.SkipReason != tc.reason {
				t.Fatalf("status skipReason = %q, want %q", status.SkipReason, tc.reason)
			}
		})
	}
}

func TestWarmingUnsupportedClient(t *testing.T) {
	now := mustParseInstant(t, "2025-06-01T00:00:00Z")
	scheduler := NewCacheWarmingScheduler(CacheWarmingSchedulerOptions{
		Provider: warmingTestProvider("streaming"), Client: &fakeClient{warming: false}, Clock: &fakeClock{now: now},
	})
	decision := scheduler.Schedule(warmingTestCandidate(now), "streaming")
	if decision.Allowed || decision.Reason != "unsupported_replay" {
		t.Fatalf("expected unsupported_replay, got %+v", decision)
	}
}

func TestWarmingConfirmationAndDedupe(t *testing.T) {
	now := mustParseInstant(t, "2025-06-01T00:00:00Z")
	clock := &fakeClock{now: now}
	client := &fakeClient{warming: true, responses: []fakeResponse{
		{events: []StreamEvent{StreamEnd{StopReason: "end_turn", Usage: UsageInfo{CacheReadTokens: 1000}}}},
		{events: []StreamEvent{StreamEnd{StopReason: "end_turn", Usage: UsageInfo{CacheReadTokens: 1000}}}},
	}}
	scheduler := NewCacheWarmingScheduler(CacheWarmingSchedulerOptions{
		Provider: warmingTestProvider("streaming"), Client: client, Clock: clock,
		Context: ExecutionContext{SessionID: "s1", RunID: "run-1", AgentID: "main", Purpose: PurposeMain},
	})
	candidate := warmingTestCandidate(now)
	decision := scheduler.Schedule(candidate, "streaming")
	if !decision.Allowed {
		t.Fatalf("expected allowed, got %+v", decision)
	}
	if status := scheduler.GetStatus(); status.State != "scheduled" {
		t.Fatalf("expected scheduled, got %+v", status)
	}
	dedupe := scheduler.Schedule(candidate, "streaming")
	if dedupe.Allowed || dedupe.Reason != "deduplicated" {
		t.Fatalf("expected deduplicated, got %+v", dedupe)
	}
	clock.advance(60_000)
	waitForWarmRequests(t, client, scheduler, 1)
	requests := client.recorded()
	if len(requests) != 1 {
		t.Fatalf("expected one warming request, got %d", len(requests))
	}
	ctx := requests[0].ctx
	if execution := ExecutionContextFrom(ctx); execution == nil || execution.Purpose != PurposeCacheWarming || execution.ParentRunID != "run-1" {
		t.Fatalf("bad warming execution context: %+v", execution)
	}
	if !isCacheWarming(ctx) || maxOutputTokens(ctx, 99) != WarmingMaxOutputTokens {
		t.Fatal("warming request must force maxOutputTokens=1 and warming flag")
	}
	if retries, ok := maxRetries(ctx); !ok || retries != 0 {
		t.Fatal("warming request must force maxRetries=0")
	}
	if systemPromptFrom(ctx, "") != "sys" {
		t.Fatal("warming request must replay the recorded system prompt")
	}
	clock.advance(60_000)
	waitForWarmRequests(t, client, scheduler, 2)
	if requests := client.recorded(); len(requests) != 2 {
		t.Fatalf("confirmed cache must self-sustain, got %d requests", len(requests))
	}
}

func TestWarmingUnconfirmedAndFailed(t *testing.T) {
	now := mustParseInstant(t, "2025-06-01T00:00:00Z")
	for _, tc := range []struct {
		name     string
		response fakeResponse
		reason   string
	}{
		{"unconfirmed", fakeResponse{events: []StreamEvent{StreamEnd{Usage: UsageInfo{CacheReadTokens: 0}}}}, "unconfirmed_cache"},
		{"failed", fakeResponse{err: errors.New("boom")}, "request_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := &fakeClock{now: now}
			client := &fakeClient{warming: true, responses: []fakeResponse{tc.response}}
			scheduler := NewCacheWarmingScheduler(CacheWarmingSchedulerOptions{Provider: warmingTestProvider("streaming"), Client: client, Clock: clock})
			if decision := scheduler.Schedule(warmingTestCandidate(now), "streaming"); !decision.Allowed {
				t.Fatalf("expected allowed, got %+v", decision)
			}
			clock.advance(60_000)
			status := waitForWarmingState(t, scheduler, "idle")
			if status.SkipReason != tc.reason {
				t.Fatalf("skipReason = %q, want %q", status.SkipReason, tc.reason)
			}
		})
	}
}

func TestWarmingPauseResumeDispose(t *testing.T) {
	now := mustParseInstant(t, "2025-06-01T00:00:00Z")
	clock := &fakeClock{now: now}
	client := &fakeClient{warming: true}
	scheduler := NewCacheWarmingScheduler(CacheWarmingSchedulerOptions{Provider: warmingTestProvider("streaming"), Client: client, Clock: clock})
	scheduler.Schedule(warmingTestCandidate(now), "streaming")
	scheduler.Pause("user_stopped")
	if status := scheduler.GetStatus(); status.State != "paused" || status.SkipReason != "user_stopped" {
		t.Fatalf("expected paused, got %+v", status)
	}
	clock.advance(60_000)
	if requests := client.recorded(); len(requests) != 0 {
		t.Fatal("paused scheduler must not run")
	}
	if decision := scheduler.Schedule(warmingTestCandidate(now), "streaming"); decision.Allowed || decision.Reason != "user_stopped" {
		t.Fatalf("paused schedule must be skipped, got %+v", decision)
	}
	scheduler.Resume()
	if status := scheduler.GetStatus(); status.State != "idle" {
		t.Fatalf("expected idle after resume, got %+v", status)
	}
	scheduler.Dispose()
	if status := scheduler.GetStatus(); status.State != "disposed" {
		t.Fatalf("expected disposed, got %+v", status)
	}
	if decision := scheduler.Schedule(warmingTestCandidate(now), "streaming"); decision.Allowed || decision.Reason != "disposed" {
		t.Fatalf("disposed schedule must be skipped, got %+v", decision)
	}
}

func TestWarmingForegroundGuards(t *testing.T) {
	now := mustParseInstant(t, "2025-06-01T00:00:00Z")
	clock := &fakeClock{now: now}
	client := &fakeClient{warming: true}
	scheduler := NewCacheWarmingScheduler(CacheWarmingSchedulerOptions{Provider: warmingTestProvider("streaming"), Client: client, Clock: clock})
	scheduler.BeginRequest()
	if decision := scheduler.Schedule(warmingTestCandidate(now), "streaming"); decision.Allowed || decision.Reason != "foreground_active" {
		t.Fatalf("active request must block warming, got %+v", decision)
	}
	scheduler.EndRequest()
	if decision := scheduler.Schedule(warmingTestCandidate(now), "streaming"); !decision.Allowed {
		t.Fatalf("expected allowed after EndRequest, got %+v", decision)
	}
	scheduler.SetForegroundActive(true)
	clock.advance(60_000)
	if requests := client.recorded(); len(requests) != 0 {
		t.Fatal("foreground active must cancel scheduled warming")
	}
}

func TestWarmingCancellingPrevious(t *testing.T) {
	now := mustParseInstant(t, "2025-06-01T00:00:00Z")
	clock := &fakeClock{now: now}
	client := &fakeClient{warming: true, responses: []fakeResponse{{block: true}}}
	scheduler := NewCacheWarmingScheduler(CacheWarmingSchedulerOptions{Provider: warmingTestProvider("streaming"), Client: client, Clock: clock})
	scheduler.Schedule(warmingTestCandidate(now), "streaming")
	clock.advance(60_000)
	waitForWarmingState(t, scheduler, "running")
	changed := warmingTestCandidate(now)
	changed.Branch = "other"
	changed.Options.CacheScope = &CacheScope{Project: "p", Branch: "other"}
	decision := scheduler.Schedule(changed, "streaming")
	if decision.Allowed || decision.Reason != "cancelling_previous" {
		t.Fatalf("expected cancelling_previous, got %+v", decision)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if requests := client.recorded(); len(requests) == 1 && requests[0].ctx.Err() != nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if requests := client.recorded(); len(requests) != 1 || requests[0].ctx.Err() == nil {
		t.Fatal("previous warm must be aborted on identity change")
	}
}
