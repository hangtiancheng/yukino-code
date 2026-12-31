package llm

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

func drainStream(events <-chan StreamEvent, errs <-chan error) {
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

func mainRequestCtx() context.Context {
	return WithExecutionContext(context.Background(), ExecutionContext{
		SessionID: "s1", RunID: "r1", AgentID: "main", Purpose: PurposeMain,
		Scope: ExecutionScope{SessionID: "s1"},
	})
}

type recordingHandlers struct {
	mu       sync.Mutex
	starts   int
	finishes []*MainRequestSnapshot
	reasons  []string
}

func (h *recordingHandlers) handlers() RequestHandlers {
	return RequestHandlers{
		Start: func() {
			h.mu.Lock()
			h.starts++
			h.mu.Unlock()
		},
		Finish: func(request *MainRequestSnapshot) {
			h.mu.Lock()
			h.finishes = append(h.finishes, request)
			h.mu.Unlock()
		},
		Invalidate: func(reason string) {
			h.mu.Lock()
			h.reasons = append(h.reasons, reason)
			h.mu.Unlock()
		},
	}
}

func (h *recordingHandlers) invalidations() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.reasons...)
}

func newTestTracker(client Client, conv *conversation.Manager, handlers *recordingHandlers) *SessionRequestTracker {
	tracker := NewSessionRequestTracker(SessionRequestTrackerOptions{
		Client: client, Provider: warmingTestProvider("streaming"), Conversation: conv,
		SessionID: "s1", SystemPrompt: "sys",
	})
	if handlers != nil {
		tracker.SetHandlers(handlers.handlers())
	}
	return tracker
}

func completeMainRequest(t *testing.T, tracker *SessionRequestTracker, conv *conversation.Manager, client *fakeClient) {
	t.Helper()
	client.mu.Lock()
	client.responses = append(client.responses, fakeResponse{events: []StreamEvent{
		UsageSnapshot{Usage: UsageInfo{InputTokens: 50}},
		StreamEnd{StopReason: "end_turn", Usage: UsageInfo{InputTokens: 100, OutputTokens: 20, CacheReadTokens: 30, CacheCreationTokens: 40}},
	}})
	client.mu.Unlock()
	ctx := WithCacheScope(mainRequestCtx(), "p", "b")
	events, errs := tracker.Client.Stream(ctx, conv, []map[string]any{{"name": "Bash"}})
	drainStream(events, errs)
}

func TestTrackerRecordsMainRequest(t *testing.T) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	client := &fakeClient{warming: true, thinking: "high"}
	handlers := &recordingHandlers{}
	tracker := newTestTracker(client, conv, handlers)
	completeMainRequest(t, tracker, conv, client)

	latest := tracker.GetLatest()
	if latest == nil {
		t.Fatal("expected a latest main request")
	}
	if !latest.UsageComplete || latest.Usage == nil || latest.Usage.InputTokens != 100 || latest.CompletedAt == 0 {
		t.Fatalf("bad latest snapshot: %+v", latest)
	}
	if latest.Thinking != "high" {
		t.Fatalf("expected thinking snapshot: %+v", latest)
	}
	if latest.Options.CacheScope == nil || latest.Options.CacheScope.Branch != "b" || latest.Options.CacheMode != "short" {
		t.Fatalf("bad replay options: %+v", latest.Options)
	}
	if latest.SystemPrompt != "sys" || latest.Conversation.Len() != 1 {
		t.Fatal("replay snapshot must capture system prompt and messages")
	}
	observation := tracker.GetObservation()
	if observation == nil || !observation.UsageComplete || observation.Usage.OutputTokens != 20 {
		t.Fatalf("bad observation: %+v", observation)
	}
	if tracker.Active() != 0 {
		t.Fatal("active requests must return to zero")
	}
	if handlers.starts != 1 || len(handlers.finishes) != 1 || handlers.finishes[0] == nil {
		t.Fatalf("bad handler calls: %+v", handlers)
	}
}

