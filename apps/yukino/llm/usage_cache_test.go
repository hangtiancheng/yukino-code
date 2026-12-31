package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

func TestAnthropicUsageCacheParse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		io.WriteString(w, "event: message_start\n")
		io.WriteString(w, `data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"test","stop_reason":null,"usage":{"input_tokens":120,"output_tokens":1,"cache_read_input_tokens":5000,"cache_creation_input_tokens":200}}}`+"\n\n")
		io.WriteString(w, "event: content_block_start\n")
		io.WriteString(w, `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`+"\n\n")
		io.WriteString(w, "event: content_block_delta\n")
		io.WriteString(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`+"\n\n")
		io.WriteString(w, "event: content_block_stop\n")
		io.WriteString(w, `data: {"type":"content_block_stop","index":0}`+"\n\n")
		io.WriteString(w, "event: message_delta\n")
		io.WriteString(w, `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":42}}`+"\n\n")
		io.WriteString(w, "event: message_stop\n")
		io.WriteString(w, `data: {"type":"message_stop"}`+"\n\n")
	}))
	defer srv.Close()

	client, _ := newAnthropicClient(&config.ProviderConfig{
		BaseURL: srv.URL, APIKey: "k", Model: "claude-sonnet-4-6",
	}, "sys")
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")

	events, errs := client.Stream(context.Background(), conv, nil)
	var end *StreamEnd
	for ev := range events {
		if e, ok := ev.(StreamEnd); ok {
			end = &e
		}
	}
	select {
	case err := <-errs:
		if err != nil {
			t.Fatalf("stream error: %v", err)
		}
	default:
	}

	if end == nil {
		t.Fatal("no StreamEnd event received")
	}
	if end.Usage.InputTokens != 120 {
		t.Errorf("InputTokens = %d, want 120", end.Usage.InputTokens)
	}
	if end.Usage.OutputTokens != 42 {
		t.Errorf("OutputTokens = %d, want 42", end.Usage.OutputTokens)
	}
	if end.Usage.CacheReadTokens != 5000 {
		t.Errorf("CacheReadTokens = %d, want 5000", end.Usage.CacheReadTokens)
	}
	if end.Usage.CacheCreationTokens != 200 {
		t.Errorf("CacheCreationTokens = %d, want 200", end.Usage.CacheCreationTokens)
	}
}

func TestOpenAIUsageSnapshots(t *testing.T) {
	for _, protocol := range []string{"openai", "openai-compat"} {
		t.Run(protocol, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				if protocol == "openai" {
					io.WriteString(w, `data: {"type":"response.completed","response":{"id":"response","status":"completed","usage":{"input_tokens":12,"output_tokens":5,"input_tokens_details":{"cached_tokens":8},"output_tokens_details":{"reasoning_tokens":3}}}}`+"\n\n")
				} else {
					io.WriteString(w, `data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`+"\n\n")
					io.WriteString(w, `data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":8},"completion_tokens_details":{"reasoning_tokens":3}}}`+"\n\ndata: [DONE]\n\n")
				}
			}))
			defer server.Close()
			client, err := NewClient(testProvider(protocol, server.URL, nil), "system")
			if err != nil {
				t.Fatal(err)
			}
			conv := conversation.NewManager()
			conv.AddUserMessage("hello")
			events, errs := client.Stream(t.Context(), conv, nil)
			snapshot, done := false, false
			for event := range events {
				switch e := event.(type) {
				case UsageSnapshot:
					u := e.Usage
					snapshot = u.InputTokens == 4 && u.OutputTokens == 5 && u.CacheReadTokens == 8 && u.ReasoningTokens != nil && *u.ReasoningTokens == 3
				case StreamEnd:
					done = snapshot && !e.UsageMissing && e.Usage.InputTokens == 4
				}
			}
			for err := range errs {
				if err != nil {
					t.Fatal(err)
				}
			}
			if !done {
				t.Fatal("missing normalized usage before stream completion")
			}
		})
	}
}
