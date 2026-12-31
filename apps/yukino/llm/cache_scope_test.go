package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

func TestAnthropicCacheMarkingRequiresIdentity(t *testing.T) {
	requests := make(chan map[string]any, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		requests <- req
		w.Header().Set("Content-Type", "text/event-stream")
	}))
	defer server.Close()
	minTokens := 0
	provider := &config.ProviderConfig{
		Name: "test", APIKey: "fixture", Protocol: "anthropic", BaseURL: server.URL, Model: "test",
		Cache: &config.ProviderCache{Mode: "short", Capabilities: &config.CacheCapabilities{
			Verified: true, Mapping: "anthropic_ephemeral",
			Short: &config.CacheWindow{TTLSeconds: 300, MinTokens: &minTokens},
		}},
	}
	client, err := newAnthropicClient(provider, "sys")
	if err != nil {
		t.Fatal(err)
	}
	conv := conversation.NewManager()
	conv.AddUserMessage("hello")

	drain := func(ctx context.Context) {
		events, errs := client.Stream(ctx, conv, nil)
		drainStream(events, errs)
	}
	drain(context.Background())
	req := <-requests
	system := req["system"].([]any)[0].(map[string]any)
	if _, ok := system["cache_control"]; ok {
		t.Fatalf("cache_control must be absent without a cache identity: %v", system)
	}

	drain(WithCacheScope(context.Background(), "project", "branch"))
	req = <-requests
	system = req["system"].([]any)[0].(map[string]any)
	control, ok := system["cache_control"].(map[string]any)
	if !ok || control["ttl"] != "5m" {
		t.Fatalf("cache_control must be present with a cache scope: %v", system)
	}
}
