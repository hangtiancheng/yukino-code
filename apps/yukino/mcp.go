package yukino

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

var mcpCommands = map[string]string{
	"mcp_connect": "MCPConnect", "mcp_disconnect": "MCPConnect", "mcp_register": "MCPRegister", "mcp_unregister": "MCPRegister",
	"mcp_exposure": "MCPRegister", "mcp_login": "MCPConnect", "mcp_logout": "MCPConnect",
	"mcp_read": "McpReadResource", "mcp_resources": "McpResources", "mcp_templates": "McpResources",
}

func (s *AgentSession) authorizeNamed(name string, category tools.ToolCategory, args map[string]any) error {
	return s.authorize(name, uuid.NewString(), args, s.checker.CheckNamed(name, category, args))
}
func (s *AgentSession) manageMCP(command, operation string, args map[string]any) (any, error) {
	ctx := s.runContext
	name := str(args, "server")
	var cfg config.MCPServerConfig
	if command == "mcp_register" {
		raw, _ := args["config"].(map[string]any)
		var err error
		cfg, err = mcp.PrepareRuntimeServer(raw)
		if err != nil {
			return nil, err
		}
		name = cfg.Name
	}
	index := slices.IndexFunc(s.servers, func(c config.MCPServerConfig) bool { return c.Name == name })
	if command == "mcp_register" {
		if index >= 0 {
			return nil, errors.New("MCP server already registered")
		}
	} else {
		if index < 0 {
			return nil, errors.New("unknown MCP server")
		}
		cfg = s.servers[index]
	}
	client := s.mcpMgr.GetClient(name)
	if operation == "McpResources" || operation == "McpReadResource" {
		if client == nil || !s.toolAllowed(operation) {
			return nil, errors.New(mcp.MCPNotConnectedError)
		}
		if err := s.authorizeNamed(operation, tools.CategoryRead, args); err != nil {
			return nil, err
		}
		if command == "mcp_read" {
			uri := str(args, "uri")
			var batch session.PendingArtifacts
			preview, err := s.mcpMgr.PreviewResource(ctx, name, uri, batch.Add)
			if err != nil {
				return nil, err
			}
			if s.persist {
				artifacts := make([]map[string]any, 0, len(preview.Artifacts))
				for _, a := range preview.Artifacts {
					artifacts = append(artifacts, map[string]any{"serverName": a.ServerName, "uri": a.URI, "mimeType": a.MIMEType, "bytes": a.Bytes, "sha256": a.SHA256, "source": map[string]string{"type": "artifact", "artifactId": a.ID}})
				}
				raw, err := json.Marshal(map[string]any{"server": name, "uri": uri, "artifacts": artifacts})
				if err != nil {
					return nil, err
				}
				if err := batch.SaveMessage(s.cwd, s.sessionID, session.Message{Role: "system", Type: "mcp_resource", Content: string(raw), Timestamp: float64(time.Now().UnixMilli()) / 1000}); err != nil {
					return nil, err
				}
			}
			return preview, nil
		}
		limit := 10000
		if n, ok := args["limit"].(float64); ok {
			limit = int(n)
		}
		return client.ListResourcePage(ctx, command == "mcp_templates", str(args, "cursor"), limit)
	}
	preview := map[string]any{"server": name, "action": command, "command": cfg.Command, "args": cfg.Args}
	if cfg.URL != "" {
		u, err := url.Parse(cfg.URL)
		if err != nil {
			return nil, err
		}
		preview["origin"] = u.Scheme + "://" + u.Host
	}
	if err := s.authorizeNamed(operation, tools.CategoryCommand, preview); err != nil {
		return nil, err
	}
	if command == "mcp_login" {
		return nil, s.loginMCP(name, str(args, "callbackUrl"))
	}
	connect := command == "mcp_connect" || command == "mcp_register" && (cfg.Enabled == nil || *cfg.Enabled) || command == "mcp_exposure" && client != nil
	if connect && cfg.Command != "" {
		if s.registry.Get("Bash") == nil {
			return nil, errors.New("Bash is excluded")
		}
		parts := append([]string{cfg.Command}, cfg.Args...)
		for i, p := range parts {
			parts[i] = "'" + strings.ReplaceAll(p, "'", "'\\''") + "'"
		}
		if err := s.authorizeNamed("Bash", tools.CategoryCommand, map[string]any{"command": strings.Join(parts, " ")}); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch command {
	case "mcp_register":
		s.servers = append(s.servers, cfg)
	case "mcp_unregister":
		s.servers = slices.Delete(s.servers, index, index+1)
		s.mcpMgr.Unregister(name)
	case "mcp_disconnect":
		s.mcpMgr.Disconnect(name)
	case "mcp_logout":
		if err := s.mcpMgr.Logout(name); err != nil {
			return nil, err
		}
	case "mcp_connect":
		enabled := true
		cfg.Enabled = &enabled
	case "mcp_exposure":
		exposure := str(args, "exposure")
		if !config.ValidMCPExposure(exposure) {
			return nil, errors.New("invalid exposure")
		}
		cfg = mcp.WithExposure(cfg, str(args, "tool"), exposure)
		s.servers[index] = cfg
		s.mcpMgr.Disconnect(name)
	}
	if command != "mcp_connect" {
		mcp.RemoveServerTools(s.registry, name)
	}
	s.agent().Cache.Invalidate("schema_change")
	if connect || command == "mcp_register" || command == "mcp_exposure" {
		if !connect {
			disabled := false
			cfg.Enabled = &disabled
		}
		result := s.mcpMgr.ConnectAll(ctx, []config.MCPServerConfig{cfg})
		if len(result.Errors) > 0 {
			return nil, errors.New(result.Errors[0].Error)
		}
		for _, item := range result.Tools {
			if s.toolAllowed(item.Tool.Name()) {
				s.registry.Register(item.Tool)
			}
		}
		mcp.DecideAndApply(s.registry, s.provider.BaseURL, s.provider.Protocol)
	}
	return nil, nil
}
func (s *AgentSession) loginMCP(name, callback string) error {
	return s.mcpMgr.Login(s.runContext, name, func(link string, submit func(string) error) error {
		if callback != "" {
			return submit(callback)
		}
		if s.interact == nil {
			return errors.New("MCP authorization requires interaction")
		}
		response, err := s.interact(s.runContext, "mcp_oauth", map[string]any{"authorizationUrl": link}, func(value any) (any, error) {
			if value == nil {
				return nil, nil
			}
			callback, _ := value.(string)
			parsed, err := url.Parse(callback)
			if err != nil || !parsed.IsAbs() {
				return nil, errors.New("invalid callback URL")
			}
			return callback, nil
		})
		if err != nil || response == nil {
			return err
		}
		callback, _ := response.(string)
		return submit(callback)
	})
}
