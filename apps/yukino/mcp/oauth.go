package mcp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

var errOAuthRequired = errors.New(MCPOAuthRequired)

func secureOAuthURL(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || u.Opaque != "" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("Unsafe MCP OAuth URL")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && loopbackHostname(u.Hostname())) {
		return nil, errors.New("Unsafe MCP OAuth URL")
	}
	return u, nil
}

func loopbackHostname(host string) bool {
	return host == "127.0.0.1" || host == "::1" || host == "[::1]" || host == "localhost"
}

// oauthHref mirrors WHATWG href normalization so binding keys and issuer
// comparisons match the TypeScript host byte-for-byte.
func oauthHref(u *url.URL) string {
	clone := *u
	clone.Scheme = strings.ToLower(clone.Scheme)
	clone.Host = strings.ToLower(clone.Host)
	if clone.Scheme == "https" {
		clone.Host = strings.TrimSuffix(clone.Host, ":443")
	}
	if clone.Scheme == "http" {
		clone.Host = strings.TrimSuffix(clone.Host, ":80")
	}
	if clone.Path == "" {
		clone.Path = "/"
	}
	return clone.String()
}

func oauthOrigin(u *url.URL) string {
	host := strings.ToLower(u.Host)
	scheme := strings.ToLower(u.Scheme)
	if scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	}
	if scheme == "http" {
		host = strings.TrimSuffix(host, ":80")
	}
	return scheme + "://" + host
}

func equalOAuthURL(a, b string) bool {
	left, err := url.Parse(a)
	if err != nil {
		return false
	}
	right, err := url.Parse(b)
	if err != nil {
		return false
	}
	return oauthHref(left) == oauthHref(right)
}

func oauthPathContains(resourcePath, serverPath string) bool {
	if resourcePath == "" {
		resourcePath = "/"
	}
	if serverPath == "" {
		serverPath = "/"
	}
	if serverPath == resourcePath {
		return true
	}
	prefix := resourcePath
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return strings.HasPrefix(serverPath, prefix)
}

func randomBase64URL(size int) (string, error) {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func jsonNoEscape(value any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return ""
	}
	return strings.TrimSuffix(b.String(), "\n")
}

type oauthBindingCallback struct {
	Mode        string `json:"mode"`
	Port        *int   `json:"port,omitempty"`
	RedirectURI string `json:"redirect_uri,omitempty"`
}

type oauthBinding struct {
	Endpoint string               `json:"endpoint"`
	Issuer   string               `json:"issuer"`
	Resource string               `json:"resource"`
	Client   string               `json:"client,omitempty"`
	Scope    string               `json:"scope,omitempty"`
	Callback oauthBindingCallback `json:"callback"`
}

func oauthBindingJSON(server, issuer, resource *url.URL, cfg config.MCPOAuthConfig) string {
	binding := oauthBinding{
		Endpoint: oauthHref(server),
		Issuer:   oauthHref(issuer),
		Resource: oauthHref(resource),
		Client:   cfg.ClientID,
		Scope:    cfg.Scope,
		Callback: oauthBindingCallback{Mode: "loopback"},
	}
	if cfg.Callback != nil {
		binding.Callback = oauthBindingCallback{Mode: cfg.Callback.Mode, Port: cfg.Callback.Port, RedirectURI: cfg.Callback.RedirectURI}
	}
	return jsonNoEscape(binding)
}

type callbackOutcome struct {
	code string
	err  error
}

type oauthCallback struct {
	state    string
	redirect *url.URL
	issuer   string
	mu       sync.Mutex
	used     bool
	done     chan callbackOutcome
	timer    *time.Timer
}

func newOAuthCallback(redirect *url.URL, issuer string, ttl time.Duration) (*oauthCallback, error) {
	state, err := randomBase64URL(32)
	if err != nil {
		return nil, err
	}
	callback := &oauthCallback{state: state, redirect: redirect, issuer: issuer, done: make(chan callbackOutcome, 1)}
	callback.mu.Lock()
	callback.timer = time.AfterFunc(ttl, callback.cancel)
	callback.mu.Unlock()
	return callback, nil
}

