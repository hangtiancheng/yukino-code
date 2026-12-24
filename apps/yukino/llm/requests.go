package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/telemetry"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

const (
	maxJSONDepth      = 64
	maxJSONReferences = 200_000
	maxSessionBytes   = 64 * 1024 * 1024
)

// assertBoundedJSON mirrors session/records.ts assertBoundedJSON: marshal
// rejects cycles and non-JSON values, then the decoded tree is bounded by
// depth, reference count, and byte size.
func assertBoundedJSON(value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("non-JSON value: %w", err)
	}
	return validateBoundedJSON(raw)
}

func validateBoundedJSON(raw []byte) error {
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	references, bytes := 0, 0
	var walk func(any, int) error
	walk = func(node any, depth int) error {
		references++
		if references > maxJSONReferences || depth > maxJSONDepth {
			return errors.New("JSON limits exceeded")
		}
		switch typed := node.(type) {
		case string:
			bytes += len(typed)
		case map[string]any:
			for key, child := range typed {
				bytes += len(key)
				if bytes > maxSessionBytes {
					return errors.New("JSON byte limit exceeded")
				}
				if err := walk(child, depth+1); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range typed {
				if err := walk(child, depth+1); err != nil {
					return err
				}
			}
		}
		if bytes > maxSessionBytes {
			return errors.New("JSON byte limit exceeded")
		}
		return nil
	}
	return walk(decoded, 0)
}

// CacheScope is the project/branch pair scoping a cache identity.
type CacheScope struct{ Project, Branch string }

// ReplayOptions is the JSON-bounded subset of stream options carried by a
// replayable request (LLMStreamOptions in the reference).
type ReplayOptions struct {
	SystemPrompt        string      `json:"systemPrompt,omitempty"`
	MaxOutputTokens     int         `json:"maxOutputTokens,omitempty"`
	AnswerReserveTokens int         `json:"answerReserveTokens,omitempty"`
	MaxRetries          *int        `json:"maxRetries,omitempty"`
	CacheMode           string      `json:"cacheMode,omitempty"`
	CacheIdentity       string      `json:"cacheIdentity,omitempty"`
	CacheScope          *CacheScope `json:"cacheScope,omitempty"`
}

func cloneReplayOptions(options ReplayOptions) ReplayOptions {
	out := options
	if options.MaxRetries != nil {
		retries := *options.MaxRetries
		out.MaxRetries = &retries
	}
	if options.CacheScope != nil {
		scope := *options.CacheScope
		out.CacheScope = &scope
	}
	return out
}

func replayOptionsFrom(ctx context.Context, provider *config.ProviderConfig, systemPrompt string) ReplayOptions {
	options := ReplayOptions{SystemPrompt: systemPrompt, CacheMode: "off"}
	if tokens, ok := ctx.Value(maxOutputKey{}).(int); ok && tokens > 0 {
		options.MaxOutputTokens = tokens
	}
	if reserve := answerReserveTokens(ctx); reserve > 0 {
		options.AnswerReserveTokens = reserve
	}
	if retries, ok := maxRetries(ctx); ok {
		options.MaxRetries = &retries
	}
	if scope, ok := cacheScopeFrom(ctx); ok {
		options.CacheScope = &CacheScope{Project: scope.Project, Branch: scope.Branch}
	}
	if identity, ok := ctx.Value(cacheIdentityKey{}).(string); ok && identity != "" {
		options.CacheIdentity = identity
	}
	if hasCacheIdentity(ctx) {
		options.CacheMode = provider.CacheMode()
	}
	return options
}

func applyReplayOptions(ctx context.Context, options ReplayOptions) context.Context {
	if options.SystemPrompt != "" {
		ctx = WithSystemPrompt(ctx, options.SystemPrompt)
	}
	if options.MaxOutputTokens > 0 {
		ctx = WithMaxOutputTokens(ctx, options.MaxOutputTokens)
	}
	if options.AnswerReserveTokens > 0 {
		ctx = WithAnswerReserveTokens(ctx, options.AnswerReserveTokens)
	}
	if options.MaxRetries != nil {
		ctx = WithMaxRetries(ctx, *options.MaxRetries)
	}
	if options.CacheScope != nil {
		ctx = WithCacheScope(ctx, options.CacheScope.Project, options.CacheScope.Branch)
	}
	if options.CacheIdentity != "" {
		ctx = WithCacheIdentity(ctx, options.CacheIdentity)
	}
	return ctx
}

// WarmingRequest is a replayable snapshot of one main request.
type WarmingRequest struct {
	Conversation *conversation.Manager
	Tools        []map[string]any
	SystemPrompt string
	Options      ReplayOptions
}

// snapshotWarmingRequest mirrors warming.ts snapshotWarmingRequest. Go stream
// options are plain context values, so the accessor rejection in the reference
// reduces to the bounded-JSON check here.
func snapshotWarmingRequest(conv *conversation.Manager, tools []map[string]any, options ReplayOptions, systemPrompt string) (WarmingRequest, error) {
	if options.SystemPrompt == "" {
		options.SystemPrompt = systemPrompt
	}
	messages, err := conv.Snapshot()
	if err != nil {
		return WarmingRequest{}, err
	}
	data := map[string]any{"messages": messages, "tools": tools, "options": options, "systemPrompt": systemPrompt}
	if err := assertBoundedJSON(data); err != nil {
		return WarmingRequest{}, err
	}
	clonedTools, err := utils.CloneJSON(tools)
	if err != nil {
		return WarmingRequest{}, err
	}
	replay := conversation.NewManager()
	replay.AppendMessages(messages)
	return WarmingRequest{
		Conversation: replay,
		Tools:        clonedTools,
		SystemPrompt: options.SystemPrompt,
		Options:      cloneReplayOptions(options),
	}, nil
}

// MainRequestSnapshot extends WarmingRequest with the completed request's
// observation data (requests.ts MainRequestSnapshot).
type MainRequestSnapshot struct {
	WarmingRequest
	Context       ExecutionContext
	StartedAt     int64
	CompletedAt   int64
	Usage         *UsageInfo
	UsageComplete bool
	Price         *Price
	Thinking      string
}

// RequestObservation is the live status of the latest main request.
type RequestObservation struct {
	RunID         string
	SessionID     string
	Model         string
	ContextWindow int
	StartedAt     int64
	ObservedAt    int64
	Usage         *UsageInfo
	UsageComplete bool
}

func (o *RequestObservation) clone() *RequestObservation {
	out := *o
	if o.Usage != nil {
		usage := *o.Usage
		out.Usage = &usage
	}
	return &out
}

type RequestHandlers struct {
	Start      func()
	Finish     func(request *MainRequestSnapshot)
	Invalidate func(reason string)
}

type SessionRequestTrackerOptions struct {
	Client       Client
	Provider     *config.ProviderConfig
	Conversation *conversation.Manager
	SessionID    string
	SystemPrompt string
	Now          func() int64
}

// SessionRequestTracker wraps a Client, recording replayable main requests and
// their usage observations (requests.ts SessionRequestTracker).
type SessionRequestTracker struct {
	Client Client

	underlying   Client
	provider     *config.ProviderConfig
	conversation *conversation.Manager
	sessionID    string
	now          func() int64

	mu             sync.Mutex
	systemPrompt   string
	latest         *MainRequestSnapshot
	observation    *RequestObservation
	handlers       *RequestHandlers
	generation     int64
	sequence       int64
	activeRequests int
}

func NewSessionRequestTracker(options SessionRequestTrackerOptions) *SessionRequestTracker {
	now := options.Now
	if now == nil {
		now = func() int64 { return unixMilli() }
	}
	tracker := &SessionRequestTracker{
		underlying:   options.Client,
		provider:     options.Provider,
		conversation: options.Conversation,
		sessionID:    options.SessionID,
		now:          now,
		systemPrompt: options.SystemPrompt,
	}
	wrapper := &requestTrackerClient{tracker: tracker}
	tracker.Client = telemetry.RegisterLlmClient(wrapper, telemetry.LlmMetadata{Model: options.Provider.Model, Protocol: options.Provider.Protocol})
	return tracker
}

// IsTrackedRequestClient reports whether the client is already a tracker
// wrapper (isTrackedRequestClient in the reference).
func IsTrackedRequestClient(client Client) bool {
	_, ok := client.(*requestTrackerClient)
	return ok
}

func (t *SessionRequestTracker) SetConversation(conv *conversation.Manager) {
	t.mu.Lock()
	t.conversation = conv
	t.mu.Unlock()
}

func (t *SessionRequestTracker) SetHandlers(handlers RequestHandlers) {
	t.mu.Lock()
	t.handlers = &handlers
	t.mu.Unlock()
}

func (t *SessionRequestTracker) GetLatest() *MainRequestSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.latest
}

