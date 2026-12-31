package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/std-uritemplate/std-uritemplate/go/v2"
)

var unsafeCommandText = regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f-\x{9f}\x{202a}-\x{202e}\x{2066}-\x{2069}]`)

func displayCommandText(s string) string {
	return unsafeCommandText.ReplaceAllStringFunc(s, func(match string) string { return fmt.Sprintf("\\u%04x", []rune(match)[0]) })
}

const emptyParameter = "Use empty string"

func templateParameter(answer string) (any, bool) {
	if answer == emptyParameter {
		answer = ""
	}
	if strings.HasPrefix(answer, "[") {
		var items []any
		if json.Unmarshal([]byte(answer), &items) != nil || len(items) > 64 {
			return nil, false
		}
		values := make([]string, len(items))
		for i, item := range items {
			value, ok := item.(string)
			if !ok || len(value) > 8192 {
				return nil, false
			}
			values[i] = value
		}
		return values, true
	}
	if strings.HasPrefix(answer, "\"") && json.Unmarshal([]byte(answer), &answer) != nil {
		return nil, false
	}
	return answer, len(answer) <= 8192
}

var templateSpec = regexp.MustCompile("^(?:[a-zA-Z0-9_]|%[0-9a-fA-F]{2})+(?:[.](?:[a-zA-Z0-9_]|%[0-9a-fA-F]{2})+)*(?:[*]|:[1-9][0-9]{0,3})?$")

func templateNames(raw string) ([]string, bool) {
	var names []string
	for {
		prefix, rest, found := strings.Cut(raw, "{")
		if strings.Contains(prefix, "}") {
			return nil, false
		}
		if !found {
			return names, true
		}
		expr, tail, ok := strings.Cut(rest, "}")
		if !ok || expr == "" {
			return nil, false
		}
		if strings.ContainsRune("+#./;?&", rune(expr[0])) {
			expr = expr[1:]
		}
		for spec := range strings.SplitSeq(expr, ",") {
			if len(names) >= 32 || !templateSpec.MatchString(spec) {
				return nil, false
			}
			name, _, _ := strings.Cut(strings.TrimSuffix(spec, "*"), ":")
			names = append(names, name)
		}
		raw = tail
	}
}

func expandResourceTemplate(ctx context.Context, ask CommandPrompt, server, raw string) (string, string) {
	if len(raw) == 0 || len(raw) > 8192 {
		return "", commandInvalidTemplate
	}
	names, ok := templateNames(raw)
	if !ok {
		return "", commandInvalidTemplate
	}
	vars := stduritemplate.Substitutions{}
	for _, name := range names {
		if _, exists := vars[name]; exists {
			continue
		}
		question := fmt.Sprintf("MCP template parameter %q for %q\nTemplate: %q\nUse Other for a literal string or JSON string array. A quoted JSON string is also accepted.", name, server, raw)
		answer, err := ask(ctx, question, []string{emptyParameter, MCPCommandCancel}, true)
		if err != nil || ctx.Err() != nil || answer == MCPCommandCancel || answer == "" {
			return "", MCPCommandCancelled
		}
		value, ok := templateParameter(answer)
		if !ok {
			return "", commandInvalidTemplate
		}
		vars[name] = value
	}
	uri, err := stduritemplate.Expand(raw, vars)
	if err != nil {
		return "", commandInvalidTemplate
	}
	return uri, ""
}

func pickResource(ctx context.Context, client *Client, server string, templates bool, ask CommandPrompt) (string, string) {
	cursor := ""
	title, empty := "Select an MCP resource", "No MCP resources on this page."
	if templates {
		title, empty = "Select an MCP URI template", "No MCP URI templates on this page."
	}
	seen := map[string]bool{}
	for range maxResourcePages {
		page, err := client.ListResourcePage(ctx, templates, cursor, 2)
		if err != nil || seen[page.NextCursor] || ctx.Err() != nil {
			return "", MCPCommandFailed
		}
		if len(page.Items) == 0 && page.NextCursor == "" {
			return "", empty
		}
		var labels, uris []string
		for _, raw := range page.Items {
			switch item := raw.(type) {
			case *mcp.Resource:
				uris = append(uris, item.URI)
				labels = append(labels, item.Name+" — "+item.URI)
			case *mcp.ResourceTemplate:
				uris = append(uris, item.URITemplate)
				labels = append(labels, item.Name+" — "+item.URITemplate)
			default:
				return "", MCPCommandFailed
			}
		}
		i, msg := pickCommandItem(ctx, ask, title, labels, page.NextCursor != "")
		if msg != "" {
			return "", msg
		}
		if i < 0 {
			cursor = page.NextCursor
			seen[cursor] = true
			continue
		}
		if templates {
			return expandResourceTemplate(ctx, ask, server, uris[i])
		}
		return uris[i], ""
	}
	return "", MCPCommandFailed
}

func (m *Manager) resourceCommand(ctx context.Context, cmd Command, h CommandHost, changed <-chan struct{}) string {
	client := m.GetClient(cmd.Server)
	if client == nil || h.Registry.Get(ResourceReadTool) == nil {
		return MCPCommandFailed
	}
	args := map[string]any{"server": cmd.Server}
	uri := cmd.URI
	if cmd.Action != "read" {
		templates := cmd.Action == "templates"
		if h.Registry.Get(ResourceListTool) == nil || !h.allow(ctx, ResourceListTool, tools.CategoryRead, map[string]any{"server": cmd.Server, "templates": templates}) {
			return MCPCommandFailed
		}
		var msg string
		uri, msg = pickResource(ctx, client, cmd.Server, templates, h.Ask)
		if msg != "" {
			return msg
		}
		if !validResourceURI(uri) {
			return commandInvalidURI
		}
		answer, err := h.Ask(ctx, fmt.Sprintf("Read MCP resource from %q?\nURI: %q", cmd.Server, uri), []string{"Read", MCPCommandCancel}, false)
		if err != nil || answer == "" || answer == MCPCommandCancel {
			return MCPCommandCancelled
		}
		if answer != "Read" {
			return MCPCommandInvalidAnswer
		}
	}
	args["uri"] = uri
	if !h.allow(ctx, ResourceReadTool, tools.CategoryRead, args) {
		return MCPCommandFailed
	}
	select {
	case <-changed:
		return commandStale
	default:
	}
	if ctx.Err() != nil || client != m.GetClient(cmd.Server) {
		return commandStale
	}
	result, err := m.PreviewResource(ctx, cmd.Server, uri, func(data []byte, mime string) (string, error) { return writeResource(h.SessionID, data) })
	if err != nil || ctx.Err() != nil {
		return MCPCommandFailed
	}
	return displayCommandText(result.Output)
}