func (c *oauthCallback) accept(callbackURL string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.used {
		return errors.New("OAuth callback expired or already consumed")
	}
	u, err := url.Parse(callbackURL)
	if err != nil || oauthOrigin(u) != oauthOrigin(c.redirect) || u.Path != c.redirect.Path || u.Fragment != "" || u.User != nil {
		return errors.New("OAuth callback redirect mismatch")
	}
	query := u.Query()
	states := query["state"]
	if len(states) != 1 || len(states[0]) != len(c.state) || subtle.ConstantTimeCompare([]byte(states[0]), []byte(c.state)) != 1 {
		return errors.New("OAuth callback state mismatch")
	}
	issuers := query["iss"]
	if len(issuers) > 1 || (len(issuers) == 1 && !equalOAuthURL(issuers[0], c.issuer)) {
		return errors.New("OAuth callback issuer mismatch")
	}
	_, denied := query["error"]
	codes := query["code"]
	if !denied && (len(codes) != 1 || codes[0] == "" || len(codes[0]) > 8192) {
		return errors.New("Invalid OAuth callback code")
	}
	c.used = true
	c.timer.Stop()
	if denied {
		c.done <- callbackOutcome{err: errors.New("MCP OAuth authorization denied")}
	} else {
		c.done <- callbackOutcome{code: codes[0]}
	}
	return nil
}

func (c *oauthCallback) cancel() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.used {
		return
	}
	c.used = true
	c.timer.Stop()
	c.done <- callbackOutcome{err: errors.New("MCP OAuth callback cancelled or expired")}
}

func (c *oauthCallback) wait(ctx context.Context) (string, error) {
	select {
	case outcome := <-c.done:
		return outcome.code, outcome.err
	case <-ctx.Done():
		c.cancel()
		return "", ctx.Err()
	}
}

type OAuthOptions struct {
	TokenDirectory string
	HTTPClient     *http.Client
	Now            func() int64
}

type oauthAuthorizationServerMetadata struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	RegistrationEndpoint  string `json:"registration_endpoint"`
}

type oauthProtectedResourceMetadata struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
}

type oauthDiscovery struct {
	authorizationServerURL string
	metadata               oauthAuthorizationServerMetadata
	resource               *oauthProtectedResourceMetadata
}

type refreshFlight struct {
	done   chan struct{}
	tokens *OAuthTokens
	err    error
}

type OAuthStatus struct {
	Authenticated bool
	ExpiresAt     *float64
	Issuer        string
	Resource      string
	LoginPending  bool
}

type OAuthProvider struct {
	config     config.MCPOAuthConfig
	serverURL  *url.URL
	issuer     *url.URL
	resource   *url.URL
	binding    string
	store      *TokenStore
	httpClient *http.Client
	now        func() int64

	mu           sync.Mutex
	credentials  *StoredCredentials
	discovery    *oauthDiscovery
	callback     *oauthCallback
	verifier     string
	redirect     *url.URL
	loginPending bool
	loginCtx     context.Context
	loginCancel  context.CancelFunc
	epoch        int
	refreshing   *refreshFlight

	persistMu sync.Mutex
}

func NewOAuthProvider(serverURL string, cfg config.MCPOAuthConfig, options OAuthOptions) (*OAuthProvider, error) {
	server, err := secureOAuthURL(serverURL)
	if err != nil {
		return nil, err
	}
	issuer, err := secureOAuthURL(cfg.Issuer)
	if err != nil {
		return nil, err
	}
	resourceValue := cfg.Resource
	if resourceValue == "" {
		resourceValue = serverURL
	}
	resource, err := secureOAuthURL(resourceValue)
	if err != nil {
		return nil, err
	}
	if oauthOrigin(resource) != oauthOrigin(server) || !oauthPathContains(resource.Path, server.Path) {
		return nil, errors.New("OAuth resource audience does not contain MCP endpoint")
	}
	binding := oauthBindingJSON(server, issuer, resource, cfg)
	store, err := NewTokenStore(options.TokenDirectory, binding)
	if err != nil {
		return nil, err
	}
	client := options.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	now := options.Now
	if now == nil {
		now = func() int64 { return time.Now().UnixMilli() }
	}
	return &OAuthProvider{
		config: cfg, serverURL: server, issuer: issuer, resource: resource,
		binding: binding, store: store, httpClient: client, now: now,
	}, nil
}

func (p *OAuthProvider) loadLocked() (*StoredCredentials, error) {
	if p.credentials != nil {
		return p.credentials, nil
	}
	stored, err := p.store.Read()
	if err != nil {
		return nil, err
	}
	if stored == nil {
		stored = &StoredCredentials{Binding: p.binding}
	}
	p.credentials = stored
	return stored, nil
}

