package llm

import (
	"bytes"
	"encoding/json"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type RuntimeCacheControllerOptions struct {
	Provider      *config.ProviderConfig
	Client        Client
	Conversation  *conversation.Manager
	Context       ExecutionContext
	SystemPrompt  string
	Cwd           string
	AcquireLease  func() (func() error, error)
	ContextWindow int
	// Schemas returns the current filtered tool schemas for the schema-change
	// guard (registry.getAllSchemas in the reference).
	Schemas func() []map[string]any
	// Subscribe optionally registers a schema-change listener
	// (registry.subscribe in the reference); it returns an unsubscribe func.
	Subscribe  func(notify func()) func()
	GoalStatus func() string
	HostGuard  func() string
	Branch     func(branch string) bool
	Clock      WarmingClock
	Now        func() int64
}

// RuntimeCacheController coordinates the request tracker and warming scheduler
// around agent runs (controller.ts RuntimeCacheController).
type RuntimeCacheController struct {
	Requests *SessionRequestTracker
	Warming  *CacheWarmingScheduler
	Client   Client

	provider      *config.ProviderConfig
	cwd           string
	sessionID     string
	contextWindow int
	schemas       func() []map[string]any
	goalStatus    func() string
	branch        func(string) bool
	now           func() int64

	mu             sync.Mutex
	foreground     bool
	runContext     *ExecutionContext
	runInvalidated bool
	disposed       bool
	hostGuard      func() string
	unsubscribe    func()
}

func NewRuntimeCacheController(options RuntimeCacheControllerOptions) *RuntimeCacheController {
	now := options.Now
	if now == nil {
		now = unixMilli
	}
	contextWindow := options.ContextWindow
	if contextWindow <= 0 {
		contextWindow = config.GetContextWindow(options.Provider)
	}
	controller := &RuntimeCacheController{
		provider:      options.Provider,
		cwd:           options.Cwd,
		sessionID:     options.Context.SessionID,
		contextWindow: contextWindow,
		schemas:       options.Schemas,
		goalStatus:    options.GoalStatus,
		branch:        options.Branch,
		hostGuard:     options.HostGuard,
		now:           now,
	}
	controller.Requests = NewSessionRequestTracker(SessionRequestTrackerOptions{
		Client:       options.Client,
		Provider:     options.Provider,
		Conversation: options.Conversation,
		SessionID:    options.Context.SessionID,
		SystemPrompt: options.SystemPrompt,
		Now:          now,
	})
	controller.Client = controller.Requests.Client
	controller.Warming = NewCacheWarmingScheduler(CacheWarmingSchedulerOptions{
		Provider:     options.Provider,
		Client:       controller.Client,
		Context:      options.Context,
		AcquireLease: options.AcquireLease,
		Clock:        options.Clock,
		Guard:        controller.guard,
	})
	controller.Requests.SetHandlers(RequestHandlers{
		Start:      controller.Warming.BeginRequest,
		Finish:     controller.finishRequest,
		Invalidate: controller.Invalidate,
	})
	if options.Subscribe != nil {
		controller.unsubscribe = options.Subscribe(func() { controller.Invalidate("schema_change") })
	}
	return controller
}

func (c *RuntimeCacheController) IsForegroundActive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.foreground
}

func (c *RuntimeCacheController) SetGuard(guard func() string) {
	c.mu.Lock()
	c.hostGuard = guard
	c.mu.Unlock()
}

func (c *RuntimeCacheController) GetGuard() func() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hostGuard
}

func guardedReason(fn func() string, fallback string) (reason string) {
	defer func() {
		if recover() != nil {
			reason = fallback
		}
	}()
	return fn()
}

func (c *RuntimeCacheController) guard() string {
	c.mu.Lock()
	disposed, hostGuard := c.disposed, c.hostGuard
	c.mu.Unlock()
	if disposed {
		return "disposed"
	}
	if hostGuard != nil {
		if reason := guardedReason(hostGuard, "guard_blocked"); reason != "" {
			return reason
		}
	}
	if c.goalStatus != nil {
		if goal := c.goalStatus(); goal == "paused" || goal == "budget_limited" {
			return goal
		}
	}
	request := c.Requests.GetLatest()
	if request == nil {
		return "no_main_request"
	}
	currentThinking := ""
	if control, ok := c.Client.(ThinkingLevelControl); ok {
		currentThinking = control.GetThinkingLevel()
	}
	if request.Thinking != currentThinking {
		return "thinking_change"
	}
	if request.Options.CacheScope == nil {
		return "branch_change"
	}
	if c.branch != nil {
		if !guardedBool(func() bool { return c.branch(request.Options.CacheScope.Branch) }) {
			return "branch_change"
		}
	}
	if c.schemas != nil {
		current, err := json.Marshal(c.schemas())
		if err != nil {
			return "unsafe_schema"
		}
		recorded, err := json.Marshal(request.Tools)
		if err != nil || !bytes.Equal(current, recorded) {
			var decoded any
			if json.Unmarshal(current, &decoded) != nil || utils.CheckBoundedJSON(decoded) != nil {
				return "unsafe_schema"
			}
			return "schema_change"
		}
	}
	return ""
}

func guardedBool(fn func() bool) (result bool) {
	defer func() {
		if recover() != nil {
			result = false
		}
	}()
	return fn()
}

