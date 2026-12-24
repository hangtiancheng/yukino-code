package agent

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

// prefsMock distinguishes compaction summary requests from main turns by the
// trailing summary instruction, and can fail scripted main calls.
type prefsMock struct {
	mu           sync.Mutex
	mainCalls    int
	summaryCalls int
	mainErrs     []error
}

func (m *prefsMock) SetSystemPrompt(string) {}

func (m *prefsMock) Stream(_ context.Context, conv *conversation.Manager, _ []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	msgs := conv.GetMessages()
	summary := len(msgs) > 0 && strings.HasPrefix(msgs[len(msgs)-1].Content, "You are summarizing a conversation")
	m.mu.Lock()
	var callErr error
	if summary {
		m.summaryCalls++
	} else {
		if m.mainCalls < len(m.mainErrs) {
			callErr = m.mainErrs[m.mainCalls]
		}
		m.mainCalls++
	}
	m.mu.Unlock()
	ch := make(chan llm.StreamEvent, 4)
	errCh := make(chan error, 1)
	switch {
	case callErr != nil:
		errCh <- callErr
	case summary:
		ch <- llm.TextDelta{Text: "<summary>checkpoint</summary>"}
		ch <- llm.StreamEnd{StopReason: "end_turn"}
	default:
		ch <- llm.TextDelta{Text: "ok"}
		ch <- llm.StreamEnd{StopReason: "end_turn"}
	}
	close(ch)
	close(errCh)
	return ch, errCh
}

func (m *prefsMock) counts() (main, summary int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mainCalls, m.summaryCalls
}

func userTexts(msgs []conversation.Message) []string {
	var out []string
	for _, msg := range msgs {
		if msg.Role == "user" && msg.Content != "" && !strings.HasPrefix(msg.Content, "<system-reminder>") {
			out = append(out, msg.Content)
		}
	}
	return out
}

func fillConversation(n int) *conversation.Manager {
	conv := conversation.NewManager()
	for i := 0; i < n; i++ {
		conv.AddUserMessage(strings.Repeat("x", 3500))
	}
	return conv
}

func bigConversation() *conversation.Manager {
	return fillConversation(10)
}

func TestPreferencesDefaultWhenUnset(t *testing.T) {
	ag := New(&mockClient{}, tools.NewRegistry(), "anthropic")
	if got := ag.Preferences(); !reflect.DeepEqual(got, config.DefaultRuntimePreferences()) {
		t.Fatalf("unset preferences = %+v, want defaults", got)
	}
	var zero Agent
	if got := zero.Preferences(); !reflect.DeepEqual(got, config.DefaultRuntimePreferences()) {
		t.Fatalf("zero-value preferences = %+v, want defaults", got)
	}
	custom := config.DefaultRuntimePreferences()
	custom.AutoCompaction, custom.AutoRetry = false, false
	custom.SteeringMode, custom.FollowUpMode = "one-at-a-time", "all"
	ag.SetPreferences(custom)
	if got := ag.Preferences(); !reflect.DeepEqual(got, custom) {
		t.Fatalf("stored preferences = %+v, want %+v", got, custom)
	}
}

func TestAutoCompactionDisabledSkipsCompact(t *testing.T) {
	client := &prefsMock{}
	ag := New(client, tools.NewRegistry(), "anthropic")
	ag.ContextWindow = 30000
	prefs := config.DefaultRuntimePreferences()
	prefs.AutoCompaction = false
	ag.SetPreferences(prefs)
	conv := bigConversation()
	events := collectEvents(ag.Run(context.Background(), conv))
	for _, ev := range events {
		if _, ok := ev.(CompactEvent); ok {
			t.Fatalf("auto-compaction ran while disabled: %+v", ev)
		}
	}
	main, summary := client.counts()
	if main != 1 || summary != 0 {
		t.Fatalf("calls = main %d summary %d, want 1/0", main, summary)
	}
	if convHasUserContaining(conv, "compacted into the following summary") {
		t.Fatal("conversation was compacted while auto-compaction disabled")
	}
	if len(userTexts(conv.GetMessages())) < 10 {
		t.Fatal("original messages lost without compaction")
	}
}