func (p *OAuthProvider) persist(update func(StoredCredentials) StoredCredentials) error {
	p.mu.Lock()
	epoch := p.epoch
	p.mu.Unlock()
	p.persistMu.Lock()
	defer p.persistMu.Unlock()
	p.mu.Lock()
	if epoch != p.epoch {
		p.mu.Unlock()
		return errors.New("OAuth operation revoked")
	}
	stored, err := p.loadLocked()
	if err != nil {
		p.mu.Unlock()
		return err
	}
	next := update(*stored)
	p.mu.Unlock()
	if err := p.store.Write(next); err != nil {
		return err
	}
	p.mu.Lock()
	p.credentials = &next
	p.mu.Unlock()
	return nil
}

func (p *OAuthProvider) clientCredentialsLocked(stored *StoredCredentials) (string, string, error) {
	if p.config.ClientID != "" {
		return p.config.ClientID, p.config.ClientSecret, nil
	}
	if stored.Client == nil {
		return "", "", nil
	}
	issuer, _ := stored.Client["issuer"].(string)
	if !equalOAuthURL(issuer, oauthHref(p.issuer)) {
		return "", "", errors.New("MCP OAuth issuer mismatch")
	}
	id, _ := stored.Client["client_id"].(string)
	secret, _ := stored.Client["client_secret"].(string)
	if id == "" {
		return "", "", errCredential
	}
	return id, secret, nil
}

func (p *OAuthProvider) saveTokens(tokens *OAuthTokens) error {
	if !equalOAuthURL(tokens.Issuer, oauthHref(p.issuer)) {
		return errors.New("MCP OAuth issuer mismatch")
	}
	if !strings.EqualFold(tokens.TokenType, "bearer") {
		return errors.New("Unsupported MCP OAuth token type")
	}
	p.mu.Lock()
	revoked := p.loginCtx != nil && p.loginCtx.Err() != nil
	redirect := ""
	if p.redirect != nil {
		redirect = oauthHref(p.redirect)
	}
	p.mu.Unlock()
	if revoked {
		return errors.New("OAuth operation revoked")
	}
	return p.persist(func(value StoredCredentials) StoredCredentials {
		value.Tokens = tokens
		if redirect != "" {
			value.Redirect = redirect
		}
		if tokens.ExpiresIn == nil {
			value.ExpiresAt = nil
		} else {
			expiresAt := float64(p.now()) + *tokens.ExpiresIn*1000
			value.ExpiresAt = &expiresAt
		}
		return value
	})
}

func (p *OAuthProvider) StoredTokens() (*OAuthTokens, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	stored, err := p.loadLocked()
	if err != nil {
		return nil, err
	}
	if stored.Tokens != nil && !equalOAuthURL(stored.Tokens.Issuer, oauthHref(p.issuer)) {
		return nil, errors.New("MCP OAuth issuer mismatch")
	}
	return stored.Tokens, nil
}

func (p *OAuthProvider) Status() (OAuthStatus, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	stored, err := p.loadLocked()
	if err != nil {
		return OAuthStatus{}, err
	}
	return OAuthStatus{
		Authenticated: stored.Tokens != nil,
		ExpiresAt:     stored.ExpiresAt,
		Issuer:        oauthHref(p.issuer),
		Resource:      oauthHref(p.resource),
		LoginPending:  p.loginPending,
	}, nil
}

func (p *OAuthProvider) authRequest(ctx context.Context, method, target string, body io.Reader, headers map[string]string) (int, []byte, error) {
	u, err := secureOAuthURL(target)
	if err != nil {
		return 0, nil, err
	}
	origin := oauthOrigin(u)
	if origin != oauthOrigin(p.issuer) && origin != oauthOrigin(p.serverURL) {
		return 0, nil, errors.New("OAuth discovery target is outside the pinned endpoints")
	}
	if method != http.MethodGet && origin != oauthOrigin(p.issuer) {
		return 0, nil, errors.New("OAuth credentials cannot be sent to resource discovery")
	}
	reqCtx, cancel := context.WithTimeout(ctx, MCPRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, u.String(), body)
	if err != nil {
		return 0, nil, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	req.Header.Del("Cookie")
	client := *p.httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errors.New("MCP OAuth redirects are forbidden")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCredentialBytes))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, data, nil
}

