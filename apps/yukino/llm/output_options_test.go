package llm

import (
	"context"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

func TestOutputLimitIsScopedToOneRequest(t *testing.T) {
	for _, protocol := range []string{"anthropic", "openai", "openai-compat"} {
		t.Run(protocol, func(t *testing.T) {
			server := newCaptureServer(t, protocol)
			client, err := NewClient(testProvider(protocol, server.srv.URL, nil), "system")
			if err != nil {
				t.Fatal(err)
			}
			original := client.(OutputBudgetProvider).GetOutputBudget()
			conv := conversation.NewManager()
			conv.AddUserMessage("request")
			events, errs := client.Stream(WithMaxOutputTokens(context.Background(), 2048), conv, nil)
			for range events {
			}
			for err := range errs {
				if err != nil {
					t.Fatal(err)
				}
			}
			field := "max_tokens"
			if protocol == "openai" {
				field = "max_output_tokens"
			}
			if protocol == "openai-compat" {
				field = "max_completion_tokens"
			}
			if got := server.last(t)[field]; got != float64(2048) {
				t.Fatalf("request output limit = %v", got)
			}
			if got := client.(OutputBudgetProvider).GetOutputBudget(); got != original {
				t.Fatalf("request changed shared client: %+v -> %+v", original, got)
			}
			server.request(t, client)
			if got := server.last(t)[field]; got != float64(original.MaxOutputTokens) {
				t.Fatalf("request override leaked into next call: %v", got)
			}
		})
	}
}

func TestWithMaxRetriesScopedToContext(t *testing.T) {
	ctx := context.Background()
	if _, ok := maxRetries(ctx); ok {
		t.Fatal("expected no maxRetries override on a bare context")
	}
	ctx = WithMaxRetries(ctx, 0)
	retries, ok := maxRetries(ctx)
	if !ok || retries != 0 {
		t.Fatalf("maxRetries = %d, %v; want 0, true", retries, ok)
	}
	// A non-zero override round-trips too.
	if retries, ok := maxRetries(WithMaxRetries(context.Background(), 5)); !ok || retries != 5 {
		t.Fatalf("maxRetries = %d, %v; want 5, true", retries, ok)
	}
}

func TestSamplingAndWarmingRequests(t *testing.T) {
	for _, protocol := range []string{"anthropic", "openai", "openai-compat"} {
		t.Run(protocol, func(t *testing.T) {
			server := newCaptureServer(t, protocol)
			p := testProvider(protocol, server.srv.URL, nil)
			p.SamplingParams = map[string]any{"temperature": 0.5, "top_k": 10, "vendor.key": true, "model": "override"}
			p.Thinking = "max"
			p.ThinkingLevelMap = map[string]config.LevelOverride{"max": {Null: true}}
			p.SamplingParamsByThinkingLevel = map[string]map[string]any{"xhigh": {"temperature": 0.7, "top_k": 20}, "off": {"temperature": 0.2}}
			client, err := NewClient(p, "system")
			if err != nil {
				t.Fatal(err)
			}
			request := func(ctx context.Context) map[string]any {
				conv := conversation.NewManager()
				conv.AddUserMessage("sample")
				events, errs := client.Stream(ctx, conv, nil)
				for range events {
				}
				for err := range errs {
					if err != nil {
						t.Fatal(err)
					}
				}
				return server.last(t)
			}
			normal := request(WithSamplingParams(t.Context(), map[string]any{"top_k": 80, "stop": nil}))
			warm := request(WithCacheWarming(t.Context()))
			if protocol == "anthropic" {
				if normal["temperature"] != nil || normal["top_k"] != nil || normal["model"] != p.Model || warm["thinking"].(map[string]any)["type"] != "disabled" || warm["tool_choice"].(map[string]any)["type"] != "none" {
					t.Fatal(normal, warm)
				}
				return
			}
			if stop, ok := normal["stop"]; !ok || stop != nil || normal["model"] != "override" || normal["vendor.key"] != true || normal["temperature"] != 0.7 || normal["top_k"] != float64(80) {
				t.Fatal(normal)
			}
			if warm["temperature"] != 0.2 || warm["store"] != false || warm["tool_choice"] != "none" || warm["top_k"] != float64(10) {
				t.Fatal(warm)
			}
			if got := request(t.Context()); got["top_k"] != float64(20) || got["temperature"] != 0.7 {
				t.Fatal(got)
			}
		})
	}
}
