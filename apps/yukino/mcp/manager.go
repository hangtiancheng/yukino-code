package mcp

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/parallel"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

type ConnectedTool struct {
	ServerName string
	Tool       *MCPToolWrapper
}

type ConnectError struct {
	ServerName string
	Error      string
}

type ConnectResult struct {
	Tools        []ConnectedTool
	Servers      []string
	Errors       []ConnectError
	Instructions []McpInstruction
}

type ManagerOptions struct {
	AppsEnabled bool
	// OAuthTokenDirectory is the host-selected absolute directory binding MCP
	// OAuth credentials. Without it OAuth login is unavailable.
	OAuthTokenDirectory string
}

type oauthEntry struct {
	provider *OAuthProvider
	url      string
	oauth    *config.MCPOAuthConfig
}

type Manager struct {
	appsEnabled         bool
	oauthTokenDirectory string
	lifecycle           sync.Mutex
	changed             chan struct{}
	diagnostics         map[string]string
	mu                  sync.RWMutex
	clients             map[string]*Client
	order               []string
	configs             map[string]config.MCPServerConfig
	oauth               map[string]oauthEntry
}

func NewManager(appsEnabled bool) *Manager {
	return NewManagerWithOptions(ManagerOptions{AppsEnabled: appsEnabled})
}

func NewManagerWithOptions(options ManagerOptions) *Manager {
	tokenDirectory := options.OAuthTokenDirectory
	if tokenDirectory == "" {
		tokenDirectory = storage.GetYukinoDir()
	}
	return &Manager{
		appsEnabled:         options.AppsEnabled,
		changed:             make(chan struct{}),
		diagnostics:         map[string]string{},
		oauthTokenDirectory: tokenDirectory,
		clients:             map[string]*Client{},
		configs:             map[string]config.MCPServerConfig{},
		oauth:               map[string]oauthEntry{},
	}
}

func (m *Manager) SetOAuthTokenDirectory(directory string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.invalidateLocked()
	m.oauthTokenDirectory = directory
}

// ConnectAll brings up every configured server that has no live connection yet
// and reports what this pass added. Servers already connected are left
// untouched, so calling it again retries only the ones that failed.
func (m *Manager) ConnectAll(ctx context.Context, configs []config.MCPServerConfig) ConnectResult {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	return m.connectAllNow(ctx, configs, false)
}

// ReconnectAll drops every live connection, then brings up the given config
// from scratch.
func (m *Manager) ReconnectAll(ctx context.Context, configs []config.MCPServerConfig) ConnectResult {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	return m.connectAllNow(ctx, configs, true)
}

type connectionResult struct {
	cfg    config.MCPServerConfig
	client *Client
	tools  []MCPTool
	err    error
}

// A separator inside a server or tool name can make different pairs produce the same registry key.
func (m *Manager) rejectToolCollisions(connections []connectionResult) {
	if len(connections) == 0 {
		return
	}
	used := make(map[string]bool)
	m.mu.RLock()
	for _, client := range m.clients {
		for _, name := range client.registryNames() {
			used[name] = true
		}
	}
	m.mu.RUnlock()

	for i := range connections {
		candidate := &connections[i]
		if candidate.err != nil {
			continue
		}
		names := candidate.client.registryNames()
		if slices.ContainsFunc(names, func(name string) bool { return used[name] }) {
			candidate.err = errors.New("MCP sanitized tool name collision")
			candidate.client.Disconnect()
			continue
		}
		for _, name := range names {
			used[name] = true
		}
	}
}

