package llm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

func unixMilli() int64 { return time.Now().UnixMilli() }

// NewRunID generates a run identifier (randomUUID in the reference).
func NewRunID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return hex.EncodeToString(buf)
}

const maxSafeInteger = (1 << 53) - 1

// WarmingClock abstracts time and timers for tests (WarmingClock in the
// reference). Schedule returns a cancel function.
type WarmingClock interface {
	Now() int64
	Schedule(callback func(), delayMS int64) func()
}

type realWarmingClock struct{}

func (realWarmingClock) Now() int64 { return unixMilli() }

func (realWarmingClock) Schedule(callback func(), delayMS int64) func() {
	if delayMS < 0 {
		delayMS = 0
	}
	timer := time.AfterFunc(time.Duration(delayMS)*time.Millisecond, callback)
	return func() { timer.Stop() }
}

type WarmingCandidate struct {
	WarmingRequest
	Project        string
	Branch         string
	InputTokens    int
	CachedAt       int64
	LastActivityAt int64
	Price          *Price
	ParentRunID    string
}

func snapshotCandidate(candidate WarmingCandidate) (WarmingCandidate, error) {
	request, err := snapshotWarmingRequest(candidate.Conversation, candidate.Tools, candidate.Options, candidate.SystemPrompt)
	if err != nil {
		return candidate, err
	}
	if err := assertBoundedJSON(candidate.Price); err != nil {
		return candidate, err
	}
	out := candidate
	out.WarmingRequest = request
	out.Price = clonePrice(candidate.Price)
	return out, nil
}

type WarmingDecision struct {
	Allowed    bool     `json:"allowed"`
	Reason     string   `json:"reason,omitempty"`
	Currency   string   `json:"currency,omitempty"`
	NetBenefit *float64 `json:"netBenefit,omitempty"`
	WarmCost   *float64 `json:"warmCost,omitempty"`
}

func withDecisionReason(decision WarmingDecision, reason string) WarmingDecision {
	decision.Allowed = false
	decision.Reason = reason
	return decision
}

// warmingBenefit is the pure policy: unknown money is not free and currencies
// are never converted.
func warmingBenefit(probability float64, miss, hit, warm PriceEstimate, threshold float64) WarmingDecision {
	if miss.Currency == "" || miss.Currency != hit.Currency || miss.Currency != warm.Currency ||
		miss.Amount == nil || hit.Amount == nil || warm.Amount == nil {
		return WarmingDecision{Allowed: false, Reason: "unknown_price_or_currency"}
	}
	netBenefit := probability*(*miss.Amount-*hit.Amount) - *warm.Amount
	decision := WarmingDecision{
		Allowed:    netBenefit > threshold,
		Currency:   miss.Currency,
		NetBenefit: &netBenefit,
		WarmCost:   warm.Amount,
	}
	if !decision.Allowed {
		decision.Reason = "below_threshold"
	}
	return decision
}

type WarmingStatus struct {
	State      string           `json:"state"`
	SkipReason string           `json:"skipReason,omitempty"`
	Identity   string           `json:"-"`
	Decision   *WarmingDecision `json:"decision,omitempty"`
}

func (s WarmingStatus) clone() WarmingStatus {
	if s.Decision != nil {
		decision := *s.Decision
		s.Decision = &decision
	}
	return s
}

type warmingRunHandle struct{ cancel context.CancelFunc }

type CacheWarmingSchedulerOptions struct {
	Provider     *config.ProviderConfig
	Client       Client
	Context      ExecutionContext
	AcquireLease func() (func() error, error)
	Clock        WarmingClock
	Guard        func() string
}

// CacheWarmingScheduler replays confirmed-cache requests to keep the provider
// prompt cache warm (warming.ts CacheWarmingScheduler).
type CacheWarmingScheduler struct {
	provider     *config.ProviderConfig
	client       Client
	context      ExecutionContext
	clock        WarmingClock
	guard        func() string
	acquireLease func() (func() error, error)

	mu                 sync.Mutex
	status             WarmingStatus
	candidate          *WarmingCandidate
	cancelTimer        func()
	abortRun           *warmingRunHandle
	running            chan struct{}
	generation         int64
	paused             bool
	foregroundActive   bool
	foregroundRequests int
	disposed           bool
	lastWarm           map[string]int64
	lastWarmOrder      []string
}