func (t *SessionRequestTracker) GetObservation() *RequestObservation {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.observation == nil {
		return nil
	}
	return t.observation.clone()
}

func (t *SessionRequestTracker) Active() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.activeRequests
}

func (t *SessionRequestTracker) Clear() {
	t.mu.Lock()
	t.generation++
	t.latest = nil
	t.mu.Unlock()
}

func (t *SessionRequestTracker) Dispose() {
	t.Clear()
	t.mu.Lock()
	t.handlers = nil
	t.mu.Unlock()
}

func (t *SessionRequestTracker) invalidateControl(reason string) {
	t.Clear()
	t.mu.Lock()
	handlers := t.handlers
	t.mu.Unlock()
	if handlers != nil && handlers.Invalidate != nil {
		handlers.Invalidate(reason)
	}
}

func (t *SessionRequestTracker) thinkingLevel() string {
	if control, ok := t.underlying.(ThinkingLevelControl); ok {
		return control.GetThinkingLevel()
	}
	return ""
}

func (t *SessionRequestTracker) track(ctx context.Context, conv *conversation.Manager, tools []map[string]any) (<-chan StreamEvent, <-chan error) {
	execution := ExecutionContextFrom(ctx)
	t.mu.Lock()
	boundConversation := t.conversation
	t.mu.Unlock()
	main := execution != nil && execution.Purpose == PurposeMain && execution.AgentID == "main" &&
		execution.SessionID == t.sessionID && conv == boundConversation && !isCacheWarming(ctx)
	if !main {
		if execution != nil && execution.Purpose == PurposeCompaction {
			t.invalidateControl("compaction")
		}
		return t.underlying.Stream(ctx, conv, tools)
	}

	t.mu.Lock()
	t.sequence++
	sequence := t.sequence
	t.activeRequests++
	t.latest = nil
	generation := t.generation
	systemPrompt := t.systemPrompt
	handlers := t.handlers
	t.mu.Unlock()

	if handlers != nil && handlers.Start != nil {
		handlers.Start()
	}
	if err := ctx.Err(); err != nil {
		events := make(chan StreamEvent)
		errs := make(chan error, 1)
		close(events)
		errs <- err
		close(errs)
		t.finalize(generation, sequence, nil, ctx)
		return events, errs
	}

	now := t.now()
	observation := &RequestObservation{
		RunID:         execution.RunID,
		SessionID:     execution.SessionID,
		Model:         t.provider.Model,
		ContextWindow: config.GetContextWindow(t.provider),
		StartedAt:     now,
		ObservedAt:    now,
	}
	t.mu.Lock()
	t.observation = observation
	t.mu.Unlock()

	var request *MainRequestSnapshot
	if replay, err := snapshotWarmingRequest(conv, tools, replayOptionsFrom(ctx, t.provider, systemPrompt), systemPrompt); err == nil {
		startedAt := t.now()
		request = &MainRequestSnapshot{
			WarmingRequest: replay,
			Context:        *execution,
			StartedAt:      startedAt,
			Price:          SnapshotPrice(t.provider, startedAt),
			Thinking:       t.thinkingLevel(),
		}
	}

	events, errs := t.underlying.Stream(ctx, conv, tools)
	outEvents := make(chan StreamEvent, 64)
	outErrs := make(chan error, 1)
	go func() {
		defer close(outEvents)
		defer close(outErrs)
		for events != nil || errs != nil {
			var event StreamEvent
			var streamErr error
			select {
			case e, ok := <-events:
				if !ok {
					events = nil
					continue
				}
				event = e
			case err, ok := <-errs:
				if !ok {
					errs = nil
					continue
				}
				streamErr = err
			case <-ctx.Done():
				for events != nil || errs != nil {
					select {
					case e, ok := <-events:
						if !ok {
							events = nil
						} else {
							t.observeEvent(observation, &request, e)
						}
					case _, ok := <-errs:
						if !ok {
							errs = nil
						}
					}
				}
				continue
			}
			if event != nil {
				t.observeEvent(observation, &request, event)
				select {
				case outEvents <- event:
				case <-ctx.Done():
				}
			}
			if streamErr != nil {
				select {
				case outErrs <- streamErr:
				case <-ctx.Done():
				}
			}
		}
		t.finalize(generation, sequence, request, ctx)
	}()
	return outEvents, outErrs
}