func TestTrackerPassthrough(t *testing.T) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	client := &fakeClient{warming: true}
	tracker := newTestTracker(client, conv, nil)
	completeMainRequest(t, tracker, conv, client)
	if tracker.GetLatest() == nil {
		t.Fatal("setup main request must be tracked")
	}
	tracker.Clear()
	cases := []struct {
		name string
		ctx  context.Context
		conv *conversation.Manager
	}{
		{"subagent", WithExecutionContext(context.Background(), ExecutionContext{SessionID: "s1", AgentID: "main", Purpose: PurposeSubagent}), conv},
		{"other_session", WithExecutionContext(context.Background(), ExecutionContext{SessionID: "other", AgentID: "main", Purpose: PurposeMain}), conv},
		{"warming", WithCacheWarming(mainRequestCtx()), conv},
		{"other_conversation", mainRequestCtx(), conversation.NewManager()},
		{"no_context", context.Background(), conv},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client.mu.Lock()
			client.responses = append(client.responses, fakeResponse{events: []StreamEvent{StreamEnd{Usage: UsageInfo{InputTokens: 1}}}})
			client.mu.Unlock()
			events, errs := tracker.Client.Stream(tc.ctx, tc.conv, nil)
			drainStream(events, errs)
		})
	}
	if tracker.GetLatest() != nil {
		t.Fatal("non-main requests must not replace the latest snapshot")
	}
}

func TestTrackerCompactionInvalidates(t *testing.T) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	client := &fakeClient{warming: true}
	handlers := &recordingHandlers{}
	tracker := newTestTracker(client, conv, handlers)
	completeMainRequest(t, tracker, conv, client)
	ctx := WithExecutionContext(context.Background(), ExecutionContext{SessionID: "s1", AgentID: "main", Purpose: PurposeCompaction})
	events, errs := tracker.Client.Stream(ctx, conv, nil)
	drainStream(events, errs)
	if tracker.GetLatest() != nil {
		t.Fatal("compaction must clear the latest snapshot")
	}
	reasons := handlers.invalidations()
	if len(reasons) != 1 || reasons[0] != "compaction" {
		t.Fatalf("expected compaction invalidation, got %v", reasons)
	}
}

func TestTrackerControlInvalidations(t *testing.T) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	client := &fakeClient{warming: true, thinking: "high"}
	handlers := &recordingHandlers{}
	tracker := newTestTracker(client, conv, handlers)

	completeMainRequest(t, tracker, conv, client)
	tracker.Client.SetSystemPrompt("changed")
	if tracker.GetLatest() != nil {
		t.Fatal("system prompt change must clear latest")
	}

	completeMainRequest(t, tracker, conv, client)
	tracker.Client.(ThinkingLevelControl).SetThinkingLevel("off")
	if tracker.GetLatest() != nil {
		t.Fatal("thinking change must clear latest")
	}

	completeMainRequest(t, tracker, conv, client)
	tracker.Client.(MaxTokensSetter).SetMaxOutputTokens(4096)
	if tracker.GetLatest() != nil {
		t.Fatal("output change must clear latest")
	}

	reasons := handlers.invalidations()
	want := []string{"system_change", "thinking_change", "output_change"}
	if len(reasons) != len(want) {
		t.Fatalf("invalidations = %v, want %v", reasons, want)
	}
	for i, reason := range want {
		if reasons[i] != reason {
			t.Fatalf("invalidations = %v, want %v", reasons, want)
		}
	}
}

func TestTrackerFailedAndAborted(t *testing.T) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	client := &fakeClient{warming: true, responses: []fakeResponse{{err: errors.New("boom")}}}
	handlers := &recordingHandlers{}
	tracker := newTestTracker(client, conv, handlers)
	events, errs := tracker.Client.Stream(mainRequestCtx(), conv, nil)
	drainStream(events, errs)
	if tracker.GetLatest() != nil {
		t.Fatal("failed stream must not produce a latest snapshot")
	}
	if len(handlers.finishes) != 1 || handlers.finishes[0] != nil {
		t.Fatal("finish must report nil for a failed request")
	}

	ctx, cancel := context.WithCancel(mainRequestCtx())
	cancel()
	events, errs = tracker.Client.Stream(ctx, conv, nil)
	drainStream(events, errs)
	if tracker.GetLatest() != nil || tracker.Active() != 0 {
		t.Fatal("aborted request must not be tracked")
	}
}