func NewCacheWarmingScheduler(options CacheWarmingSchedulerOptions) *CacheWarmingScheduler {
	clock := options.Clock
	if clock == nil {
		clock = realWarmingClock{}
	}
	status := WarmingStatus{State: "off", SkipReason: "disabled"}
	if options.Provider.Warming != nil && options.Provider.Warming.Mode != "off" {
		status = WarmingStatus{State: "idle"}
	}
	return &CacheWarmingScheduler{
		provider:     options.Provider,
		client:       options.Client,
		context:      options.Context,
		clock:        clock,
		guard:        options.Guard,
		acquireLease: options.AcquireLease,
		status:       status,
		lastWarm:     map[string]int64{},
	}
}

func (s *CacheWarmingScheduler) GetStatus() WarmingStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status.clone()
}

func (s *CacheWarmingScheduler) decide(candidate WarmingCandidate) WarmingDecision {
	warming := s.provider.Warming
	if warming == nil || warming.Mode == "off" {
		return WarmingDecision{Allowed: false, Reason: "disabled"}
	}
	if s.guard != nil {
		if reason := s.guard(); reason != "" {
			return WarmingDecision{Allowed: false, Reason: reason}
		}
	}
	cache := ResolveCachePolicy(s.provider, candidate.Options.CacheMode)
	replayable := s.provider.Cache != nil && s.provider.Cache.Capabilities != nil && s.provider.Cache.Capabilities.Replayable
	if cache.Mode == "off" || !replayable || !ClientSupportsCacheWarming(s.client) {
		return WarmingDecision{Allowed: false, Reason: "unsupported_replay"}
	}
	minTokens := 0
	if cache.MinTokens != nil {
		minTokens = *cache.MinTokens
	}
	if candidate.InputTokens < 0 || candidate.InputTokens > maxSafeInteger || candidate.InputTokens < minTokens {
		return WarmingDecision{Allowed: false, Reason: "below_min_length"}
	}
	now := s.clock.Now()
	if now-candidate.LastActivityAt >= int64(warming.MaxIdleMS) {
		return WarmingDecision{Allowed: false, Reason: "max_idle"}
	}
	ttlSeconds := 0
	if cache.TTLSeconds != nil {
		ttlSeconds = *cache.TTLSeconds
	}
	if candidate.CachedAt <= 0 || candidate.CachedAt > now || now-candidate.CachedAt >= int64(ttlSeconds)*1000 {
		return WarmingDecision{Allowed: false, Reason: "expired_or_unknown_cache"}
	}
	price := candidate.Price
	if price != nil {
		if at, ok := priceInstant(price.EffectiveAt); !ok || now < at {
			price = nil
		} else if until, ok := priceInstant(price.EffectiveUntil); ok && now >= until {
			price = nil
		}
	}
	var miss, hit UsageInfo
	if cache.Mapping == "anthropic_ephemeral" {
		miss.CacheCreationTokens = candidate.InputTokens
	} else {
		miss.InputTokens = candidate.InputTokens
	}
	hit.CacheReadTokens = candidate.InputTokens
	warm := hit
	warm.OutputTokens = WarmingMaxOutputTokens
	missCurrency, missAmount := EstimateUsage(miss, price, ttlSeconds)
	hitCurrency, hitAmount := EstimateUsage(hit, price, 0)
	warmCurrency, warmAmount := EstimateUsage(warm, price, 0)
	return warmingBenefit(warming.ReuseProbability,
		PriceEstimate{Currency: missCurrency, Amount: missAmount},
		PriceEstimate{Currency: hitCurrency, Amount: hitAmount},
		PriceEstimate{Currency: warmCurrency, Amount: warmAmount},
		warming.NetBenefitThreshold)
}