func (t *SessionRequestTracker) observeEvent(observation *RequestObservation, request **MainRequestSnapshot, event StreamEvent) {
	switch e := event.(type) {
	case UsageSnapshot:
		usage := e.Usage
		t.mu.Lock()
		observation.Usage = &usage
		observation.ObservedAt = t.now()
		observation.UsageComplete = false
		t.mu.Unlock()
	case StreamEnd:
		usage := e.Usage
		t.mu.Lock()
		observation.Usage = &usage
		observation.ObservedAt = t.now()
		observation.UsageComplete = true
		t.mu.Unlock()
		if *request != nil {
			snapshot := **request
			snapshot.Usage = &usage
			snapshot.UsageComplete = true
			snapshot.CompletedAt = t.now()
			*request = &snapshot
		}
	}
}

func (t *SessionRequestTracker) finalize(generation, sequence int64, request *MainRequestSnapshot, ctx context.Context) {
	t.mu.Lock()
	t.activeRequests--
	valid := request != nil && request.CompletedAt != 0 && ctx.Err() == nil &&
		sequence == t.sequence && generation == t.generation
	if valid {
		t.latest = request
	}
	handlers := t.handlers
	t.mu.Unlock()
	if handlers != nil && handlers.Finish != nil {
		if valid {
			handlers.Finish(request)
		} else {
			handlers.Finish(nil)
		}
	}
}