func (m *Manager) connectAllNow(ctx context.Context, configs []config.MCPServerConfig, replace bool) ConnectResult {
	result := ConnectResult{}
	names := make(map[string]string, len(configs))
	for _, cfg := range configs {
		prefix := MCPToolNamePrefix(cfg.Name)
		if _, exists := names[prefix]; exists {
			return ConnectResult{Errors: []ConnectError{{ServerName: cfg.Name, Error: "MCP server name/source collision"}}}
		}
		names[prefix] = cfg.Name
	}
	if replace {
		m.mu.Lock()
		m.oauth = map[string]oauthEntry{}
		m.invalidateLocked()
		clear(m.configs)
		clear(m.diagnostics)
		m.mu.Unlock()
		m.disconnectAllNow()
	}

	m.mu.Lock()
	for name := range m.configs {
		if incoming, ok := names[MCPToolNamePrefix(name)]; ok && incoming != name {
			m.mu.Unlock()
			return ConnectResult{Errors: []ConnectError{{ServerName: incoming, Error: "MCP server name/source collision"}}}
		}
	}
	m.invalidateLocked()
	for _, cfg := range configs {
		m.configs[cfg.Name] = cfg
	}
	m.mu.Unlock()

	var pending []config.MCPServerConfig
	for _, cfg := range configs {
		if cfg.Enabled != nil && !*cfg.Enabled {
			continue
		}
		if m.GetClient(cfg.Name) != nil {
			continue
		}
		pending = append(pending, cfg)
	}

	connections := make([]connectionResult, len(pending))
	parallel.ForLimit(len(pending), 4, func(i int) {
		cfg := pending[i]
		if err := ctx.Err(); err != nil {
			connections[i] = connectionResult{cfg: cfg, err: err}
			return
		}
		options := ClientOptions{}
		if cfg.OAuth != nil {
			provider, err := m.connectOAuthProvider(cfg)
			if err != nil {
				connections[i] = connectionResult{cfg: cfg, err: err}
				return
			}
			options.OAuth = provider
		}
		client := NewClientWithOptions(cfg, m.appsEnabled, options)
		if err := client.Connect(ctx); err != nil {
			client.Disconnect()
			connections[i] = connectionResult{cfg: cfg, err: err}
			return
		}
		tools, err := client.ListTools(ctx)
		if err != nil {
			client.Disconnect()
			connections[i] = connectionResult{cfg: cfg, client: client, err: err}
			return
		}
		connections[i] = connectionResult{cfg: cfg, client: client, tools: tools}
	})
	m.rejectToolCollisions(connections)
	m.mu.Lock()
	defer m.mu.Unlock()

	m.invalidateLocked()
	for _, connection := range connections {
		if connection.err != nil {
			message := connectionDiagnostic(connection.err, connection.client != nil)
			m.diagnostics[connection.cfg.Name] = message
			result.Errors = append(result.Errors, ConnectError{ServerName: connection.cfg.Name, Error: message})
			continue
		}
		delete(m.diagnostics, connection.cfg.Name)
		m.clients[connection.cfg.Name] = connection.client
		m.order = append(m.order, connection.cfg.Name)
		result.Servers = append(result.Servers, connection.cfg.Name)
		for _, tool := range connection.tools {
			if connection.client.exposure(tool.Name) == "hidden" {
				continue
			}
			result.Tools = append(result.Tools, ConnectedTool{ServerName: connection.cfg.Name, Tool: NewMCPToolWrapper(connection.client, connection.cfg.Name, tool)})
		}
		if instructions := connection.client.Instructions(); instructions != "" {
			result.Instructions = append(result.Instructions, McpInstruction{ServerName: connection.cfg.Name, Text: instructions})
		}
	}
	return result
}

func (m *Manager) disconnectAllNow() {
	m.mu.Lock()
	m.invalidateLocked()
	clients, order := m.clients, m.order
	m.clients = map[string]*Client{}
	m.order = nil
	m.mu.Unlock()
	parallel.For(len(order), func(i int) { clients[order[i]].Disconnect() })
}

type ServerState struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Exposure string `json:"exposure"`
	Tools    int    `json:"tools"`
}

func (m *Manager) States() []ServerState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.statesLocked()
}
func (m *Manager) statesLocked() []ServerState {
	states := make([]ServerState, 0, len(m.configs))
	for _, name := range slices.Sorted(maps.Keys(m.configs)) {
		state := ServerState{Name: name, State: "registered", Exposure: m.configs[name].Exposure}
		if state.Exposure == "" {
			state.Exposure = "deferred"
		}
		if client := m.clients[name]; client != nil {
			state.State = "connected"
			client.mu.Lock()
			state.Tools = len(client.tools)
			client.mu.Unlock()
		}
		states = append(states, state)
	}
	return states
}
func (m *Manager) Unregister(name string) {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.disconnect(name)
	m.mu.Lock()
	m.invalidateLocked()
	delete(m.oauth, name)
	delete(m.configs, name)
	delete(m.diagnostics, name)
	m.mu.Unlock()
}