func (p *OAuthProvider) discoverProtectedResource(ctx context.Context) (*oauthProtectedResourceMetadata, error) {
	origin := oauthOrigin(p.serverURL)
	root := origin + "/.well-known/oauth-protected-resource"
	candidates := []string{root}
	if path := p.serverURL.Path; path != "" && path != "/" {
		candidates = []string{root + path, root}
	}
	for _, target := range candidates {
		status, data, err := p.authRequest(ctx, http.MethodGet, target, nil, nil)
		if err != nil {
			return nil, err
		}
		if status == http.StatusNotFound {
			continue
		}
		if status < 200 || status >= 300 {
			return nil, errors.New("MCP OAuth resource metadata unavailable")
		}
		var metadata oauthProtectedResourceMetadata
		if json.Unmarshal(data, &metadata) != nil {
			return nil, errors.New("Invalid MCP OAuth resource metadata")
		}
		return &metadata, nil
	}
	return nil, nil
}

func (p *OAuthProvider) discoverAuthorizationServer(ctx context.Context, authorizationServer string) (oauthAuthorizationServerMetadata, error) {
	u, err := secureOAuthURL(authorizationServer)
	if err != nil {
		return oauthAuthorizationServerMetadata{}, err
	}
	origin := oauthOrigin(u)
	var candidates []string
	if path := u.Path; path == "" || path == "/" {
		candidates = []string{origin + "/.well-known/oauth-authorization-server", origin + "/.well-known/openid-configuration"}
	} else {
		candidates = []string{
			origin + "/.well-known/oauth-authorization-server" + path,
			origin + "/.well-known/openid-configuration" + path,
			origin + path + "/.well-known/openid-configuration",
		}
	}
	for _, target := range candidates {
		status, data, err := p.authRequest(ctx, http.MethodGet, target, nil, nil)
		if err != nil {
			return oauthAuthorizationServerMetadata{}, err
		}
		if status == http.StatusNotFound {
			continue
		}
		if status < 200 || status >= 300 {
			return oauthAuthorizationServerMetadata{}, errors.New("MCP OAuth authorization server metadata unavailable")
		}
		var metadata oauthAuthorizationServerMetadata
		if json.Unmarshal(data, &metadata) != nil {
			return oauthAuthorizationServerMetadata{}, errors.New("Invalid MCP OAuth authorization server metadata")
		}
		return metadata, nil
	}
	return oauthAuthorizationServerMetadata{}, errors.New("MCP OAuth requires authorization server metadata")
}

func (p *OAuthProvider) discover(ctx context.Context) (*oauthDiscovery, error) {
	resource, err := p.discoverProtectedResource(ctx)
	if err != nil {
		return nil, err
	}
	authorizationServer := oauthOrigin(p.serverURL)
	if resource != nil && len(resource.AuthorizationServers) > 0 {
		authorizationServer = resource.AuthorizationServers[0]
	}
	if !equalOAuthURL(authorizationServer, oauthHref(p.issuer)) {
		return nil, errors.New("MCP OAuth issuer mismatch")
	}
	metadata, err := p.discoverAuthorizationServer(ctx, authorizationServer)
	if err != nil {
		return nil, err
	}
	if !equalOAuthURL(metadata.Issuer, oauthHref(p.issuer)) {
		return nil, errors.New("MCP OAuth issuer mismatch")
	}
	if metadata.AuthorizationEndpoint == "" || metadata.TokenEndpoint == "" {
		return nil, errors.New("MCP OAuth requires authorization server metadata")
	}
	for _, endpoint := range []string{metadata.AuthorizationEndpoint, metadata.TokenEndpoint, metadata.RegistrationEndpoint} {
		if endpoint == "" {
			continue
		}
		u, err := secureOAuthURL(endpoint)
		if err != nil || oauthOrigin(u) != oauthOrigin(p.issuer) {
			return nil, errors.New("OAuth endpoint is outside the pinned issuer")
		}
	}
	if p.config.ClientID == "" && p.config.Registration == "dynamic" && metadata.RegistrationEndpoint == "" {
		return nil, errors.New("OAuth server does not support dynamic registration")
	}
	if resource != nil && resource.Resource != "" && !equalOAuthURL(resource.Resource, oauthHref(p.resource)) {
		return nil, errors.New("MCP OAuth resource mismatch")
	}
	return &oauthDiscovery{authorizationServerURL: authorizationServer, metadata: metadata, resource: resource}, nil
}