func (s *CacheWarmingScheduler) Schedule(candidate WarmingCandidate, trigger string) WarmingDecision {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.disposed || s.paused || s.foregroundRequests > 0 || (trigger == "idle" && s.foregroundActive) {
		reason := "foreground_active"
		if s.disposed {
			reason = "disposed"
		} else if s.paused {
			reason = s.status.SkipReason
			if reason == "" {
				reason = "paused"
			}
		}
		s.status.SkipReason = reason
		return WarmingDecision{Allowed: false, Reason: reason}
	}
	warming := s.provider.Warming
	if warming == nil || warming.Mode == "off" {
		s.status.SkipReason = "disabled"
		return WarmingDecision{Allowed: false, Reason: "disabled"}
	}
	if warming.Mode != trigger {
		s.status.SkipReason = "mode_mismatch"
		return WarmingDecision{Allowed: false, Reason: "mode_mismatch"}
	}
	snapshot, err := snapshotCandidate(candidate)
	if err != nil {
		s.status.SkipReason = "unsafe_snapshot"
		return WarmingDecision{Allowed: false, Reason: "unsafe_snapshot"}
	}
	candidate = snapshot
	decision := s.decide(candidate)
	s.status.Decision = &decision
	if !decision.Allowed {
		s.status.SkipReason = decision.Reason
		return decision
	}
	identity := candidate.Options.CacheIdentity
	if identity == "" {
		identity = cacheIdentityHash(s.provider.Name, s.provider.BaseURL, s.provider.Model, candidate.SystemPrompt, candidate.Tools, candidate.Project, candidate.Branch)
	}
	if (s.status.State == "running" || s.status.State == "scheduled") && s.status.Identity == identity {
		if s.status.State == "scheduled" {
			s.candidate = &candidate
		}
		return withDecisionReason(decision, "deduplicated")
	}
	if s.running != nil {
		if s.abortRun != nil {
			s.abortRun.cancel()
		}
		return withDecisionReason(decision, "cancelling_previous")
	}
	if s.cancelTimer != nil {
		s.cancelTimer()
		s.cancelTimer = nil
	}
	s.generation++
	s.candidate = &candidate
	s.status.State = "scheduled"
	s.status.Identity = identity
	s.status.SkipReason = ""
	frequency := int64(warming.FrequencyMS)
	delay := frequency
	if last, ok := s.lastWarm[identity]; ok {
		delay = max(0, last+frequency-s.clock.Now())
	}
	s.arm(delay)
	return decision
}

func (s *CacheWarmingScheduler) arm(delayMS int64) {
	generation := s.generation
	s.cancelTimer = s.clock.Schedule(func() {
		s.mu.Lock()
		s.cancelTimer = nil
		if s.running != nil || generation != s.generation {
			s.mu.Unlock()
			return
		}
		done := make(chan struct{})
		s.running = done
		s.mu.Unlock()
		go s.run(generation, done)
	}, delayMS)
}

func (s *CacheWarmingScheduler) recordLastWarm(identity string, now int64) {
	if _, exists := s.lastWarm[identity]; !exists {
		s.lastWarmOrder = append(s.lastWarmOrder, identity)
	}
	s.lastWarm[identity] = now
	if len(s.lastWarmOrder) > lastWarmIdentitiesCap {
		oldest := s.lastWarmOrder[0]
		s.lastWarmOrder = s.lastWarmOrder[1:]
		delete(s.lastWarm, oldest)
	}
}

