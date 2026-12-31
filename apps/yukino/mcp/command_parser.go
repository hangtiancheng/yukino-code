package mcp

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

const (
	commandInvalid         = "Invalid MCP command or arguments. Use /mcp help."
	commandStale           = "MCP authorization or server configuration changed; start a new command."
	commandInvalidURI      = "Invalid MCP resource URI; Apps resources require the dedicated Apps host."
	commandInvalidTemplate = "Invalid or oversized MCP URI template parameters."
)

type Command struct {
	Action, Server, URI, Exposure, Tool string
}

func commandWords(input string) []string {
	var parts []string
	var value strings.Builder
	var quote rune
	started := false
	for len(input) > 0 {
		r, n := utf8.DecodeRuneInString(input)
		input = input[n:]
		if r == '\\' && quote != '\'' && len(input) > 0 {
			next, size := utf8.DecodeRuneInString(input)
			if unicode.IsSpace(next) || strings.ContainsRune("\\\"'", next) {
				value.WriteRune(next)
				input = input[size:]
				started = true
				continue
			}
		}
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				value.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			started = true
		case unicode.IsSpace(r):
			if started {
				parts = append(parts, value.String())
				value.Reset()
				started = false
			}
		default:
			value.WriteRune(r)
			started = true
		}
	}
	if quote != 0 {
		return nil
	}
	if started {
		parts = append(parts, value.String())
	}
	if len(parts) == 0 {
		return []string{"status"}
	}
	return parts
}

func ParseCommand(input string) Command {
	if len(input) > 32<<10 {
		return Command{}
	}
	words := commandWords(input)
	if len(words) == 0 || slices.Contains(words, "") {
		return Command{}
	}
	cmd := Command{Action: words[0]}
	rest := words[1:]
	switch cmd.Action {
	case "help":
		if len(rest) != 0 {
			return Command{}
		}
	case "status", "connect", "disconnect", "login", "logout", "resources", "templates", "reload":
	case "read":
		if len(rest) < 1 || len(rest) > 2 {
			return Command{}
		}
		cmd.URI = rest[len(rest)-1]
		rest = rest[:len(rest)-1]
	case "exposure":
		if len(rest) > 1 && config.ValidMCPExposure(rest[1]) {
			cmd.Server = rest[0]
			rest = rest[1:]
		}
		if len(rest) < 1 || len(rest) > 2 || !config.ValidMCPExposure(rest[0]) {
			return Command{}
		}
		cmd.Exposure = rest[0]
		if len(rest) == 2 {
			cmd.Tool = rest[1]
		}
		return cmd
	default:
		return Command{}
	}
	if len(rest) > 1 {
		return Command{}
	}
	if len(rest) == 1 {
		cmd.Server = rest[0]
	}
	return cmd
}

func validResourceURI(raw string) bool {
	if len(raw) > maxResourceURILength || strings.ContainsAny(raw, "{}") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.IsAbs() && u.Scheme != "ui" && u.User == nil
}

func WithExposure(cfg config.MCPServerConfig, tool, exposure string) config.MCPServerConfig {
	if tool == "" {
		cfg.Exposure = exposure
		return cfg
	}
	cfg.ToolExposure = slices.Clone(cfg.ToolExposure)
	for i, rule := range cfg.ToolExposure {
		if rule.Tool == tool {
			cfg.ToolExposure[i].Exposure = exposure
			return cfg
		}
	}
	cfg.ToolExposure = append(cfg.ToolExposure, config.MCPExposureRule{Tool: tool, Exposure: exposure})
	return cfg
}
