package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

var discoveryProtocols = []string{"anthropic", "openai", "openai-compat"}

func TestModelListURL(t *testing.T) {
	for _, protocol := range discoveryProtocols {
		check := func(base, want string) {
			t.Run(protocol+"/"+base, func(t *testing.T) {
				if got := ModelListURL(protocol, base); got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
			})
		}
		const host = "https://provider.example"
		for _, path := range []string{"", "/", "/v1", "/v1/", "/v1/messages", "/v1/responses/", "/v1/chat/completions", "/v1/completions", "/v1/models", "/messages", "/responses", "/chat/completions"} {
			check(host+path, host+"/v1/models")
		}
		for _, path := range []string{"/v1", "/v1/messages", "/v1/responses", "/v1/chat/completions/"} {
			check(host+"/gateway/team"+path, host+"/gateway/team/v1/models")
		}
		endpoint := "http://localhost:8080/proxy/team"
		if protocol == "anthropic" {
			endpoint += "/v1"
		}
		check("http://localhost:8080/proxy/team/", endpoint+"/models")
		check(" "+host+"/v1/responses?stream=true#fragment ", host+"/v1/models")
		check(host+"/a%2Fb/v1/messages?", host+"/a%2Fb/v1/models")
		for _, invalid := range []string{"", "not a url", "/v1", "ftp://host", "file:///tmp/models", "wss://host", "https://user:pass@host", "https:///v1"} {
			check(invalid, "")
		}
	}
}

type catalogTransport func(*http.Request) (*http.Response, error)

func (f catalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func catalogResponse(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
}
func catalogConfig() DiscoveryConfig {
	return DiscoveryConfig{"anthropic", "https://provider.example", "secret-key"}
}

func TestDiscoverModelsAuthentication(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "env")
	t.Setenv("OPENAI_API_KEY", "env")
	for _, protocol := range discoveryProtocols {
		for _, key := range []string{" secret-key ", ""} {
			t.Run(fmt.Sprintf("%s/credential=%t", protocol, key != ""), func(t *testing.T) {
				cfg := catalogConfig()
				cfg.Protocol = protocol
				cfg.APIKey = key
				calls := 0
				models, err := discoverModels(t.Context(), cfg, catalogTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Method != "GET" || r.URL.String() != "https://provider.example/v1/models" || r.Header.Get("Accept") != "application/json" {
						t.Fatal(r)
					}
					var auth, version, apiKey string
					if protocol == "anthropic" {
						version = "2023-06-01"
						apiKey = strings.TrimSpace(key)
					} else if key != "" {
						auth = "Bearer secret-key"
					}
					if r.Header.Get("Authorization") != auth || r.Header.Get("anthropic-version") != version || r.Header.Get("x-api-key") != apiKey {
						t.Fatal("unexpected authentication headers")
					}
					return catalogResponse(`{"data":[],"has_more":false,"last_id":null}`), nil
				}))
				if err != nil || models == nil || len(models) != 0 || calls != 1 {
					t.Fatal(models, err, calls)
				}
			})
		}
	}
}