func (p *OAuthProvider) registerClient(ctx context.Context, discovery *oauthDiscovery) (string, string, error) {
	authMethod := "none"
	if p.config.ClientSecret != "" {
		authMethod = "client_secret_basic"
	}
	p.mu.Lock()
	redirect := oauthHref(p.redirect)
	p.mu.Unlock()
	metadata := map[string]any{
		"client_name":                "Yukino MCP",
		"redirect_uris":              []string{redirect},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": authMethod,
	}
	if p.config.Scope != "" {
		metadata["scope"] = p.config.Scope
	}
	body, err := json.Marshal(metadata)
	if err != nil {
		return "", "", err
	}
	status, data, err := p.authRequest(ctx, http.MethodPost, discovery.metadata.RegistrationEndpoint, bytes.NewReader(body), map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json",
	})
	if err != nil {
		return "", "", err
	}
	var client struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		Error        string `json:"error"`
	}
	if status < 200 || status >= 300 || json.Unmarshal(data, &client) != nil || client.Error != "" || client.ClientID == "" {
		return "", "", errors.New("MCP OAuth dynamic registration failed")
	}
	info := map[string]any{"client_id": client.ClientID, "issuer": oauthHref(p.issuer)}
	if client.ClientSecret != "" {
		info["client_secret"] = client.ClientSecret
	}
	if err := p.persist(func(value StoredCredentials) StoredCredentials {
		value.Client = info
		return value
	}); err != nil {
		return "", "", err
	}
	return client.ClientID, client.ClientSecret, nil
}

func (p *OAuthProvider) tokenRequest(ctx context.Context, tokenEndpoint string, form url.Values, clientID, clientSecret string) (*OAuthTokens, error) {
	headers := map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
		"Accept":       "application/json",
	}
	if clientSecret != "" {
		headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(clientID+":"+clientSecret))
	} else {
		form.Set("client_id", clientID)
	}
	status, data, err := p.authRequest(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()), headers)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		OAuthTokens
		Error string `json:"error"`
	}
	if status < 200 || status >= 300 || json.Unmarshal(data, &parsed) != nil || parsed.Error != "" || parsed.AccessToken == "" || parsed.TokenType == "" {
		return nil, errors.New("MCP OAuth token endpoint rejected the request")
	}
	tokens := parsed.OAuthTokens
	tokens.Issuer = oauthHref(p.issuer)
	return &tokens, nil
}

func (p *OAuthProvider) authorizationURL(discovery *oauthDiscovery, clientID, state, challenge string) (string, error) {
	u, err := url.Parse(discovery.metadata.AuthorizationEndpoint)
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	redirect := oauthHref(p.redirect)
	p.mu.Unlock()
	query := u.Query()
	query.Set("response_type", "code")
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirect)
	query.Set("state", state)
	query.Set("code_challenge", challenge)
	query.Set("code_challenge_method", "S256")
	if p.config.Scope != "" {
		query.Set("scope", p.config.Scope)
	}
	query.Set("resource", oauthHref(p.resource))
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func (p *OAuthProvider) serveCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p.mu.Lock()
	redirect := p.redirect
	callback := p.callback
	p.mu.Unlock()
	if r.Method != http.MethodGet || redirect == nil || callback == nil || r.Host != redirect.Host || r.URL == nil || len(r.RequestURI) > 16384 {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid or expired MCP authorization callback."))
		return
	}
	if err := callback.accept(oauthHref(redirect.ResolveReference(r.URL))); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Invalid or expired MCP authorization callback."))
		return
	}
	_, _ = w.Write([]byte("MCP authorization received. You may close this window."))
}

func loginFailure(err error) error {
	return errors.New("MCP OAuth login failed, denied, cancelled, or expired")
}

