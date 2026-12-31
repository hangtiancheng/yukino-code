package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tests/interop"
)

func TestProviderCacheRequests(t *testing.T) {
	for _, protocol := range []string{"anthropic", "openai", "openai-compat"} {
		for _, mode := range []string{"off", "short", "long"} {
			t.Run(protocol+"-"+mode, func(t *testing.T) {
				requests := make(chan map[string]any, 1)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var req map[string]any
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Error(err)
					}
					requests <- req
					w.Header().Set("Content-Type", "text/event-stream")
				}))
				defer server.Close()
				mapping, short, long := "openai_retention", 300, 86400
				if protocol == "anthropic" {
					mapping, long = "anthropic_ephemeral", 3600
				}
				n := 0
				p := &config.ProviderConfig{Name: "test", APIKey: "fixture", Protocol: protocol, BaseURL: server.URL, Model: "test", Cache: &config.ProviderCache{Mode: mode, Capabilities: &config.CacheCapabilities{Verified: true, Mapping: mapping, Short: &config.CacheWindow{TTLSeconds: short, MinTokens: &n}, Long: &config.CacheWindow{TTLSeconds: long, MinTokens: &n}}}}
				client, err := NewClient(p, "system")
				if err != nil {
					t.Fatal(err)
				}
				conv := conversation.NewManager()
				conv.AddUserMessage("hello")
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				ctx = WithCacheScope(ctx, "project", "branch")
				events, errs := client.Stream(ctx, conv, nil)
				for range events {
				}
				for range errs {
				}
				select {
				case req := <-requests:
					if protocol == "anthropic" {
						system := req["system"].([]any)[0].(map[string]any)
						control, _ := system["cache_control"].(map[string]any)
						if mode == "off" && control != nil || mode == "short" && control["ttl"] != "5m" || mode == "long" && control["ttl"] != "1h" {
							t.Fatal(system)
						}
					} else {
						key, _ := req["prompt_cache_key"].(string)
						retention, _ := req["prompt_cache_retention"].(string)
						if mode == "off" && (key != "" || retention != "") || mode != "off" && len(key) != 64 || mode == "long" && retention != "24h" || mode == "short" && retention != "in_memory" {
							t.Fatal(req)
						}
					}
				default:
					t.Fatal("missing request")
				}
			})
		}
	}
}

func TestCacheIdentityContracts(t *testing.T) {
	var contracts []struct {
		InteractionMode, Mode string
		Protocols             map[string][]map[string]any
		Identities            map[string]string
	}
	interop.Run(t, "../tests/check-tools.ts", &contracts)
	count := 0
	for _, c := range contracts {
		for provider, schemas := range c.Protocols {
			got := cacheIdentityHash(provider, "https://example.org", "m", "雪 & <text>\u2028", schemas, c.InteractionMode, c.Mode)
			if got == "" || got != c.Identities[provider] {
				t.Errorf("%s/%s/%s: cache identity mismatch", c.InteractionMode, c.Mode, provider)
			}
			count++
		}
	}
	if count != 18 {
		t.Fatalf("expected 18 cache identities, got %d", count)
	}
	t.Logf("%d registry and provider cache identities", count)
}