func TestTrackerClearAndDispose(t *testing.T) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	client := &fakeClient{warming: true}
	tracker := newTestTracker(client, conv, nil)
	completeMainRequest(t, tracker, conv, client)
	tracker.Clear()
	if tracker.GetLatest() != nil {
		t.Fatal("Clear must drop the latest snapshot")
	}
	completeMainRequest(t, tracker, conv, client)
	tracker.Dispose()
	if tracker.GetLatest() != nil {
		t.Fatal("Dispose must drop the latest snapshot")
	}
}

func BenchmarkSnapshotWarmingRequest(b *testing.B) {
	conv := conversation.NewManager()
	for range 500 {
		conv.AddUserMessage("What changed?")
		conv.AddAssistantMessage("Saved the requested files.")
	}
	tools := []map[string]any{{"name": "ReadFile", "input_schema": map[string]any{"type": "object", "properties": map[string]any{"file_path": map[string]any{"type": "string"}}}}}
	for b.Loop() {
		if _, err := snapshotWarmingRequest(conv, tools, ReplayOptions{}, "prompt"); err != nil {
			b.Fatal(err)
		}
	}
}

func TestMissingUsageCannotConfirmCache(t *testing.T) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	client := &fakeClient{responses: []fakeResponse{{events: []StreamEvent{StreamEnd{StopReason: "end_turn", UsageMissing: true}}}}}
	tracker := newTestTracker(client, conv, nil)
	events, errs := tracker.Client.Stream(mainRequestCtx(), conv, nil)
	drainStream(events, errs)
	if tracker.GetObservation().UsageComplete || tracker.GetLatest().UsageComplete {
		t.Fatal("absent usage was treated as complete")
	}
}

func TestReplayPreservesRequestPrompt(t *testing.T) {
	for _, prompt := range []string{"override", ""} {
		conv := conversation.NewManager()
		conv.AddUserMessage("hello")
		client := &fakeClient{responses: []fakeResponse{{events: []StreamEvent{StreamEnd{StopReason: "end_turn"}}}}}
		tracker := newTestTracker(client, conv, nil)
		drainStream(tracker.Client.Stream(WithSystemPrompt(mainRequestCtx(), prompt), conv, nil))
		request := tracker.GetLatest()
		if request == nil || request.SystemPrompt != prompt || systemPromptFrom(applyReplayOptions(mainRequestCtx(), request.Options), "sys") != prompt {
			t.Fatalf("replay lost system prompt %q", prompt)
		}
	}
}

func TestWarmingRequestUsesBoundedDetachedJSON(t *testing.T) {
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")
	blocks := []map[string]any{{"type": "text", "text": "saved"}}
	conv.AddUserMessageBlocks(blocks)
	opts := ReplayOptions{SamplingParams: map[string]any{"stop": []any{"end"}}, MaxRetries: new(1)}
	tools := []map[string]any{{"name": "Before"}}
	request, err := snapshotWarmingRequest(conv, tools, opts, "prompt")
	if err != nil {
		t.Fatal(err)
	}
	tools[0]["name"] = "After"
	blocks[0]["text"] = "edited"
	if got := request.Conversation.GetMessages(); len(got) != 2 || got[0].Content != "hello" || got[1].ContentText() != "saved" {
		t.Fatal("snapshot lost or aliased messages")
	}
	*opts.MaxRetries = 3
	opts.SamplingParams["stop"].([]any)[0] = "other"
	if *request.Options.MaxRetries != 1 || request.Options.SamplingParams["stop"].([]any)[0] != "end" || request.Tools[0]["name"] != "Before" {
		t.Fatal("snapshot aliases the live request")
	}
	for _, key := range []string{"__proto__", "constructor", "prototype"} {
		tools[0]["input_schema"] = map[string]any{key: "invalid"}
		if _, err := snapshotWarmingRequest(conv, tools, opts, "prompt"); err == nil {
			t.Errorf("accepted unsafe key %s", key)
		}
	}
	conv.AddToolUseMessage("", "id", "ReadFile", map[string]any{"prototype": false})
	if _, err := snapshotWarmingRequest(conv, nil, opts, "prompt"); err == nil {
		t.Fatal("unsafe message accepted")
	}
}