// Login runs the interactive authorization-code flow. onAuthorization displays
// the URL to the user (no browser opens automatically) and either returns to
// wait for the loopback callback or submits a pasted callback URL.
func (p *OAuthProvider) Login(ctx context.Context, onAuthorization func(authorizationURL string, submit func(callbackURL string) error) error) error {
	p.mu.Lock()
	if p.loginPending {
		p.mu.Unlock()
		return errors.New("MCP OAuth login already pending")
	}
	if err := ctx.Err(); err != nil {
		p.mu.Unlock()
		return err
	}
	loginCtx, cancel := context.WithTimeout(ctx, MCPOAuthCallbackTTL)
	p.loginPending = true
	p.loginCtx = loginCtx
	p.loginCancel = cancel
	p.mu.Unlock()

	var server *http.Server
	defer func() {
		p.mu.Lock()
		callback := p.callback
		p.callback = nil
		p.verifier = ""
		p.loginPending = false
		p.loginCtx = nil
		p.loginCancel = nil
		p.mu.Unlock()
		if callback != nil {
			callback.cancel()
		}
		cancel()
		if server != nil {
			_ = server.Close()
		}
	}()

	if p.config.Callback != nil && p.config.Callback.Mode == "headless" {
		redirect, err := secureOAuthURL(p.config.Callback.RedirectURI)
		if err != nil || redirect.RawQuery != "" {
			return loginFailure(errors.New("OAuth headless redirect cannot contain query parameters"))
		}
		p.mu.Lock()
		p.redirect = redirect
		p.mu.Unlock()
	} else {
		port := 0
		if p.config.Callback != nil && p.config.Callback.Mode == "loopback" && p.config.Callback.Port != nil {
			port = *p.config.Callback.Port
		}
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return loginFailure(err)
		}
		redirect, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d%s", listener.Addr().(*net.TCPAddr).Port, MCPOAuthCallbackPath))
		if err != nil {
			_ = listener.Close()
			return loginFailure(err)
		}
		p.mu.Lock()
		p.redirect = redirect
		p.mu.Unlock()
		server = &http.Server{Handler: http.HandlerFunc(p.serveCallback)}
		go func() { _ = server.Serve(listener) }()
	}

	if err := loginCtx.Err(); err != nil {
		return loginFailure(err)
	}
	p.mu.Lock()
	redirect := p.redirect
	p.mu.Unlock()
	callback, err := newOAuthCallback(redirect, oauthHref(p.issuer), MCPOAuthCallbackTTL)
	if err != nil {
		return loginFailure(err)
	}
	p.mu.Lock()
	p.callback = callback
	p.mu.Unlock()

	if err := p.persist(func(value StoredCredentials) StoredCredentials {
		value.Tokens = nil
		value.ExpiresAt = nil
		return value
	}); err != nil {
		return loginFailure(err)
	}
	p.mu.Lock()
	stored, err := p.loadLocked()
	redirectHref := oauthHref(p.redirect)
	p.mu.Unlock()
	if err != nil {
		return loginFailure(err)
	}
	if stored.Client != nil && stored.Redirect != redirectHref {
		if err := p.persist(func(value StoredCredentials) StoredCredentials {
			value.Client = nil
			return value
		}); err != nil {
			return loginFailure(err)
		}
	}

	discovery, err := p.discover(loginCtx)
	if err != nil {
		return loginFailure(err)
	}
	p.mu.Lock()
	p.discovery = discovery
	stored, err = p.loadLocked()
	if err != nil {
		p.mu.Unlock()
		return loginFailure(err)
	}
	clientID, clientSecret, err := p.clientCredentialsLocked(stored)
	p.mu.Unlock()
	if err != nil {
		return loginFailure(err)
	}
	if clientID == "" {
		if p.config.Registration != "dynamic" {
			return loginFailure(errors.New("Dynamic OAuth registration is disabled"))
		}
		clientID, clientSecret, err = p.registerClient(loginCtx, discovery)
		if err != nil {
			return loginFailure(err)
		}
	}
	verifier, err := randomBase64URL(32)
	if err != nil {
		return loginFailure(err)
	}
	p.mu.Lock()
	p.verifier = verifier
	p.mu.Unlock()
	authURL, err := p.authorizationURL(discovery, clientID, callback.state, pkceChallenge(verifier))
	if err != nil {
		return loginFailure(err)
	}
	if err := onAuthorization(authURL, callback.accept); err != nil {
		return loginFailure(err)
	}
	code, err := callback.wait(loginCtx)
	if err != nil {
		return loginFailure(err)
	}
	if err := loginCtx.Err(); err != nil {
		return loginFailure(err)
	}
	tokens, err := p.tokenRequest(loginCtx, discovery.metadata.TokenEndpoint, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {redirectHref},
		"resource":      {oauthHref(p.resource)},
	}, clientID, clientSecret)
	if err != nil {
		return loginFailure(err)
	}
	if err := p.saveTokens(tokens); err != nil {
		return loginFailure(err)
	}
	if err := loginCtx.Err(); err != nil {
		return loginFailure(err)
	}
	return nil
}

