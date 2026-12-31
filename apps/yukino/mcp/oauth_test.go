package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func isolateStorage(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Cleanup(func() { _ = storage.CloseDatabase() })
	return home
}

type fakeOAuthState struct {
	mu                sync.Mutex
	expectedChallenge string
	redirect          string
	registerCalls     int
	codeCalls         int
	refreshCalls      int
	lastCodeForm      url.Values
	lastRefreshForm   url.Values
	lastAuth          string
	refreshDelay      time.Duration
}

func newFakeOAuthServer(t *testing.T) (*httptest.Server, *fakeOAuthState) {
	t.Helper()
	state := &fakeOAuthState{}
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	issuer := server.URL
	state.redirect = issuer + "/mcp"
	writeJSON := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
	mux.HandleFunc("/.well-known/oauth-protected-resource", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"resource": issuer + "/mcp", "authorization_servers": []string{issuer}})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"issuer":                 issuer,
			"authorization_endpoint": issuer + "/authorize",
			"token_endpoint":         issuer + "/token",
			"registration_endpoint":  issuer + "/register",
		})
	})
	mux.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.registerCalls++
		state.mu.Unlock()
		var metadata map[string]any
		_ = json.NewDecoder(r.Body).Decode(&metadata)
		if metadata["token_endpoint_auth_method"] != "none" && metadata["token_endpoint_auth_method"] != "client_secret_basic" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"client_id": "dyn-client", "client_secret": "dyn-secret"})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = r.ParseForm()
		form := r.PostForm
		state.mu.Lock()
		delay := state.refreshDelay
		challenge := state.expectedChallenge
		state.lastAuth = r.Header.Get("Authorization")
		state.mu.Unlock()
		switch form.Get("grant_type") {
		case "authorization_code":
			state.mu.Lock()
			state.codeCalls++
			state.lastCodeForm = form
			state.mu.Unlock()
			if form.Get("code") != "test-code" || pkceChallenge(form.Get("code_verifier")) != challenge || form.Get("resource") != issuer+"/mcp" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
				return
			}
			writeJSON(w, map[string]any{"access_token": "access-1", "refresh_token": "refresh-1", "token_type": "Bearer", "expires_in": 3600})
		case "refresh_token":
			if delay > 0 {
				time.Sleep(delay)
			}
			state.mu.Lock()
			state.refreshCalls++
			state.lastRefreshForm = form
			state.mu.Unlock()
			if form.Get("refresh_token") != "refresh-1" || form.Get("resource") != issuer+"/mcp" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
				return
			}
			writeJSON(w, map[string]any{"access_token": "access-2", "refresh_token": "refresh-2", "token_type": "Bearer", "expires_in": 3600})
		default:
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "unsupported_grant_type"})
		}
	})
	return server, state
}