func (s *CacheWarmingScheduler) run(generation int64, done chan struct{}) {
	defer close(done)
	s.mu.Lock()
	candidate := s.candidate
	if candidate == nil || generation != s.generation || s.paused || s.disposed || s.foregroundRequests > 0 ||
		(s.provider.Warming != nil && s.provider.Warming.Mode == "idle" && s.foregroundActive) {
		s.running = nil
		s.mu.Unlock()
		return
	}
	decision := s.decide(*candidate)
	if !decision.Allowed {
		s.status.State = "idle"
		s.status.SkipReason = decision.Reason
		s.status.Decision = &decision
		s.running = nil
		s.mu.Unlock()
		return
	}
	s.status.State = "running"
	ctx, cancel := context.WithCancel(context.Background())
	handle := &warmingRunHandle{cancel: cancel}
	s.abortRun = handle
	identity := s.status.Identity
	frequencyMS := int64(0)
	if s.provider.Warming != nil {
		frequencyMS = int64(s.provider.Warming.FrequencyMS)
	}
	execution := s.context
	acquireLease := s.acquireLease
	clock := s.clock
	client := s.client
	guard := s.guard
	s.mu.Unlock()

	defer func() {
		cancel()
		s.mu.Lock()
		if s.abortRun == handle {
			s.abortRun = nil
		}
		s.running = nil
		s.mu.Unlock()
	}()

	stopTimeout := clock.Schedule(func() { cancel() }, WarmingAbortTimeoutMS)
	defer stopTimeout()

	fail := func(reason string) {
		s.mu.Lock()
		if generation == s.generation {
			s.status.State = "idle"
			s.status.SkipReason = reason
		}
		s.mu.Unlock()
	}

	if acquireLease != nil {
		release, err := acquireLease()
		if err != nil || release == nil {
			fail("request_failed")
			return
		}
		defer func() { _ = release() }()
	}

	replay, err := snapshotWarmingRequest(candidate.Conversation, candidate.Tools, candidate.Options, candidate.SystemPrompt)
	if err != nil {
		fail("request_failed")
		return
	}
	runCtx := applyReplayOptions(ctx, replay.Options)
	runCtx = WithCacheScope(runCtx, candidate.Project, candidate.Branch)
	runCtx = WithCacheIdentity(runCtx, identity)
	runCtx = WithMaxOutputTokens(runCtx, WarmingMaxOutputTokens)
	runCtx = WithMaxRetries(runCtx, 0)
	runCtx = WithCacheWarming(runCtx)
	parentRunID := candidate.ParentRunID
	if parentRunID == "" {
		parentRunID = execution.RunID
	}
	runCtx = WithExecutionContext(runCtx, ExecutionContext{
		SessionID:   execution.SessionID,
		RunID:       NewRunID(),
		ParentRunID: parentRunID,
		AgentID:     execution.AgentID,
		Purpose:     PurposeCacheWarming,
		Scope:       execution.Scope,
	})

	events, errs := client.Stream(runCtx, replay.Conversation, replay.Tools)
	confirmed, failed := false, false
	drain := func() {
		for events != nil || errs != nil {
			select {
			case _, ok := <-events:
				if !ok {
					events = nil
				}
			case _, ok := <-errs:
				if !ok {
					errs = nil
				}
			}
		}
	}
	for events != nil || errs != nil {
		if ctx.Err() != nil || failed {
			drain()
			break
		}
		select {
		case <-ctx.Done():
		case event, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if end, ok := event.(StreamEnd); ok {
				confirmed = end.Usage.CacheReadTokens+end.Usage.CacheCreationTokens >= candidate.InputTokens
			}
			if guard != nil && guard() != "" {
				cancel()
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if err != nil {
				failed = true
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		return
	}
	if ctx.Err() != nil {
		s.status.State = "idle"
		s.status.SkipReason = "cancelled"
		return
	}
	if failed {
		s.status.State = "idle"
		s.status.SkipReason = "request_failed"
		return
	}
	s.recordLastWarm(identity, clock.Now())
	if confirmed {
		candidate.CachedAt = clock.Now()
		s.status.State = "scheduled"
		s.arm(frequencyMS)
	} else {
		s.status.State = "idle"
		s.status.SkipReason = "unconfirmed_cache"
	}
}

func (s *CacheWarmingScheduler) cancel(reason string) {
	s.mu.Lock()
	s.generation++
	if s.cancelTimer != nil {
		s.cancelTimer()
		s.cancelTimer = nil
	}
	s.candidate = nil
	if s.abortRun != nil {
		s.abortRun.cancel()
	}
	done := s.running
	state := "idle"
	if s.disposed {
		state = "disposed"
	} else if s.paused {
		state = "paused"
	} else if s.provider.Warming == nil || s.provider.Warming.Mode == "off" {
		state = "off"
	}
	s.status.State = state
	s.status.SkipReason = reason
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (s *CacheWarmingScheduler) Pause(reason string) {
	if reason == "" {
		reason = "paused"
	}
	s.mu.Lock()
	s.paused = true
	s.mu.Unlock()
	s.cancel(reason)
}

func (s *CacheWarmingScheduler) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.disposed {
		return
	}
	s.paused = false
	off := s.provider.Warming == nil || s.provider.Warming.Mode == "off"
	s.status.State = "idle"
	s.status.SkipReason = ""
	if off {
		s.status.State = "off"
		s.status.SkipReason = "disabled"
	}
}

func (s *CacheWarmingScheduler) SetForegroundActive(active bool) {
	s.mu.Lock()
	s.foregroundActive = active
	s.mu.Unlock()
	if active {
		s.cancel("foreground_active")
	}
}

func (s *CacheWarmingScheduler) BeginRequest() {
	s.mu.Lock()
	s.foregroundRequests++
	s.mu.Unlock()
	s.cancel("foreground_active")
}

func (s *CacheWarmingScheduler) EndRequest() {
	s.mu.Lock()
	s.foregroundRequests = max(0, s.foregroundRequests-1)
	s.mu.Unlock()
}

func (s *CacheWarmingScheduler) Invalidate(reason string) {
	s.cancel(reason)
}

func (s *CacheWarmingScheduler) Dispose() {
	s.mu.Lock()
	s.disposed = true
	s.mu.Unlock()
	s.cancel("disposed")
}