func TestAutoCompactionEnabledCompactsAtThreshold(t *testing.T) {
	client := &prefsMock{}
	ag := New(client, tools.NewRegistry(), "anthropic")
	ag.ContextWindow = 30000
	conv := bigConversation()
	events := collectEvents(ag.Run(context.Background(), conv))
	compacts := 0
	for _, ev := range events {
		if _, ok := ev.(CompactEvent); ok {
			compacts++
		}
	}
	main, summary := client.counts()
	if compacts != 1 || main != 1 || summary != 1 {
		t.Fatalf("compacts=%d main=%d summary=%d, want 1/1/1", compacts, main, summary)
	}
	if !convHasUserContaining(conv, "compacted into the following summary") {
		t.Fatal("default preferences must keep auto-compaction active")
	}
}

func TestAutoCompactionDisabledSurfacesContextTooLong(t *testing.T) {
	client := &prefsMock{mainErrs: []error{&llm.ContextTooLongError{Message: "prompt is too long"}}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	ag.ContextWindow = 30000
	prefs := config.DefaultRuntimePreferences()
	prefs.AutoCompaction = false
	ag.SetPreferences(prefs)
	conv := bigConversation()
	events := collectEvents(ag.Run(context.Background(), conv))
	sawError := false
	for _, ev := range events {
		switch ev.(type) {
		case CompactEvent:
			t.Fatal("force-compaction ran while auto-compaction disabled")
		case ErrorEvent:
			sawError = true
		}
	}
	main, summary := client.counts()
	if !sawError || main != 1 || summary != 0 {
		t.Fatalf("sawError=%v main=%d summary=%d, want error with 1/0 calls", sawError, main, summary)
	}
}

func TestAutoCompactionEnabledRecoversContextTooLong(t *testing.T) {
	client := &prefsMock{mainErrs: []error{&llm.ContextTooLongError{Message: "prompt is too long"}}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	ag.ContextWindow = 30000
	// Below the auto threshold so the too-long failure exercises the
	// force-compact recovery path rather than the threshold trigger.
	conv := fillConversation(7)
	events := collectEvents(ag.Run(context.Background(), conv))
	recovered := false
	for _, ev := range events {
		if e, ok := ev.(CompactEvent); ok && strings.HasPrefix(e.Message, "Auto-compacted due to context length:") {
			recovered = true
		}
	}
	main, summary := client.counts()
	if !recovered || main != 2 || summary != 1 {
		t.Fatalf("recovered=%v main=%d summary=%d, want recovery with 2/1 calls", recovered, main, summary)
	}
}

func TestSteeringOneAtATimeDeliversSinglePerTurn(t *testing.T) {
	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			if texts := userTexts(msgs); texts[len(texts)-1] != "first" || len(texts) != 2 {
				t.Errorf("one-at-a-time delivered more than one steering message: %v", texts)
			}
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			if texts := userTexts(msgs); texts[len(texts)-1] != "second" {
				t.Errorf("second steering turn missing: %v", texts)
			}
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
	}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	prefs := config.DefaultRuntimePreferences()
	prefs.SteeringMode = "one-at-a-time"
	ag.SetPreferences(prefs)
	ag.Steer("first", steeringInput("first"))
	ag.Steer("second", steeringInput("second"))
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	events := collectEvents(ag.Run(context.Background(), conv))
	var delivered []string
	for _, ev := range events {
		if e, ok := ev.(SteeringDelivered); ok {
			delivered = append(delivered, e.Text)
		}
	}
	if client.callIdx != 3 || !reflect.DeepEqual(delivered, []string{"first", "second"}) {
		t.Fatalf("calls=%d delivered=%v, want 3 calls delivering one per turn", client.callIdx, delivered)
	}
	if len(ag.DrainSteering()) != 0 {
		t.Fatal("steering queue not drained")
	}
}

func TestSteeringAllDeliversWholeBatch(t *testing.T) {
	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			texts := userTexts(msgs)
			if len(texts) != 3 || texts[1] != "first" || texts[2] != "second" {
				t.Errorf("default steering mode must deliver the whole batch: %v", texts)
			}
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
	}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	ag.Steer("first", steeringInput("first"))
	ag.Steer("second", steeringInput("second"))
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	events := collectEvents(ag.Run(context.Background(), conv))
	delivered := 0
	for _, ev := range events {
		if _, ok := ev.(SteeringDelivered); ok {
			delivered++
		}
	}
	if client.callIdx != 2 || delivered != 2 {
		t.Fatalf("calls=%d delivered=%d, want 2 calls after one batch delivery", client.callIdx, delivered)
	}
}

