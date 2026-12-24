package remote

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func TestAuthProbe(t *testing.T) {
	server := &Server{accessToken: "secret-token"}
	for _, test := range []struct {
		name   string
		method string
		target string
		origin string
		want   int
	}{
		{"HEAD probe", http.MethodHead, "/auth?token=secret-token", "", http.StatusNoContent},
		{"valid token", http.MethodGet, "/auth?token=secret-token", "", http.StatusNoContent},
		{"missing token", http.MethodGet, "/auth", "", http.StatusUnauthorized},
		{"wrong token", http.MethodGet, "/auth?token=nope", "", http.StatusUnauthorized},
		{"bad origin", http.MethodGet, "/auth?token=secret-token", "http://evil.com", http.StatusForbidden},
		{"non-get", http.MethodPost, "/auth?token=secret-token", "", http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.target, nil)
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			response := httptest.NewRecorder()
			server.handleAuth(response, request)
			if response.Code != test.want {
				t.Fatalf("status = %d, want %d", response.Code, test.want)
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestProviderSaveValidation(t *testing.T) {
	valid := map[string]any{
		"name": "p", "protocol": "openai", "base_url": "https://api.example.com/v1",
		"api_key": "sk-x", "model": "gpt",
	}
	encode := func(data map[string]any) []byte {
		raw, _ := json.Marshal(map[string]any{"type": "provider_save", "data": data})
		return raw
	}
	if _, ok := parseClientMessage(encode(valid)); !ok {
		t.Fatal("valid provider_save rejected")
	}
	for _, mutate := range []func(map[string]any){
		func(d map[string]any) { d["name"] = "  " },
		func(d map[string]any) { delete(d, "api_key") },
		func(d map[string]any) { d["api_key"] = "" },
		func(d map[string]any) { d["model"] = "" },
		func(d map[string]any) { d["base_url"] = "ftp://x.com" },
		func(d map[string]any) { d["base_url"] = "not a url" },
	} {
		data := map[string]any{}
		for k, v := range valid {
			data[k] = v
		}
		mutate(data)
		if _, ok := parseClientMessage(encode(data)); ok {
			t.Fatalf("invalid provider_save accepted: %#v", data)
		}
	}
}

func TestFirstProviderStartsRemoteAgent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	defer storage.CloseDatabase()
	s := NewServer(nil, nil, nil, "", false, 0, nil, false)
	defer s.Stop()
	s.SetProjectTrust(&config.AppConfig{EnableMemory: new(false)}, mustGetwd(), "", bootstrap.ProjectTrustOptions{})
	if _, err := s.initializeAgent(); err == nil {
		t.Fatal("expected deferred initialization")
	}
	s.handleProviderSave(map[string]any{"name": "first", "base_url": "https://example.invalid/v1", "protocol": "openai", "api_key": "test", "model": "test"})
	if s.ag == nil || s.activeProvider().Name != "first" || s.sessionID == "" {
		t.Fatal("first provider did not create a session")
	}
}
