package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
)

func (m Model) mcpStatus() string {
	if m.mcpMgr == nil {
		return "No MCP servers configured."
	}
	connected := m.mcpMgr.ConnectedServers()
	lines := []string{"No MCP servers connected."}
	if len(connected) > 0 {
		lines = []string{fmt.Sprintf("MCP servers (%d):", len(connected))}
		for _, server := range connected {
			lines = append(lines, "  · "+server)
		}
		lines = append(lines, fmt.Sprintf("Tools: %d total", bootstrap.CountMcpTools(m.registry)))
	}
	if missing := m.mcpMgr.MissingServers(m.mcpConfigs); len(missing) > 0 {
		lines = append(lines, "Not connected: "+strings.Join(missing, ", "))
	}
	return strings.Join(lines, "\n")
}

func (m Model) runMCPCommand(args string) (tea.Model, tea.Cmd) {
	if m.mcpConnecting {
		m.pendingMCPCommands = append(m.pendingMCPCommands, args)
		m.commandBusy = true
		return m, nil
	}
	m.activityError = ""
	m.mcpCommandCtx, m.cancelMCPCommand = context.WithCancel(m.lifeCtx)
	cmd := mcp.ParseCommand(args)
	m.commandBusy = true
	if cmd.Action == "reload" && cmd.Server == "" {
		return m, func() tea.Msg { return m.loadResources() }
	}
	host := mcp.CommandHost{Registry: m.registry, Ask: m.askChoice, SessionID: m.sessionID}
	if m.ag != nil {
		host.Checker = m.ag.Checker
	}
	host.Permission = m.requestHostPermission
	return m, func() tea.Msg { return mcpCommandDone(m.mcpMgr.RunCommand(m.mcpCommandCtx, cmd, host)) }
}
func (m Model) reloadMCP() (tea.Model, tea.Cmd) {
	if len(m.mcpConfigs) > 0 {
		names := []string{}
		for _, server := range m.mcpConfigs {
			names = append(names, server.Name)
		}
		m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: "Reloading MCP server(s): " + strings.Join(names, ", ")})
	}
	bootstrap.RemoveMcpTools(m.registry)
	mcp.RetractMcpInstructions(m.conversation, m.mcpAnnounced)
	if m.mcpMgr == nil && len(m.mcpConfigs) > 0 {
		m.mcpMgr = mcp.NewManager(false)
	}
	mgr, configs, ctx := m.mcpMgr, m.mcpConfigs, m.mcpCommandCtx
	m.mcpConnecting, m.commandBusy = true, true
	return m, func() tea.Msg {
		if len(configs) == 0 {
			if mgr != nil {
				mgr.DisconnectAll()
			}
			return mcpReadyMsg{reload: true, empty: true}
		}
		result := mgr.ReconnectAll(ctx, configs)
		return mcpReadyMsg{result: result, mgr: mgr, reload: true}
	}
}

func (m Model) applyMCPResult(msg mcpReadyMsg) (tea.Model, tea.Cmd) {
	m.mcpConnecting = false
	m.mcpMgr = msg.mgr
	mcp.RegisterResourceTools(m.registry, m.mcpMgr)
	if msg.empty {
		m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: "MCP config reloaded: no MCP servers are configured."})
	} else {
		for _, connected := range msg.result.Tools {
			m.registry.Register(connected.Tool)
		}
		if len(msg.result.Errors) > 0 {
			messages := []string{}
			for _, failure := range msg.result.Errors {
				messages = append(messages, failure.ServerName+": "+failure.Error)
			}
			m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: "MCP errors: " + strings.Join(messages, "; ")})
		}
		if len(msg.result.Tools) > 0 && m.selectedProvider != nil {
			p := m.selectedProvider
			mcp.DecideAndApply(m.registry, p.BaseURL, p.Protocol)
		}
		if m.mcpMgr != nil {
			mcp.SyncMcpInstructions(m.conversation, m.mcpAnnounced, m.mcpMgr)
		}
		if msg.reload {
			message := fmt.Sprintf("MCP reloaded: %d server(s) connected, %d tool(s)", len(m.mcpMgr.ConnectedServers()), bootstrap.CountMcpTools(m.registry))
			m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: message})
		}
	}
	if m.lastState != nil {
		m.registry.RevalidateRestoredTools(m.lastState, bootstrap.ToolSources(m.mcpConfigs, m.authorized))
	}
	m.mcpServerInfo = m.mcpStatus()
	return m.finishMCPCommand()
}

func (m Model) finishMCPCommand() (tea.Model, tea.Cmd) {
	if m.cancelMCPCommand != nil {
		m.cancelMCPCommand()
		m.mcpCommandCtx, m.cancelMCPCommand = nil, nil
	}
	m.commandBusy = false
	if len(m.pendingMCPCommands) > 0 {
		args := m.pendingMCPCommands[0]
		m.pendingMCPCommands = m.pendingMCPCommands[1:]
		return m.runMCPCommand(args)
	}
	return m, m.commitStaticOutput()
}