func TestFollowUpOneAtATimeDeliversSinglePerBoundary(t *testing.T) {
	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			if texts := userTexts(msgs); texts[len(texts)-1] != "f1" || len(texts) != 2 {
				t.Errorf("default follow-up mode must deliver one per boundary: %v", texts)
			}
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			if texts := userTexts(msgs); texts[len(texts)-1] != "f2" {
				t.Errorf("second follow-up turn missing: %v", texts)
			}
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
	}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	ag.QueueFollowUp("f1", steeringInput("f1"))
	ag.QueueFollowUp("f2", steeringInput("f2"))
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	events := collectEvents(ag.Run(context.Background(), conv))
	var delivered []string
	for _, ev := range events {
		if e, ok := ev.(FollowUpDelivered); ok {
			delivered = append(delivered, e.Text)
		}
	}
	if client.callIdx != 3 || !reflect.DeepEqual(delivered, []string{"f1", "f2"}) {
		t.Fatalf("calls=%d delivered=%v, want 3 calls delivering one follow-up per boundary", client.callIdx, delivered)
	}
	if ag.hasFollowUps() || !ag.NoPendingFollowUps() {
		t.Fatal("follow-up queue not drained")
	}
}

func TestFollowUpAllBatchesIntoNextTurn(t *testing.T) {
	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			texts := userTexts(msgs)
			if len(texts) != 3 || texts[1] != "f1" || texts[2] != "f2" {
				t.Errorf("follow-up all mode must batch into the next turn: %v", texts)
			}
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
	}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	prefs := config.DefaultRuntimePreferences()
	prefs.FollowUpMode = "all"
	ag.SetPreferences(prefs)
	ag.QueueFollowUp("f1", steeringInput("f1"))
	ag.QueueFollowUp("f2", steeringInput("f2"))
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	events := collectEvents(ag.Run(context.Background(), conv))
	delivered := 0
	for _, ev := range events {
		if _, ok := ev.(FollowUpDelivered); ok {
			delivered++
		}
	}
	if client.callIdx != 2 || delivered != 2 {
		t.Fatalf("calls=%d delivered=%d, want 2 calls after one batched delivery", client.callIdx, delivered)
	}
}

func TestFollowUpsWaitForRunCompletionNotToolBoundary(t *testing.T) {
	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	client.handlers = []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			ag.QueueFollowUp("later", steeringInput("later"))
			return []llm.StreamEvent{llm.ToolCallComplete{ToolID: "echo", ToolName: "Echo"}, llm.StreamEnd{StopReason: "tool_use"}}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			if len(msgs[len(msgs)-1].ToolResults) != 1 {
				t.Error("follow-up injected at the tool-result boundary")
			}
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			if texts := userTexts(msgs); texts[len(texts)-1] != "later" {
				t.Errorf("follow-up not delivered at run completion: %v", texts)
			}
			return []llm.StreamEvent{llm.StreamEnd{StopReason: "end_turn"}}
		},
	}
	ag.Registry.Register(&mockTool{name: "Echo", result: "echoed"})
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	events := collectEvents(ag.Run(context.Background(), conv))
	turns, turnsAtDelivery := 0, -1
	for _, ev := range events {
		switch ev.(type) {
		case TurnComplete:
			turns++
		case FollowUpDelivered:
			turnsAtDelivery = turns
		}
	}
	if client.callIdx != 3 || turns != 3 || turnsAtDelivery != 2 {
		t.Fatalf("calls=%d turns=%d turnsAtDelivery=%d, want delivery only after the final turn", client.callIdx, turns, turnsAtDelivery)
	}
}