func TestPKCEChallenge(t *testing.T) {
	verifier, err := randomBase64URL(32)
	if err != nil {
		t.Fatal(err)
	}
	if len(verifier) < 43 || len(verifier) > 128 {
		t.Fatalf("verifier length %d outside 43-128", len(verifier))
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(verifier) {
		t.Fatalf("verifier is not base64url: %q", verifier)
	}
	sum := sha256.Sum256([]byte(verifier))
	expected := base64.RawURLEncoding.EncodeToString(sum[:])
	if got := pkceChallenge(verifier); got != expected {
		t.Fatalf("challenge %q != %q", got, expected)
	}
}

func TestOAuthBindingJSON(t *testing.T) {
	server, _ := url.Parse("https://api.example/mcp")
	issuer, _ := url.Parse("https://auth.example")
	resource, _ := url.Parse("https://api.example/mcp")
	cfg := config.MCPOAuthConfig{Issuer: issuer.String(), ClientID: "cid", Scope: "s"}
	got := oauthBindingJSON(server, issuer, resource, cfg)
	want := `{"endpoint":"https://api.example/mcp","issuer":"https://auth.example/","resource":"https://api.example/mcp","client":"cid","scope":"s","callback":{"mode":"loopback"}}`
	if got != want {
		t.Fatalf("binding mismatch:\n got %s\nwant %s", got, want)
	}
	port := 8765
	cfg.Callback = &config.MCPOAuthCallbackConfig{Mode: "loopback", Port: &port}
	got = oauthBindingJSON(server, issuer, resource, cfg)
	if !strings.Contains(got, `"callback":{"mode":"loopback","port":8765}`) {
		t.Fatalf("loopback port binding: %s", got)
	}
	cfg.Callback = &config.MCPOAuthCallbackConfig{Mode: "headless", RedirectURI: "https://app.example/cb"}
	got = oauthBindingJSON(server, issuer, resource, cfg)
	if !strings.Contains(got, `"callback":{"mode":"headless","redirect_uri":"https://app.example/cb"}`) {
		t.Fatalf("headless binding: %s", got)
	}
}

func newTestCallback(t *testing.T, ttl time.Duration) *oauthCallback {
	t.Helper()
	redirect, err := url.Parse("http://127.0.0.1:9999" + MCPOAuthCallbackPath)
	if err != nil {
		t.Fatal(err)
	}
	callback, err := newOAuthCallback(redirect, "https://auth.example/", ttl)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(callback.cancel)
	return callback
}

func callbackURL(state string, extra string) string {
	return "http://127.0.0.1:9999" + MCPOAuthCallbackPath + "?state=" + url.QueryEscape(state) + extra
}

func TestCallbackStateSingleUse(t *testing.T) {
	callback := newTestCallback(t, time.Minute)
	if err := callback.accept(callbackURL("wrong-state", "&code=abc")); err == nil {
		t.Fatal("expected state mismatch")
	}
	if err := callback.accept(callbackURL(callback.state, "&code=abc")); err != nil {
		t.Fatal(err)
	}
	code, err := callback.wait(context.Background())
	if err != nil || code != "abc" {
		t.Fatalf("code=%q err=%v", code, err)
	}
	if err := callback.accept(callbackURL(callback.state, "&code=abc")); err == nil {
		t.Fatal("expected single-use rejection")
	}
}

func TestCallbackStateLength(t *testing.T) {
	callback := newTestCallback(t, time.Minute)
	if err := callback.accept(callbackURL(callback.state[:10], "&code=abc")); err == nil {
		t.Fatal("expected length mismatch rejection")
	}
}

func TestCallbackIssuer(t *testing.T) {
	callback := newTestCallback(t, time.Minute)
	if err := callback.accept(callbackURL(callback.state, "&code=abc&iss=https://evil.example")); err == nil {
		t.Fatal("expected issuer mismatch")
	}
	if err := callback.accept(callbackURL(callback.state, "&code=abc&iss=https://auth.example/&iss=https://auth.example/")); err == nil {
		t.Fatal("expected duplicate issuer rejection")
	}
	if err := callback.accept(callbackURL(callback.state, "&code=abc&iss=https://auth.example")); err != nil {
		t.Fatalf("normalized issuer should match: %v", err)
	}
}

func TestCallbackCodeValidation(t *testing.T) {
	for _, extra := range []string{"", "&code=", "&code=" + strings.Repeat("x", 8193), "&code=a&code=b"} {
		callback := newTestCallback(t, time.Minute)
		if err := callback.accept(callbackURL(callback.state, extra)); err == nil {
			t.Fatalf("expected invalid code for %q", extra)
		}
	}
	callback := newTestCallback(t, time.Minute)
	if err := callback.accept(callbackURL(callback.state, "&error=access_denied")); err != nil {
		t.Fatal(err)
	}
	if _, err := callback.wait(context.Background()); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("expected denial, got %v", err)
	}
}

func TestCallbackRedirectMismatch(t *testing.T) {
	callback := newTestCallback(t, time.Minute)
	bad := []string{
		"http://127.0.0.1:8888" + MCPOAuthCallbackPath + "?state=" + callback.state + "&code=a",
		"http://127.0.0.1:9999/other?state=" + callback.state + "&code=a",
		"http://user:pass@127.0.0.1:9999" + MCPOAuthCallbackPath + "?state=" + callback.state + "&code=a",
		"http://127.0.0.1:9999" + MCPOAuthCallbackPath + "?state=" + callback.state + "&code=a#frag",
	}
	for _, target := range bad {
		if err := callback.accept(target); err == nil {
			t.Fatalf("expected redirect mismatch for %q", target)
		}
	}
}

