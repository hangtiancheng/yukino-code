package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type CommandPrompt func(context.Context, string, []string, bool) (string, error)

type CommandHost struct {
	Registry   *tools.Registry
	Checker    *permissions.Checker
	Ask        CommandPrompt
	Permission tools.PermissionHandler
	SessionID  string
}

func (m *Manager) invalidateLocked() {
	if m.changed != nil {
		close(m.changed)
	}
	m.changed = make(chan struct{})
}

func connectionDiagnostic(err error, discovery bool) string {
	var failure *ConnectionError
	switch {
	case errors.As(err, &failure) && failure.Code == MCPConnectionCodeAuth, errors.Is(err, errOAuthRequired):
		return MCPAuthRequiredMessage
	case errors.Is(err, context.DeadlineExceeded):
		return "MCP connection timed out"
	case discovery:
		return "MCP tool discovery failed"
	default:
		return "MCP connection failed"
	}
}

func (m *Manager) commandStatus(name string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var rows []string
	for _, state := range m.statesLocked() {
		if name != "" && state.Name != name {
			continue
		}
		cfg := m.configs[state.Name]
		transport := cfg.Transport
		if cfg.Command != "" {
			transport = "stdio"
		} else if transport == "" {
			transport = "http"
		}
		source, owner := "global", "user-config"
		if cfg.ProjectRoot != "" {
			source, owner = "project", cfg.ProjectRoot
		}
		row := fmt.Sprintf("%q: %s; source=%s; owner=%q; exposure=%s; tools=%d; transport=%s", state.Name, state.State, source, owner, state.Exposure, state.Tools, transport)
		if diagnostic := m.diagnostics[state.Name]; diagnostic != "" {
			row += "\n  " + diagnostic
		}
		if cfg.Enabled != nil && !*cfg.Enabled {
			row += "\n  disabled"
		}
		if cfg.OAuth != nil {
			row += "\n  OAuth configured; use explicit login/logout"
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		if name != "" {
			return MCPCommandUnknownServer
		}
		rows = []string{MCPCommandNoServers}
	}
	return strings.Join(rows, "\n") + "\n\n" + MCPCommandHelp
}

func pickCommandItem(ctx context.Context, ask CommandPrompt, title string, labels []string, next bool) (int, string) {
	var options []string
	for i, label := range labels {
		chars := []rune(strconv.Quote(label))
		if len(chars) > 160 {
			chars = append(chars[:160], '…')
		}
		options = append(options, fmt.Sprintf("%d. %s", i+1, string(chars)))
	}
	if next {
		options = append(options, MCPCommandNext)
	}
	answer, err := ask(ctx, title, append(options, MCPCommandCancel), false)
	if err != nil || ctx.Err() != nil || answer == "" || answer == MCPCommandCancel {
		return -1, MCPCommandCancelled
	}
	if next && answer == MCPCommandNext {
		return -1, ""
	}
	i := slices.Index(options, answer)
	if i < 0 {
		return -1, MCPCommandInvalidAnswer
	}
	return i, ""
}

func (h CommandHost) allow(ctx context.Context, name string, category tools.ToolCategory, args map[string]any) bool {
	if ctx.Err() != nil || h.Checker == nil {
		return false
	}
	d := h.Checker.CheckNamed(name, category, args)
	switch d.Effect {
	case permissions.Allow:
		return true
	case permissions.Ask:
		if h.Permission == nil {
			return false
		}
		response := h.Permission(ctx, tools.PermissionRequest{ToolName: name, ToolCallID: uuid.NewString(), Desc: d.Reason, Args: args, Cwd: h.Checker.Cwd()})
		return response == 0 && ctx.Err() == nil
	default:
		return false
	}
}

func (m *Manager) RunCommand(parent context.Context, cmd Command, h CommandHost) string {
	if parent.Err() != nil {
		return MCPCommandCancelled
	}
	switch cmd.Action {
	case "":
		return commandInvalid
	case "help":
		return MCPCommandHelp
	case "reload":
		if cmd.Server == "" {
			return commandInvalid
		}
	case "read":
		if !validResourceURI(cmd.URI) {
			return commandInvalidURI
		}
	case "status", "resources", "templates", "connect", "disconnect", "login", "logout":
	case "exposure":
		if !config.ValidMCPExposure(cmd.Exposure) {
			return commandInvalid
		}
	default:
		return commandInvalid
	}
	if m == nil {
		if cmd.Server != "" {
			return MCPCommandUnknownServer
		}
		if cmd.Action == "status" {
			return MCPCommandNoServers + "\n\n" + MCPCommandHelp
		}
		return MCPCommandNoServers
	}
	if cmd.Action == "status" {
		return m.commandStatus(cmd.Server)
	}
	m.mu.RLock()
	changed := m.changed
	m.mu.RUnlock()
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	go func() {
		defer close(done)
		select {
		case <-changed:
			cancel()
		case <-ctx.Done():
		}
	}()
	result := m.runCommand(parent, ctx, cmd, h, changed)
	if parent.Err() != nil {
		return MCPCommandCancelled
	}
	return result
}

func (m *Manager) runCommand(parent, ctx context.Context, cmd Command, h CommandHost, changed <-chan struct{}) string {
	if h.Ask == nil {
		h.Ask = func(context.Context, string, []string, bool) (string, error) { return "", context.Canceled }
	}
	if cmd.Server == "" {
		states := m.States()
		for i := 0; i < len(states); i += 2 {
			end := min(i+2, len(states))
			var names []string
			for _, s := range states[i:end] {
				names = append(names, s.Name)
			}
			index, msg := pickCommandItem(ctx, h.Ask, MCPCommandSelectServer, names, end < len(states))
			if msg != "" {
				return msg
			}
			if index >= 0 {
				cmd.Server = names[index]
				break
			}
		}
		if cmd.Server == "" {
			return MCPCommandNoServers
		}
	}
	m.mu.RLock()
	cfg, exists := m.configs[cmd.Server]
	stale := m.changed != changed
	m.mu.RUnlock()
	if stale {
		return commandStale
	}
	if !exists {
		return MCPCommandUnknownServer
	}
	if h.Registry == nil {
		return MCPCommandFailed
	}
	if cmd.Action == "resources" || cmd.Action == "templates" || cmd.Action == "read" {
		return m.resourceCommand(ctx, cmd, h, changed)
	}
	if cmd.Action == "exposure" {
		target := "Server default"
		if cmd.Tool != "" {
			target = fmt.Sprintf("Tool rule: %q", cmd.Tool)
		}
		question := fmt.Sprintf("Apply MCP exposure change?\nServer: %q\n%s\nNew policy: %s\nOther tool rules are preserved; exact rules take precedence over wildcards.", cfg.Name, target, cmd.Exposure)
		answer, err := h.Ask(ctx, question, []string{"Apply", MCPCommandCancel}, false)
		if err != nil || answer == MCPCommandCancel || answer == "" {
			return MCPCommandCancelled
		}
		if answer != "Apply" {
			return MCPCommandInvalidAnswer
		}
		cfg = WithExposure(cfg, cmd.Tool, cmd.Exposure)
	}
	operation := "MCPConnect"
	args := map[string]any{"server": cfg.Name, "action": cmd.Action}
	if cmd.Action == "exposure" {
		operation = "MCPRegister"
		args["exposure"] = cmd.Exposure
		args["tool"] = cmd.Tool
	}
	if !h.allow(ctx, operation, tools.CategoryCommand, args) {
		return MCPCommandFailed
	}
	connect := cmd.Action == "connect" || cmd.Action == "reload" || cmd.Action == "exposure" && m.GetClient(cfg.Name) != nil
	if connect && cfg.Command != "" {
		parts := append([]string{cfg.Command}, cfg.Args...)
		for i, p := range parts {
			parts[i] = "'" + strings.ReplaceAll(p, "'", "'\\''") + "'"
		}
		if h.Registry.Get("Bash") == nil || !h.allow(ctx, "Bash", tools.CategoryCommand, map[string]any{"command": strings.Join(parts, " ")}) {
			return MCPCommandFailed
		}
	}
	select {
	case <-changed:
		return commandStale
	default:
	}
	if ctx.Err() != nil {
		return MCPCommandCancelled
	}
	if cmd.Action == "login" {
		return loginCommand(ctx, cfg.Name, h.Ask, m.Login)
	}
	return m.applyCommand(parent, cmd, h, cfg, connect, changed)
}

func (m *Manager) applyCommand(ctx context.Context, cmd Command, h CommandHost, cfg config.MCPServerConfig, connect bool, changed <-chan struct{}) string {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	select {
	case <-changed:
		return commandStale
	default:
	}
	if ctx.Err() != nil {
		return MCPCommandCancelled
	}
	if cmd.Action == "logout" {
		provider, err := m.oauthProvider(cfg.Name)
		if err != nil || provider.Logout() != nil {
			return MCPCommandFailed
		}
	}
	if cmd.Action != "connect" {
		m.disconnect(cfg.Name)
		RemoveServerTools(h.Registry, cfg.Name)
	}
	if cmd.Action == "exposure" {
		m.mu.Lock()
		m.configs[cfg.Name] = cfg
		m.mu.Unlock()
	}
	if connect {
		enabled := true
		cfg.Enabled = &enabled
		result := m.connectAllNow(ctx, []config.MCPServerConfig{cfg}, false)
		if len(result.Errors) > 0 {
			return MCPCommandFailed
		}
		for _, connected := range result.Tools {
			h.Registry.Register(connected.Tool)
		}

	}
	return fmt.Sprintf("MCP %s completed for %q.", cmd.Action, cfg.Name)
}

func RemoveServerTools(registry *tools.Registry, server string) {
	for _, tool := range registry.ListTools() {
		if w, ok := tool.(*MCPToolWrapper); ok && w.MCPServerName() == server {
			registry.Unregister(tool.Name())
		}
	}
}