func (c *RuntimeCacheController) finishRequest(request *MainRequestSnapshot) {
	c.Warming.EndRequest()
	c.mu.Lock()
	foreground, invalidated := c.foreground, c.runInvalidated
	c.mu.Unlock()
	if foreground && !invalidated && request != nil {
		c.schedule(request, "streaming")
	}
}

func (c *RuntimeCacheController) schedule(request *MainRequestSnapshot, trigger string) {
	c.mu.Lock()
	disposed, invalidated, runContext := c.disposed, c.runInvalidated, c.runContext
	c.mu.Unlock()
	if disposed || invalidated || c.Requests.Active() > 0 ||
		c.provider.Warming == nil || c.provider.Warming.Mode != trigger {
		return
	}
	if runContext == nil || request.Context.RunID != runContext.RunID ||
		request.Context.SessionID != runContext.SessionID || request.Context.Scope != runContext.Scope ||
		request.Context.ParentRunID != "" {
		return
	}
	if !request.UsageComplete || request.Usage == nil || request.CompletedAt == 0 {
		return
	}
	usage := request.Usage
	if usage.InputTokens < 0 || usage.OutputTokens < 0 || usage.CacheReadTokens < 0 || usage.CacheCreationTokens < 0 {
		return
	}
	knownCache := usage.CacheReadTokens + usage.CacheCreationTokens
	project, branch := c.cwd, request.Context.SessionID
	if scope := request.Options.CacheScope; scope != nil {
		project, branch = scope.Project, scope.Branch
	}
	cachedAt := int64(0)
	if knownCache > 0 {
		cachedAt = request.CompletedAt
	}
	c.Warming.Schedule(WarmingCandidate{
		WarmingRequest: request.WarmingRequest,
		Project:        project,
		Branch:         branch,
		InputTokens:    knownCache + usage.InputTokens,
		CachedAt:       cachedAt,
		LastActivityAt: request.StartedAt,
		ParentRunID:    request.Context.RunID,
	}, trigger)
}

// BeginRun marks the foreground active and binds the run's execution context
// and conversation (beginRun in the reference).
func (c *RuntimeCacheController) BeginRun(execution ExecutionContext, conv *conversation.Manager) {
	c.mu.Lock()
	c.foreground = true
	c.runContext = &execution
	c.runInvalidated = false
	c.mu.Unlock()
	c.Requests.SetConversation(conv)
	c.Requests.Clear()
	c.Warming.SetForegroundActive(true)
}

func (c *RuntimeCacheController) EndRun(successful bool) {
	c.mu.Lock()
	c.foreground = false
	invalidated := c.runInvalidated
	c.mu.Unlock()
	c.Warming.SetForegroundActive(false)
	if invalidated {
		return
	}
	if !successful {
		c.Invalidate("run_not_successful")
		return
	}
	if request := c.Requests.GetLatest(); request != nil {
		c.schedule(request, "idle")
	}
}

// HandleAgentEvent maps agent events to invalidation reasons. eventType is the
// agent event kind ("compact", "error", "loop_complete", ...); stopReason is
// only read for loop_complete.
func (c *RuntimeCacheController) HandleAgentEvent(eventType, stopReason string) {
	goal := ""
	if c.goalStatus != nil {
		goal = c.goalStatus()
	}
	reason := ""
	switch {
	case eventType == "compact":
		reason = "compaction"
	case eventType == "error":
		reason = "request_failed"
	case eventType == "loop_complete" && stopReason == "interrupted":
		reason = "interrupted"
	case eventType == "loop_complete" && stopReason == "budget_limited":
		reason = "budget_limited"
	case goal == "paused" || goal == "budget_limited":
		reason = goal
	}
	if reason != "" {
		c.Invalidate(reason)
	}
}

func (c *RuntimeCacheController) Invalidate(reason string) {
	c.Requests.Clear()
	c.mu.Lock()
	c.runInvalidated = true
	c.mu.Unlock()
	c.Warming.Invalidate(reason)
}

func (c *RuntimeCacheController) Pause(reason string) {
	if reason == "" {
		reason = "user_stopped"
	}
	c.Requests.Clear()
	c.mu.Lock()
	c.runInvalidated = true
	c.mu.Unlock()
	c.Warming.Pause(reason)
}

func (c *RuntimeCacheController) Resume() {
	c.Warming.Resume()
}

func (c *RuntimeCacheController) GetStatus() RuntimeCacheStatus {
	warming := c.Warming.GetStatus()
	warming.SkipReason = safeStatusReason(warming.SkipReason)
	if warming.Decision != nil {
		warming.Decision.Reason = safeStatusReason(warming.Decision.Reason)
	}
	mode := "off"
	if c.provider.Warming != nil {
		mode = c.provider.Warming.Mode
	}
	return RuntimeCacheStatus{
		Policy:      ResolveCachePolicy(c.provider, ""),
		WarmingMode: mode,
		Warming:     warming,
	}
}

func (c *RuntimeCacheController) Dispose() {
	c.mu.Lock()
	if c.disposed {
		c.mu.Unlock()
		return
	}
	c.disposed = true
	unsubscribe := c.unsubscribe
	c.mu.Unlock()
	if unsubscribe != nil {
		unsubscribe()
	}
	c.Requests.Dispose()
	c.Warming.Dispose()
}