// Disconnect drops one server's live connection, keeping its registration and
// OAuth provider so login/logout and status remain available.
func (m *Manager) Disconnect(name string) {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.disconnect(name)
}
func (m *Manager) disconnect(name string) {
	m.mu.Lock()
	m.invalidateLocked()
	client := m.clients[name]
	delete(m.clients, name)
	for i, entry := range m.order {
		if entry == name {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	m.mu.Unlock()
	if client != nil {
		client.Disconnect()
	}
}

func (m *Manager) cachedOAuthProvider(cfg config.MCPServerConfig, directory string) (*OAuthProvider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if entry, ok := m.oauth[cfg.Name]; ok && entry.url == cfg.URL && reflect.DeepEqual(entry.oauth, cfg.OAuth) {
		return entry.provider, nil
	}
	provider, err := NewOAuthProvider(cfg.URL, *cfg.OAuth, OAuthOptions{TokenDirectory: directory})
	if err != nil {
		return nil, err
	}
	m.oauth[cfg.Name] = oauthEntry{provider: provider, url: cfg.URL, oauth: cfg.OAuth}
	return provider, nil
}

func (m *Manager) connectOAuthProvider(cfg config.MCPServerConfig) (*OAuthProvider, error) {
	expanded, err := connectionConfig(cfg)
	if err != nil {
		return nil, err
	}
	m.mu.RLock()
	directory := m.oauthTokenDirectory
	m.mu.RUnlock()
	if directory == "" {
		return nil, errors.New("Host OAuth token storage is required")
	}
	return m.cachedOAuthProvider(expanded, directory)
}

func (m *Manager) oauthProvider(name string) (*OAuthProvider, error) {
	m.mu.RLock()
	cfg, ok := m.configs[name]
	directory := m.oauthTokenDirectory
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("Unknown MCP server")
	}
	expanded, err := connectionConfig(cfg)
	if err != nil {
		return nil, err
	}
	if expanded.Enabled != nil && !*expanded.Enabled || expanded.OAuth == nil || expanded.URL == "" || directory == "" {
		return nil, errors.New("MCP OAuth is not configured by host")
	}
	return m.cachedOAuthProvider(expanded, directory)
}

// Login runs the interactive OAuth flow for a registered server. The caller
// displays the authorization URL; no browser opens automatically.
func (m *Manager) Login(ctx context.Context, name string, onAuthorization func(authorizationURL string, submit func(callbackURL string) error) error) error {
	provider, err := m.oauthProvider(name)
	if err != nil {
		return err
	}
	return provider.Login(ctx, onAuthorization)
}

func (m *Manager) Logout(name string) error {
	provider, err := m.oauthProvider(name)
	if err != nil {
		return err
	}
	if err := provider.Logout(); err != nil {
		return err
	}
	m.Disconnect(name)
	return nil
}

func (m *Manager) OAuthState(name string) (OAuthStatus, error) {
	provider, err := m.oauthProvider(name)
	if err != nil {
		return OAuthStatus{}, err
	}
	return provider.Status()
}

func (m *Manager) GetClient(name string) *Client {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.clients[name]
}

// ConnectedServers lists every server with a live connection, across all
// connect passes, in connect order.
func (m *Manager) ConnectedServers() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]string(nil), m.order...)
}

// ConnectedInstructions returns instructions advertised by every currently
// connected server.
func (m *Manager) ConnectedInstructions() []McpInstruction {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var instructions []McpInstruction
	for _, name := range m.order {
		if client := m.clients[name]; client != nil {
			if text := client.Instructions(); text != "" {
				instructions = append(instructions, McpInstruction{ServerName: name, Text: text})
			}
		}
	}
	return instructions
}

// MissingServers lists the configured servers that are still not connected.
func (m *Manager) MissingServers(configs []config.MCPServerConfig) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var missing []string
	for _, cfg := range configs {
		if cfg.Enabled != nil && !*cfg.Enabled {
			continue
		}
		if _, connected := m.clients[cfg.Name]; !connected {
			missing = append(missing, cfg.Name)
		}
	}
	return missing
}

func (m *Manager) DisconnectAll() {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.disconnectAllNow()
}