func TestDiscoverModelsCatalog(t *testing.T) {
	for _, tc := range []struct {
		name, protocol string
		pages          []string
		want           []DiscoveredModel
	}{
		{"metadata", "anthropic", []string{`{"data":[{"id":" a ","display_name":"A","capabilities":["thinking"]},{"id":"b","name":"B"},{"id":"a","name":"duplicate"},{"id":"unknown"}]}`}, []DiscoveredModel{{ID: "a", DisplayName: "A"}, {ID: "b", Name: "B"}, {ID: "unknown"}}},
		{"empty", "anthropic", []string{`{"data":[]}`}, []DiscoveredModel{}},
		{"pagination", "anthropic", []string{`{"data":[{"id":"a"}],"has_more":true,"last_id":"a/b & c"}`, `{"data":[{"id":"a"},{"id":"b"}],"has_more":true,"last_id":"b"}`, `{"data":[{"id":"c"}],"has_more":false,"last_id":"c"}`}, []DiscoveredModel{{ID: "a"}, {ID: "b"}, {ID: "c"}}},
		{"no pagination", "openai", []string{`{"data":[{"id":"a"}],"has_more":true,"last_id":"a"}`}, []DiscoveredModel{{ID: "a"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := catalogConfig()
			cfg.Protocol = tc.protocol
			calls := 0
			models, err := discoverModels(t.Context(), cfg, catalogTransport(func(r *http.Request) (*http.Response, error) {
				if calls >= len(tc.pages) || r.URL.RawQuery != []string{"", "after_id=a%2Fb+%26+c", "after_id=b"}[calls] {
					t.Fatal(r.URL)
				}
				calls++
				return catalogResponse(tc.pages[calls-1]), nil
			}))
			if err != nil || calls != len(tc.pages) || models == nil || !slices.Equal(models, tc.want) {
				t.Fatal(models, err, calls)
			}
		})
	}
}

func TestDiscoverModelsFailures(t *testing.T) {
	check := func(t *testing.T, rt catalogTransport) {
		t.Helper()
		models, err := discoverModels(t.Context(), catalogConfig(), rt)
		if models != nil || err == nil || err.Error() != "Model discovery failed" {
			t.Fatal(models, err)
		}
	}
	for _, body := range []string{"null", "{}", `{"data":null}`, `{"data":[{}]}`, `{"data":[{"id":1}]}`, `{"data":[{"id":" "}]}`, `{"data":[{"id":"a","display_name":1}]}`, `{"data":[{"id":"a","name":null}]}`, `{"data":[],"has_more":"true"}`, `{"data":[],"last_id":123}`, `{"data":[],"has_more":null}`, `{"data":[],"last_id":" "}`, "secret-key not JSON"} {
		t.Run(body, func(t *testing.T) {
			check(t, func(*http.Request) (*http.Response, error) { return catalogResponse(body), nil })
		})
	}
	for _, status := range []int{301, 401, 403, 404, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			body := strings.NewReader("sensitive error body")
			calls := 0
			check(t, func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://redirect.example"}}, Body: io.NopCloser(body)}, nil
			})
			if calls != 1 || int64(body.Len()) != body.Size() {
				t.Fatal("redirect followed or error body consumed")
			}
		})
	}
	t.Run("network", func(t *testing.T) {
		check(t, func(*http.Request) (*http.Response, error) {
			return nil, errors.New("secret-key at https://private.example")
		})
	})
	t.Run("invalid URL", func(t *testing.T) {
		cfg := catalogConfig()
		cfg.BaseURL = "file:///tmp/private"
		_, err := discoverModels(t.Context(), cfg, catalogTransport(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected fetch"); return nil, nil }))
		if err == nil || !strings.Contains(err.Error(), "HTTP(S)") {
			t.Fatal(err)
		}
	})
	for _, tc := range []struct {
		cursor string
		limit  int
	}{{"", 1}, {`,"last_id":null`, 1}, {`,"last_id":""`, 1}, {`,"last_id":"a"`, 2}, {"unique", 10}} {
		t.Run("cursor"+tc.cursor, func(t *testing.T) {
			calls := 0
			check(t, func(*http.Request) (*http.Response, error) {
				calls++
				cursor := tc.cursor
				if cursor == "unique" {
					cursor = fmt.Sprintf(`,"last_id":"%d"`, calls)
				}
				return catalogResponse(`{"data":[{"id":"a"}],"has_more":true` + cursor + "}"), nil
			})
			if calls != tc.limit {
				t.Fatal(calls)
			}
		})
	}
}

func TestDiscoverModelsCancellation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		requests int
	}{{"before", 0}, {"in flight", 1}, {"timeout", 1}, {"pagination", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tc.requests == 0 {
					cancel()
				}
				start := time.Now()
				calls := 0
				got, err := discoverModels(ctx, catalogConfig(), catalogTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					if calls < tc.requests {
						return catalogResponse(`{"data":[{"id":"a"}],"has_more":true,"last_id":"a"}`), nil
					}
					if tc.name != "timeout" {
						cancel()
					}
					<-r.Context().Done()
					return nil, r.Context().Err()
				}))
				if tc.name == "timeout" && time.Since(start) != 5*time.Second {
					t.Fatal(time.Since(start))
				}
				if got != nil || calls != tc.requests || err == nil || err.Error() != "Model discovery cancelled or timed out" {
					t.Fatal(got, calls, err)
				}
			})
		})
	}
}