func (p *OAuthProvider) GetAccessToken(ctx context.Context) (string, error) {
	p.mu.Lock()
	stored, err := p.loadLocked()
	if err != nil {
		p.mu.Unlock()
		return "", err
	}
	if stored.Tokens == nil {
		p.mu.Unlock()
		return "", errOAuthRequired
	}
	if !equalOAuthURL(stored.Tokens.Issuer, oauthHref(p.issuer)) {
		p.mu.Unlock()
		return "", errors.New("MCP OAuth issuer mismatch")
	}
	if stored.ExpiresAt == nil || *stored.ExpiresAt > float64(p.now()+MCPOAuthRefreshSkew.Milliseconds()) {
		token := stored.Tokens.AccessToken
		p.mu.Unlock()
		return token, nil
	}
	if stored.Tokens.RefreshToken == "" {
		p.mu.Unlock()
		return "", errOAuthRequired
	}
	if flight := p.refreshing; flight != nil {
		p.mu.Unlock()
		select {
		case <-flight.done:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		if flight.err != nil {
			return "", flight.err
		}
		return flight.tokens.AccessToken, nil
	}
	flight := &refreshFlight{done: make(chan struct{})}
	p.refreshing = flight
	p.mu.Unlock()
	tokens, err := p.refresh(ctx)
	flight.tokens, flight.err = tokens, err
	close(flight.done)
	p.mu.Lock()
	if p.refreshing == flight {
		p.refreshing = nil
	}
	p.mu.Unlock()
	if err != nil {
		return "", err
	}
	return tokens.AccessToken, nil
}

func (p *OAuthProvider) refresh(ctx context.Context) (*OAuthTokens, error) {
	p.mu.Lock()
	epoch := p.epoch
	stored, err := p.loadLocked()
	if err != nil {
		p.mu.Unlock()
		return nil, err
	}
	tokens := stored.Tokens
	clientID, clientSecret, err := p.clientCredentialsLocked(stored)
	discovery := p.discovery
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if tokens == nil || tokens.RefreshToken == "" || clientID == "" {
		return nil, errOAuthRequired
	}
	if !equalOAuthURL(tokens.Issuer, oauthHref(p.issuer)) {
		return nil, errors.New("MCP OAuth issuer mismatch")
	}
	if discovery == nil {
		discovery, err = p.discover(ctx)
		if err != nil {
			return nil, err
		}
		p.mu.Lock()
		p.discovery = discovery
		p.mu.Unlock()
	}
	updated, err := p.tokenRequest(ctx, discovery.metadata.TokenEndpoint, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tokens.RefreshToken},
		"resource":      {oauthHref(p.resource)},
	}, clientID, clientSecret)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	current := p.epoch
	p.mu.Unlock()
	if current != epoch {
		return nil, errors.New("OAuth operation revoked")
	}
	if err := p.saveTokens(updated); err != nil {
		return nil, err
	}
	return updated, nil
}

func (p *OAuthProvider) Logout() error {
	p.mu.Lock()
	p.epoch++
	cancel := p.loginCancel
	callback := p.callback
	flight := p.refreshing
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if callback != nil {
		callback.cancel()
	}
	if flight != nil {
		<-flight.done
	}
	p.persistMu.Lock()
	defer p.persistMu.Unlock()
	if err := p.store.Clear(); err != nil {
		return err
	}
	p.mu.Lock()
	p.credentials = nil
	p.discovery = nil
	p.verifier = ""
	p.mu.Unlock()
	return nil
}

type oauthTransport struct {
	provider *OAuthProvider
	base     http.RoundTripper
}

// TransportRoundTripper pins requests to the exact MCP endpoint, injects the
// bearer token, strips cookies, and rejects redirects.
func (p *OAuthProvider) TransportRoundTripper(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &oauthTransport{provider: p, base: base}
}

func (t *oauthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u, err := secureOAuthURL(req.URL.String())
	if err != nil {
		return nil, err
	}
	if !equalOAuthURL(u.String(), oauthHref(t.provider.serverURL)) {
		return nil, errors.New("MCP credential endpoint mismatch")
	}
	token, err := t.provider.GetAccessToken(req.Context())
	if err != nil {
		return nil, err
	}
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+token)
	clone.Header.Del("Cookie")
	resp, err := t.base.RoundTrip(clone)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_ = resp.Body.Close()
		return nil, errors.New("MCP transport redirects are forbidden")
	}
	return resp, nil
}