func TestCallbackCancelAndExpiry(t *testing.T) {
	callback := newTestCallback(t, time.Minute)
	callback.cancel()
	if _, err := callback.wait(context.Background()); err == nil {
		t.Fatal("expected cancelled error")
	}
	if err := callback.accept(callbackURL(callback.state, "&code=a")); err == nil {
		t.Fatal("expected expired rejection")
	}
	expiring := newTestCallback(t, 10*time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	if _, err := expiring.wait(context.Background()); err == nil {
		t.Fatal("expected TTL expiry")
	}
}

func TestOAuthLoginRegisteredClient(t *testing.T) {
	isolateStorage(t)
	server, state := newFakeOAuthServer(t)
	clock := int64(1_700_000_000_000)
	provider, err := NewOAuthProvider(server.URL+"/mcp", config.MCPOAuthConfig{Issuer: server.URL, ClientID: "client-1", Scope: "mcp"}, OAuthOptions{
		TokenDirectory: t.TempDir(),
		Now:            func() int64 { return atomic.LoadInt64(&clock) },
	})
	if err != nil {
		t.Fatal(err)
	}
	err = provider.Login(context.Background(), func(authURL string, submit func(string) error) error {
		u, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		query := u.Query()
		if query.Get("response_type") != "code" || query.Get("client_id") != "client-1" || query.Get("code_challenge_method") != "S256" || query.Get("scope") != "mcp" || query.Get("resource") != server.URL+"/mcp" || query.Get("state") == "" || query.Get("code_challenge") == "" {
			return fmt.Errorf("bad authorization query: %s", query.Encode())
		}
		state.mu.Lock()
		state.expectedChallenge = query.Get("code_challenge")
		state.mu.Unlock()
		return submit(query.Get("redirect_uri") + "?code=test-code&state=" + url.QueryEscape(query.Get("state")))
	})
	if err != nil {
		t.Fatal(err)
	}
	status, err := provider.Status()
	if err != nil || !status.Authenticated || status.LoginPending {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	if status.ExpiresAt == nil || *status.ExpiresAt != float64(clock+3600_000) {
		t.Fatalf("expiresAt=%v", status.ExpiresAt)
	}
	token, err := provider.GetAccessToken(context.Background())
	if err != nil || token != "access-1" {
		t.Fatalf("token=%q err=%v", token, err)
	}
	state.mu.Lock()
	form := state.lastCodeForm
	state.mu.Unlock()
	if form.Get("client_id") != "client-1" || form.Get("grant_type") != "authorization_code" || form.Get("code_verifier") == "" {
		t.Fatalf("code form: %v", form)
	}
	stored, err := provider.store.Read()
	if err != nil || stored == nil || stored.Tokens == nil || stored.Tokens.Issuer != oauthHref(provider.issuer) {
		t.Fatalf("stored=%+v err=%v", stored, err)
	}
}

func TestOAuthLoginLoopbackHTTP(t *testing.T) {
	isolateStorage(t)
	server, state := newFakeOAuthServer(t)
	provider, err := NewOAuthProvider(server.URL+"/mcp", config.MCPOAuthConfig{Issuer: server.URL, ClientID: "client-1"}, OAuthOptions{TokenDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	var body atomic.Value
	err = provider.Login(context.Background(), func(authURL string, submit func(string) error) error {
		u, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		query := u.Query()
		state.mu.Lock()
		state.expectedChallenge = query.Get("code_challenge")
		state.mu.Unlock()
		target := query.Get("redirect_uri") + "?code=test-code&state=" + url.QueryEscape(query.Get("state"))
		resp, err := http.Get(target)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		data := make([]byte, 256)
		n, _ := resp.Body.Read(data)
		body.Store(string(data[:n]))
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("callback status %d", resp.StatusCode)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := body.Load().(string); !strings.Contains(got, "authorization received") {
		t.Fatalf("loopback body: %q", got)
	}
	if token, err := provider.GetAccessToken(context.Background()); err != nil || token != "access-1" {
		t.Fatalf("token=%q err=%v", token, err)
	}
}

func TestOAuthLoginHeadless(t *testing.T) {
	isolateStorage(t)
	server, state := newFakeOAuthServer(t)
	provider, err := NewOAuthProvider(server.URL+"/mcp", config.MCPOAuthConfig{
		Issuer: server.URL, ClientID: "client-1",
		Callback: &config.MCPOAuthCallbackConfig{Mode: "headless", RedirectURI: "https://app.example/callback"},
	}, OAuthOptions{TokenDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	err = provider.Login(context.Background(), func(authURL string, submit func(string) error) error {
		u, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		query := u.Query()
		if query.Get("redirect_uri") != "https://app.example/callback" {
			return fmt.Errorf("redirect_uri=%q", query.Get("redirect_uri"))
		}
		state.mu.Lock()
		state.expectedChallenge = query.Get("code_challenge")
		state.mu.Unlock()
		return submit("https://app.example/callback?code=test-code&state=" + url.QueryEscape(query.Get("state")))
	})
	if err != nil {
		t.Fatal(err)
	}
	if token, err := provider.GetAccessToken(context.Background()); err != nil || token != "access-1" {
		t.Fatalf("token=%q err=%v", token, err)
	}
}

func TestOAuthDynamicRegistrationAndReuse(t *testing.T) {
	isolateStorage(t)
	server, state := newFakeOAuthServer(t)
	provider, err := NewOAuthProvider(server.URL+"/mcp", config.MCPOAuthConfig{
		Issuer: server.URL, Registration: "dynamic",
		Callback: &config.MCPOAuthCallbackConfig{Mode: "headless", RedirectURI: "https://app.example/callback"},
	}, OAuthOptions{TokenDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	login := func() error {
		return provider.Login(context.Background(), func(authURL string, submit func(string) error) error {
			u, err := url.Parse(authURL)
			if err != nil {
				return err
			}
			query := u.Query()
			if query.Get("client_id") != "dyn-client" {
				return fmt.Errorf("client_id=%q", query.Get("client_id"))
			}
			state.mu.Lock()
			state.expectedChallenge = query.Get("code_challenge")
			state.mu.Unlock()
			return submit(query.Get("redirect_uri") + "?code=test-code&state=" + url.QueryEscape(query.Get("state")))
		})
	}
	if err := login(); err != nil {
		t.Fatal(err)
	}
	if err := login(); err != nil {
		t.Fatal(err)
	}
	state.mu.Lock()
	registerCalls := state.registerCalls
	auth := state.lastAuth
	state.mu.Unlock()
	if registerCalls != 1 {
		t.Fatalf("expected client reuse, registerCalls=%d", registerCalls)
	}
	if !strings.HasPrefix(auth, "Basic ") {
		t.Fatalf("expected client_secret_basic auth, got %q", auth)
	}
}

func TestOAuthRefreshSingleFlightAndLogout(t *testing.T) {
	isolateStorage(t)
	server, state := newFakeOAuthServer(t)
	clock := int64(1_700_000_000_000)
	provider, err := NewOAuthProvider(server.URL+"/mcp", config.MCPOAuthConfig{Issuer: server.URL, ClientID: "client-1"}, OAuthOptions{
		TokenDirectory: t.TempDir(),
		Now:            func() int64 { return atomic.LoadInt64(&clock) },
	})
	if err != nil {
		t.Fatal(err)
	}
	err = provider.Login(context.Background(), func(authURL string, submit func(string) error) error {
		u, _ := url.Parse(authURL)
		query := u.Query()
		state.mu.Lock()
		state.expectedChallenge = query.Get("code_challenge")
		state.mu.Unlock()
		return submit(query.Get("redirect_uri") + "?code=test-code&state=" + url.QueryEscape(query.Get("state")))
	})
	if err != nil {
		t.Fatal(err)
	}
	atomic.StoreInt64(&clock, clock+3600_000)
	state.mu.Lock()
	state.refreshDelay = 100 * time.Millisecond
	state.mu.Unlock()
	var wg sync.WaitGroup
	tokens := make([]string, 8)
	errs := make([]error, 8)
	for i := range tokens {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tokens[i], errs[i] = provider.GetAccessToken(context.Background())
		}(i)
	}
	wg.Wait()
	for i, token := range tokens {
		if errs[i] != nil || token != "access-2" {
			t.Fatalf("goroutine %d token=%q err=%v", i, token, errs[i])
		}
	}
	state.mu.Lock()
	refreshCalls := state.refreshCalls
	form := state.lastRefreshForm
	state.mu.Unlock()
	if refreshCalls != 1 {
		t.Fatalf("expected single-flight refresh, got %d", refreshCalls)
	}
	if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "refresh-1" {
		t.Fatalf("refresh form: %v", form)
	}
	if err := provider.Logout(); err != nil {
		t.Fatal(err)
	}
	status, err := provider.Status()
	if err != nil || status.Authenticated {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	if _, err := provider.GetAccessToken(context.Background()); !errors.Is(err, errOAuthRequired) {
		t.Fatalf("expected login required after logout, got %v", err)
	}
	if stored, err := provider.store.Read(); err != nil || stored != nil {
		t.Fatalf("store not cleared: %+v err=%v", stored, err)
	}
}

func TestOAuthLogoutAbortsLogin(t *testing.T) {
	isolateStorage(t)
	server, _ := newFakeOAuthServer(t)
	provider, err := NewOAuthProvider(server.URL+"/mcp", config.MCPOAuthConfig{Issuer: server.URL, ClientID: "client-1"}, OAuthOptions{TokenDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- provider.Login(context.Background(), func(authURL string, submit func(string) error) error {
			close(started)
			return nil
		})
	}()
	<-started
	if err := provider.Logout(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected aborted login to fail")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("login did not abort")
	}
}

func TestOAuthTransportPinning(t *testing.T) {
	isolateStorage(t)
	var gotAuth, gotCookie atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth.Store(r.Header.Get("Authorization"))
		gotCookie.Store(r.Header.Get("Cookie"))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	provider, err := NewOAuthProvider(server.URL+"/mcp", config.MCPOAuthConfig{Issuer: server.URL, ClientID: "c"}, OAuthOptions{TokenDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.store.Write(StoredCredentials{Binding: provider.binding, Tokens: &OAuthTokens{AccessToken: "tok", TokenType: "Bearer", Issuer: oauthHref(provider.issuer)}}); err != nil {
		t.Fatal(err)
	}
	transport := provider.TransportRoundTripper(http.DefaultTransport)
	req, _ := http.NewRequest(http.MethodGet, server.URL+"/other", nil)
	if _, err := transport.RoundTrip(req); err == nil || !strings.Contains(err.Error(), "endpoint mismatch") {
		t.Fatalf("expected endpoint pinning, got %v", err)
	}
	req, _ = http.NewRequest(http.MethodGet, server.URL+"/mcp", nil)
	req.Header.Set("Cookie", "session=secret")
	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got, _ := gotAuth.Load().(string); got != "Bearer tok" {
		t.Fatalf("authorization=%q", got)
	}
	if got, _ := gotCookie.Load().(string); got != "" {
		t.Fatalf("cookie not stripped: %q", got)
	}
}

func TestOAuthTransportRejectsRedirect(t *testing.T) {
	isolateStorage(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	t.Cleanup(server.Close)
	provider, err := NewOAuthProvider(server.URL+"/mcp", config.MCPOAuthConfig{Issuer: server.URL, ClientID: "c"}, OAuthOptions{TokenDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.store.Write(StoredCredentials{Binding: provider.binding, Tokens: &OAuthTokens{AccessToken: "tok", TokenType: "Bearer", Issuer: oauthHref(provider.issuer)}}); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, server.URL+"/mcp", nil)
	if _, err := provider.TransportRoundTripper(http.DefaultTransport).RoundTrip(req); err == nil || !strings.Contains(err.Error(), "redirects are forbidden") {
		t.Fatalf("expected redirect rejection, got %v", err)
	}
}

func TestConnect401MapsToAuthRequired(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	client := NewClient(config.MCPServerConfig{Name: "auth-server", URL: server.URL + "/mcp"}, false)
	err := client.Connect(context.Background())
	if err == nil {
		t.Fatal("expected connect failure")
	}
	var connection *ConnectionError
	if !errors.As(err, &connection) {
		t.Fatalf("expected ConnectionError, got %v", err)
	}
	if connection.Code != MCPConnectionCodeAuth || connection.HTTPStatus != http.StatusUnauthorized || connection.Message != MCPAuthRequiredMessage {
		t.Fatalf("diagnostic: %+v", connection)
	}
}

func TestConnectOAuthWithoutTokensMapsToAuthRequired(t *testing.T) {
	isolateStorage(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	client := NewClientWithOptions(config.MCPServerConfig{
		Name: "oauth-server", URL: server.URL + "/mcp",
		OAuth: &config.MCPOAuthConfig{Issuer: server.URL, ClientID: "c"},
	}, false, ClientOptions{OAuthTokenDirectory: t.TempDir()})
	err := client.Connect(context.Background())
	var connection *ConnectionError
	if !errors.As(err, &connection) || connection.Code != MCPConnectionCodeAuth {
		t.Fatalf("expected AUTH_REQUIRED, got %v", err)
	}
}

func TestConnectOAuthRequiresHostStorage(t *testing.T) {
	client := NewClient(config.MCPServerConfig{
		Name: "oauth-server", URL: "https://api.example/mcp",
		OAuth: &config.MCPOAuthConfig{Issuer: "https://auth.example", ClientID: "c"},
	}, false)
	err := client.Connect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Host OAuth token storage is required") {
		t.Fatalf("expected host storage error, got %v", err)
	}
}

func TestGuardedTransportOriginPin(t *testing.T) {
	endpoint, _ := url.Parse("https://api.example/mcp")
	client := guardedHTTPClient(endpoint, nil, nil)
	req, _ := http.NewRequest(http.MethodGet, "https://evil.example/mcp", nil)
	if _, err := client.Transport.RoundTrip(req); err == nil || !strings.Contains(err.Error(), "authorized origin") {
		t.Fatalf("expected origin pinning, got %v", err)
	}
}

func writeYAMLConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfigYAMLOAuthParsing(t *testing.T) {
	path := writeYAMLConfig(t, `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    oauth:
      issuer: https://auth.example
      client_id: cid
      client_secret: secret
      scope: mcp
      callback:
        mode: loopback
        port: 8765
`)
	cfg, err := config.LoadConfig(path, config.LoadOptions{AllowEmptyProviders: true})
	if err != nil {
		t.Fatal(err)
	}
	oauth := cfg.MCPServers[0].OAuth
	if oauth == nil || oauth.Issuer != "https://auth.example" || oauth.ClientID != "cid" || oauth.ClientSecret != "secret" || oauth.Scope != "mcp" {
		t.Fatalf("oauth=%+v", oauth)
	}
	if oauth.Callback == nil || oauth.Callback.Mode != "loopback" || oauth.Callback.Port == nil || *oauth.Callback.Port != 8765 {
		t.Fatalf("callback=%+v", oauth.Callback)
	}
}

func TestConfigYAMLOAuthValidation(t *testing.T) {
	cases := map[string]string{
		"missing client": `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    oauth:
      issuer: https://auth.example
`,
		"secret without client": `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    oauth:
      issuer: https://auth.example
      registration: dynamic
      client_secret: secret
`,
		"oauth on stdio": `
mcp_servers:
  - name: local
    command: echo
    oauth:
      issuer: https://auth.example
      client_id: cid
`,
		"credential header": `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    headers:
      Authorization: Bearer static
    oauth:
      issuer: https://auth.example
      client_id: cid
`,
		"unknown field": `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    oauth:
      issuer: https://auth.example
      client_id: cid
      bogus: true
`,
		"sse transport": `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    transport: sse
    oauth:
      issuer: https://auth.example
      client_id: cid
`,
		"bad callback port": `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    oauth:
      issuer: https://auth.example
      client_id: cid
      callback:
        mode: loopback
        port: 70000
`,
		"headless without redirect": `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    oauth:
      issuer: https://auth.example
      client_id: cid
      callback:
        mode: headless
`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := config.LoadConfig(writeYAMLConfig(t, body), config.LoadOptions{AllowEmptyProviders: true}); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestConfigYAMLOAuthDynamic(t *testing.T) {
	path := writeYAMLConfig(t, `
mcp_servers:
  - name: remote
    url: https://api.example/mcp
    oauth:
      issuer: https://auth.example
      registration: dynamic
`)
	cfg, err := config.LoadConfig(path, config.LoadOptions{AllowEmptyProviders: true})
	if err != nil {
		t.Fatal(err)
	}
	if oauth := cfg.MCPServers[0].OAuth; oauth == nil || oauth.Registration != "dynamic" || oauth.ClientID != "" {
		t.Fatalf("oauth=%+v", oauth)
	}
}

func writeMCPJSON(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestConfigJSONOAuthParsing(t *testing.T) {
	dir := writeMCPJSON(t, `{"mcpServers":{"remote":{"url":"https://api.example/mcp","oauth":{"issuer":"https://auth.example","client_id":"cid","callback":{"mode":"headless","redirect_uri":"https://app.example/cb"}}}}}`)
	servers := config.LoadProjectMcpServers(dir)
	if len(servers) != 1 {
		t.Fatalf("servers=%+v", servers)
	}
	oauth := servers[0].OAuth
	if oauth == nil || oauth.Issuer != "https://auth.example" || oauth.ClientID != "cid" {
		t.Fatalf("oauth=%+v", oauth)
	}
	if oauth.Callback == nil || oauth.Callback.Mode != "headless" || oauth.Callback.RedirectURI != "https://app.example/cb" {
		t.Fatalf("callback=%+v", oauth.Callback)
	}
}

func TestConfigJSONOAuthValidation(t *testing.T) {
	cases := map[string]string{
		"missing client":         `{"mcpServers":{"remote":{"url":"https://api.example/mcp","oauth":{"issuer":"https://auth.example"}}}}`,
		"unknown field":          `{"mcpServers":{"remote":{"url":"https://api.example/mcp","oauth":{"issuer":"https://auth.example","client_id":"c","bogus":1}}}}`,
		"credential header":      `{"mcpServers":{"remote":{"url":"https://api.example/mcp","headers":{"cookie":"x"},"oauth":{"issuer":"https://auth.example","client_id":"c"}}}}`,
		"oauth on stdio":         `{"mcpServers":{"local":{"command":"echo","oauth":{"issuer":"https://auth.example","client_id":"c"}}}}`,
		"loopback with redirect": `{"mcpServers":{"remote":{"url":"https://api.example/mcp","oauth":{"issuer":"https://auth.example","client_id":"c","callback":{"mode":"loopback","redirect_uri":"https://x.example"}}}}}`,
		"null oauth":             `{"mcpServers":{"remote":{"url":"https://api.example/mcp","oauth":null}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if servers := config.LoadProjectMcpServers(writeMCPJSON(t, body)); len(servers) != 0 {
				t.Fatalf("expected entry skipped, got %+v", servers)
			}
		})
	}
}

func TestManagerOAuthLifecycle(t *testing.T) {
	isolateStorage(t)
	server, state := newFakeOAuthServer(t)
	manager := NewManagerWithOptions(ManagerOptions{OAuthTokenDirectory: t.TempDir()})
	cfg := config.MCPServerConfig{Name: "remote", URL: server.URL + "/mcp", OAuth: &config.MCPOAuthConfig{Issuer: server.URL, ClientID: "client-1"}}
	result := manager.ConnectAll(context.Background(), []config.MCPServerConfig{cfg})
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Error, MCPAuthRequiredMessage) {
		t.Fatalf("expected AUTH_REQUIRED connect error, got %+v", result.Errors)
	}
	status, err := manager.OAuthState("remote")
	if err != nil || status.Authenticated {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	err = manager.Login(context.Background(), "remote", func(authURL string, submit func(string) error) error {
		u, _ := url.Parse(authURL)
		query := u.Query()
		state.mu.Lock()
		state.expectedChallenge = query.Get("code_challenge")
		state.mu.Unlock()
		return submit(query.Get("redirect_uri") + "?code=test-code&state=" + url.QueryEscape(query.Get("state")))
	})
	if err != nil {
		t.Fatal(err)
	}
	status, err = manager.OAuthState("remote")
	if err != nil || !status.Authenticated {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	if err := manager.Logout("remote"); err != nil {
		t.Fatal(err)
	}
	status, err = manager.OAuthState("remote")
	if err != nil || status.Authenticated {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	if _, err := manager.OAuthState("unknown"); err == nil {
		t.Fatal("expected unknown server error")
	}
}