func TestDrainFollowUpsBatchingAndGoalGate(t *testing.T) {
	ag := New(&mockClient{}, tools.NewRegistry(), "anthropic")
	ag.QueueFollowUp("a", steeringInput("a"))
	second, _ := ag.QueueFollowUp("b", steeringInput("b"))
	ag.QueueFollowUp("c", steeringInput("c"))
	if ag.NoPendingFollowUps() {
		t.Fatal("queued follow-ups must block goal continuation")
	}
	batch := ag.DrainFollowUps()
	if len(batch) != 1 || batch[0].Text != "a" {
		t.Fatalf("default drain = %+v, want single message", batch)
	}
	if !ag.RemoveFollowUp(second.ID) || ag.RemoveFollowUp(second.ID) {
		t.Fatal("follow-up recall must remove exactly once")
	}
	prefs := config.DefaultRuntimePreferences()
	prefs.FollowUpMode = "all"
	ag.SetPreferences(prefs)
	batch = ag.DrainFollowUps()
	if len(batch) != 1 || batch[0].Text != "c" || ag.hasFollowUps() {
		t.Fatalf("all-mode drain = %+v, want the remaining message", batch)
	}
	if !ag.NoPendingFollowUps() {
		t.Fatal("drained queue must unblock goal continuation")
	}
	ag.SetPendingFollowUps(2)
	if ag.NoPendingFollowUps() {
		t.Fatal("external follow-up depth must still block goal continuation")
	}
	ag.SetPendingFollowUps(0)
	if !ag.NoPendingFollowUps() {
		t.Fatal("zero depth must unblock goal continuation")
	}
}

func TestAutoRetryDisabledSkipsRetry(t *testing.T) {
	client := &prefsMock{mainErrs: []error{&llm.ServerError{Message: "boom", RetryAfter: "0"}}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	prefs := config.DefaultRuntimePreferences()
	prefs.AutoRetry = false
	ag.SetPreferences(prefs)
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	events := collectEvents(ag.Run(context.Background(), conv))
	sawError := false
	for _, ev := range events {
		switch ev.(type) {
		case RetryEvent:
			t.Fatal("retried while auto-retry disabled")
		case ErrorEvent:
			sawError = true
		}
	}
	main, _ := client.counts()
	if !sawError || main != 1 {
		t.Fatalf("sawError=%v calls=%d, want a surfaced error with zero retries", sawError, main)
	}
}

func TestAutoRetryEnabledRetriesTransientFailure(t *testing.T) {
	client := &prefsMock{mainErrs: []error{&llm.ServerError{Message: "boom", RetryAfter: "0"}}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	events := collectEvents(ag.Run(context.Background(), conv))
	retries, completed := 0, false
	for _, ev := range events {
		switch e := ev.(type) {
		case RetryEvent:
			retries++
		case LoopComplete:
			completed = e.StopReason == "end_turn"
		case ErrorEvent:
			t.Fatalf("default preferences must retry transient failures: %s", e.Message)
		}
	}
	main, _ := client.counts()
	if retries != 1 || !completed || main != 2 {
		t.Fatalf("retries=%d completed=%v calls=%d, want one retry then completion", retries, completed, main)
	}
}

func TestAutoRetryToggleAbortsRetryWait(t *testing.T) {
	client := &prefsMock{mainErrs: []error{&llm.ServerError{Message: "boom", RetryAfter: "30"}}}
	ag := New(client, tools.NewRegistry(), "anthropic")
	conv := conversation.NewManager()
	conv.AddUserMessage("hi")
	events := ag.Run(context.Background(), conv)
	deadline := time.After(5 * time.Second)
	sawRetry, aborted := false, false
	for !aborted {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatalf("run ended before the retry wait was aborted (sawRetry=%v)", sawRetry)
			}
			switch e := ev.(type) {
			case RetryEvent:
				sawRetry = true
				prefs := ag.Preferences()
				prefs.AutoRetry = false
				ag.SetPreferences(prefs)
			case LoopComplete:
				if !sawRetry || e.StopReason != "retry_aborted" {
					t.Fatalf("unexpected loop complete: %+v (sawRetry=%v)", e, sawRetry)
				}
				aborted = true
			case ErrorEvent:
				t.Fatalf("retry abort surfaced as error: %s", e.Message)
			}
		case <-deadline:
			t.Fatal("disabling auto-retry did not abort the in-flight retry wait")
		}
	}
	main, _ := client.counts()
	if main != 1 {
		t.Fatalf("calls=%d, want zero retries after the abort", main)
	}
}
