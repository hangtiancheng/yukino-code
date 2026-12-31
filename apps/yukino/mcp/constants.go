package mcp

import "time"

// Heading of announcements that add servers; also the marker history is scanned
// for. Removal-only deltas do not carry it.
const MCPInstructionsMarker = "# MCP Server Instructions"

const (
	MCPToolPrefix        = "mcp__"
	MCPAppsExtension     = "io.modelcontextprotocol/ui"
	MCPAppMIMEType       = "text/html;profile=mcp-app"
	MCPAppURIPrefix      = "ui://"
	MCPNameSep           = "__"
	MCPNotConnectedError = "Not connected"
)

const (
	MCPRequestTimeout      = 30 * time.Second
	MCPOAuthCallbackTTL    = 5 * time.Minute
	MCPOAuthRefreshSkew    = 30 * time.Second
	MCPOAuthCallbackPath   = "/mcp/oauth/callback"
	MCPOAuthRequired       = "MCP OAuth login required; automatic login is disabled"
	MCPConnectionCodeAuth  = "AUTH_REQUIRED"
	MCPAuthRequiredMessage = "MCP authentication required; automatic login is disabled"
)

const (
	MCPCommandCancel        = "Cancel"
	MCPCommandNext          = "Next"
	MCPCommandWait          = "Wait for loopback callback"
	MCPCommandCancelled     = "MCP command cancelled."
	MCPCommandNoServers     = "No MCP servers registered."
	MCPCommandSelectServer  = "Select an MCP server"
	MCPCommandUnknownServer = "Unknown MCP server. Use /mcp status."
	MCPCommandInvalidAnswer = "Invalid MCP selection; no action was applied."
	MCPCommandInvalidOAuth  = "Invalid, expired, or wrong-session MCP OAuth callback."
	MCPCommandFailed        = "MCP command failed, was denied, or authorization was revoked. No automatic retry."
)

// Beta header for official endpoints; defer_loading and tool_reference both
// require it.
const NativeToolUseBeta = "advanced-tool-use-2025-11-20"

var OfficialHosts = map[string]bool{"api.anthropic.com": true}

// MCP image content uses {type:"image", data, mimeType}; providers use
// {type:"image", source:{type:"base64", media_type, data}}. Unsupported mime
// types degrade to a text placeholder.
var MCPImageMediaTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

const MCPCommandHelp = `MCP commands:
/mcp [status [server]] — status only; never connects or retries
/mcp connect|disconnect|login|logout [server]
/mcp reload <server> — reload one server; bare reload is host-global
/mcp resources|templates [server] — pick, preview URI, then explicitly read
/mcp read [server] <uri>
/mcp exposure [server] direct|deferred|code-mode|hidden [tool-rule] — confirm before applying
Quote names containing spaces. Omitted servers use the existing AskUser dock.
Login displays the returned authorization URL; no browser opens automatically. Paste a full callback URL via Other, wait for loopback, or cancel.
Resource results stay host-facing; reading does not automatically add model input.`
