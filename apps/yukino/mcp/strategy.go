package mcp

import (
	"net/url"
	"slices"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func IsOfficialAnthropicEndpoint(baseURL string) bool {
	if baseURL == "" {
		return true
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	return OfficialHosts[strings.ToLower(u.Hostname())]
}

func DecideMode(baseURL, protocol string, hasDeferred bool) tools.McpLoadingMode {
	if !hasDeferred {
		return tools.McpLoadingEager
	}
	if protocol == "anthropic" && IsOfficialAnthropicEndpoint(baseURL) {
		return tools.McpLoadingNative
	}
	return tools.McpLoadingDispatch
}

func DecideAndApply(registry *tools.Registry, baseURL, protocol string) tools.McpLoadingMode {
	deferred := slices.ContainsFunc(registry.ListTools(), func(t tools.Tool) bool {
		return strings.HasPrefix(t.Name(), tools.MCPToolPrefix) && tools.IsDeferred(t)
	})
	mode := DecideMode(baseURL, protocol, deferred)
	registry.SetLoadingMode(mode)
	return mode
}