type requestTrackerClient struct{ tracker *SessionRequestTracker }

func (w *requestTrackerClient) Stream(ctx context.Context, conv *conversation.Manager, tools []map[string]any) (<-chan StreamEvent, <-chan error) {
	return w.tracker.track(ctx, conv, tools)
}

func (w *requestTrackerClient) SetSystemPrompt(prompt string) {
	w.tracker.invalidateControl("system_change")
	w.tracker.mu.Lock()
	w.tracker.systemPrompt = prompt
	w.tracker.mu.Unlock()
	w.tracker.underlying.SetSystemPrompt(prompt)
}

func (w *requestTrackerClient) SetMaxOutputTokens(tokens int) {
	if setter, ok := w.tracker.underlying.(MaxTokensSetter); ok {
		w.tracker.invalidateControl("output_change")
		setter.SetMaxOutputTokens(tokens)
	}
}

func (w *requestTrackerClient) SetThinkingLevel(level string) string {
	control, ok := w.tracker.underlying.(ThinkingLevelControl)
	if !ok {
		return ""
	}
	if control.GetThinkingLevel() != level {
		w.tracker.invalidateControl("thinking_change")
	}
	return control.SetThinkingLevel(level)
}

func (w *requestTrackerClient) GetThinkingLevel() string {
	return w.tracker.thinkingLevel()
}

func (w *requestTrackerClient) GetSupportedThinkingLevels() []string {
	if control, ok := w.tracker.underlying.(ThinkingLevelControl); ok {
		return control.GetSupportedThinkingLevels()
	}
	return nil
}

func (w *requestTrackerClient) GetOutputBudget() OutputBudget {
	if provider, ok := w.tracker.underlying.(OutputBudgetProvider); ok {
		return provider.GetOutputBudget()
	}
	return OutputBudget{}
}

func (w *requestTrackerClient) Protocol() string {
	if provider, ok := w.tracker.underlying.(interface{ Protocol() string }); ok {
		return provider.Protocol()
	}
	return w.tracker.provider.Protocol
}

func (w *requestTrackerClient) SupportsCacheWarming() bool {
	return ClientSupportsCacheWarming(w.tracker.underlying)
}
