package remote

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

const (
	MCPAppExpired           = "This app is no longer connected to its MCP server. Generate it again."
	MCPAppToolUnavailable   = "This tool is not available to the app."
	MCPAppPermissionDenied  = "Permission denied."
	MCPAppAgentDisconnected = "Agent is not connected."
)

type mcpAppHandle struct {
	SessionID  string
	Cwd        string
	MCPManager *mcp.Manager
	Registry   *tools.Registry
	Checker    *permissions.Checker
	Hooks      *hooks.Engine
	ToolFilter func(string) bool
}

type mcpAppEntry struct {
	payload   mcp.McpAppToolResult
	client    *mcp.Client
	sessionID string
}

type remoteMcpApps struct {
	mu       sync.Mutex
	apps     map[string]mcpAppEntry
	requests map[uint64]context.CancelFunc
	nextID   uint64
}

func newRemoteMcpApps() *remoteMcpApps {
	return &remoteMcpApps{apps: map[string]mcpAppEntry{}, requests: map[uint64]context.CancelFunc{}}
}

func (r *remoteMcpApps) Register(payload mcp.McpAppToolResult, handle mcpAppHandle) {
	if payload.McpApp == nil || handle.MCPManager == nil {
		return
	}
	client := handle.MCPManager.GetClient(payload.McpApp.ServerName)
	if client == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.apps[payload.ToolID] = mcpAppEntry{payload: payload, client: client, sessionID: handle.SessionID}
}

func (r *remoteMcpApps) Entries() []mcp.McpAppToolResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries := make([]mcp.McpAppToolResult, 0, len(r.apps))
	for _, entry := range r.apps {
		entries = append(entries, entry.payload)
	}
	return entries
}

func (r *remoteMcpApps) Clear() {
	r.mu.Lock()
	r.apps = map[string]mcpAppEntry{}
	controllers := make([]context.CancelFunc, 0, len(r.requests))
	for _, cancel := range r.requests {
		controllers = append(controllers, cancel)
	}
	r.requests = map[uint64]context.CancelFunc{}
	r.mu.Unlock()
	for _, cancel := range controllers {
		cancel()
	}
}

func (r *remoteMcpApps) Request(ctx context.Context, request mcp.McpAppRequest, handle mcpAppHandle, onPermission tools.PermissionHandler) (any, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r.mu.Lock()
	r.nextID++
	requestID := r.nextID
	r.requests[requestID] = cancel
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.requests, requestID)
		r.mu.Unlock()
	}()

	validate := func() (mcpAppEntry, error) {
		if err := ctx.Err(); err != nil {
			return mcpAppEntry{}, err
		}
		r.mu.Lock()
		entry, ok := r.apps[request.AppID]
		r.mu.Unlock()
		if !ok || entry.sessionID != handle.SessionID || entry.payload.McpApp == nil ||
			handle.MCPManager == nil || handle.MCPManager.GetClient(entry.payload.McpApp.ServerName) != entry.client {
			return mcpAppEntry{}, errors.New(MCPAppExpired)
		}
		return entry, nil
	}

	entry, err := validate()
	if err != nil {
		return nil, err
	}
	app := entry.payload.McpApp
	resource := request.Method == "read_resource"
	name, _ := request.Params["name"].(string)
	uri, _ := request.Params["uri"].(string)
	args, _ := request.Params["arguments"].(map[string]any)
	toolName := mcp.BuildMCPToolName(app.ServerName, name)
	category := tools.CategoryCommand
	var reader tools.Tool
	if resource {
		if strings.HasPrefix(uri, mcp.MCPAppURIPrefix) && uri != app.ResourceURI {
			return nil, errors.New("Invalid MCP Apps resource")
		}
		toolName = mcp.ResourceReadTool
		category = tools.CategoryRead
		args = map[string]any{"server": app.ServerName, "uri": uri}
		if handle.Registry == nil {
			return nil, errors.New(MCPAppToolUnavailable)
		}
		reader = handle.Registry.Get(toolName)
		if reader == nil {
			return nil, errors.New(MCPAppToolUnavailable)
		}
	} else {
		if args == nil {
			args = map[string]any{}
		}
		tool, ok := entry.client.GetTool(name)
		if !ok {
			return nil, errors.New(MCPAppToolUnavailable)
		}
		ui, _ := tool.Meta["ui"].(map[string]any)
		if visibility, ok := ui["visibility"].([]any); ok && !slices.Contains(visibility, any("app")) {
			return nil, errors.New(MCPAppToolUnavailable)
		}
	}
	validateAccess := func() error {
		current, err := validate()
		if err != nil {
			return err
		}
		if current.client != entry.client || (resource && handle.Registry.Get(toolName) != reader) ||
			(handle.ToolFilter != nil && !handle.ToolFilter(toolName)) {
			return errors.New(MCPAppToolUnavailable)
		}
		return nil
	}
	if err := validateAccess(); err != nil {
		return nil, err
	}
	if handle.Hooks != nil {
		rejected, reason := handle.Hooks.FirePreToolHooks(toolName, args, hooks.HookRuntimeOptions{Cwd: handle.Cwd, Abort: ctx})
		if rejected {
			return nil, fmt.Errorf("Rejected by hook: %s", reason)
		}
	}
	if err := validateAccess(); err != nil {
		return nil, err
	}
	if handle.Checker == nil {
		return nil, errors.New(MCPAppPermissionDenied)
	}
	decision := handle.Checker.CheckNamed(toolName, category, args)
	if decision.Effect == permissions.Deny {
		return nil, fmt.Errorf("Permission denied: %s", decision.Reason)
	}
	if decision.Effect == permissions.Ask {
		if onPermission == nil {
			return nil, errors.New(MCPAppPermissionDenied)
		}
		patterns := handle.Checker.RememberPatterns(toolName, args)
		desc := formatPermissionDesc(toolName, args, decision)
		response := onPermission(ctx, tools.PermissionRequest{ToolName: toolName, Desc: desc, Args: args, RememberPatterns: patterns, ToolCallID: request.RequestID})
		if validateErr := validateAccess(); validateErr != nil {
			return nil, validateErr
		}
		if response == int(permissionsResponseDeny) {
			return nil, errors.New(MCPAppPermissionDenied)
		}
		if response == int(permissionsResponseAllowAlways) {
			_ = handle.Checker.AllowAlways(toolName, args, patterns)
		}
	}
	if err := validateAccess(); err != nil {
		return nil, err
	}
	var result any
	switch {
	case !resource:
		result, err = entry.client.CallToolResult(ctx, name, args)
	case strings.HasPrefix(uri, mcp.MCPAppURIPrefix):
		result, err = entry.client.ReadAppResource(ctx, uri, app.ToolName)
	default:
		result, err = entry.client.ReadResource(ctx, uri)
	}
	if err != nil {
		return nil, err
	}
	if err := validateAccess(); err != nil {
		return nil, err
	}
	return result, nil
}

type permissionsResponse int

const (
	permissionsResponseAllow permissionsResponse = iota
	permissionsResponseDeny
	permissionsResponseAllowAlways
)

func formatPermissionDesc(toolName string, args map[string]any, decision permissions.Decision) string {
	var parts []string
	if decision.Reason != "" {
		parts = append(parts, decision.Reason)
	}
	if toolName == "ApplyPatch" {
		parts = append(parts, permissions.DescribeToolAction(toolName, args))
	} else if command, ok := args["command"].(string); ok && command != "" {
		parts = append(parts, "Command: "+command)
	} else if path, ok := args["file_path"].(string); ok && path != "" {
		parts = append(parts, "File: "+path)
	}
	return strings.Join(parts, "\n")
}
