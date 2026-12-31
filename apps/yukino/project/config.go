package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type ProjectProviderSelection struct {
	Name                          string                    `json:"name"`
	Protocol                      *string                   `json:"protocol,omitempty"`
	BaseURL                       *string                   `json:"base_url,omitempty"`
	Model                         *string                   `json:"model,omitempty"`
	Thinking                      *string                   `json:"thinking,omitempty"`
	SamplingParams                map[string]any            `json:"sampling_params,omitzero"`
	SamplingParamsByThinkingLevel map[string]map[string]any `json:"sampling_params_by_thinking_level,omitzero"`
	ContextWindow                 *int                      `json:"context_window,omitempty"`
	MaxOutputTokens               *int                      `json:"max_output_tokens,omitempty"`
}

type ProjectHook struct {
	ID        string                   `json:"id"`
	Event     string                   `json:"event,omitempty"`
	Condition string                   `json:"condition,omitempty"`
	Action    *config.HookActionConfig `json:"action,omitempty"`
	Reject    *bool                    `json:"reject,omitempty"`
	Once      *bool                    `json:"once,omitempty"`
	Async     *bool                    `json:"async,omitempty"`
	OnError   string                   `json:"on_error,omitempty"`
	Enabled   *bool                    `json:"enabled,omitempty"`
}

type ProjectConfig struct {
	DefaultProvider *int
	Provider        *string
	Providers       []ProjectProviderSelection
	Model           *string
	Endpoint        *string
	Thinking        *string
	Limits          *config.Limits
	config.PreferencesPatch
	ShellPath             *string
	ShellCommandPrefix    *string
	EnableCoordinatorMode *bool
	EnableMemory          *bool
	Prompts               *config.ResourceSettings
	Skills                *config.ResourceSettings
	Workflow              *config.ResourceSettings
	Hooks                 []ProjectHook
	McpServers            []config.MCPServerConfig
	Extensions            []config.ExtensionConfig
	Env                   map[string]string
	fieldOrder            []string
}

func configError(message string) error {
	return &config.ConfigError{Message: message}
}

func ParseProjectConfig(data []byte, path string) (*ProjectConfig, error) {
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, configError(fmt.Sprintf("%s in %s", InvalidProjectYAML, path))
	}
	patch, err := config.ConfigPreferencesPatch(raw)
	if err != nil {
		return nil, configError(fmt.Sprintf("%s in %s (%s)", InvalidProjectConfig, path, err))
	}
	cfg := &ProjectConfig{PreferencesPatch: *patch}
	var issues []string
	fail := func(field string, err error) {
		issues = append(issues, fmt.Sprintf("%s: %v", field, err))
	}
	for field, value := range raw {
		cfg.fieldOrder = append(cfg.fieldOrder, field)
		var err error
		switch field {
		case "default_provider":
			cfg.DefaultProvider, err = config.ParseIntegerAtLeast(value, 0)
		case "provider":
			cfg.Provider, err = nonEmptyString(value)
		case "providers":
			cfg.Providers, err = parseProviderSelections(value)
		case "model":
			cfg.Model, err = nonEmptyString(value)
		case "endpoint":
			cfg.Endpoint, err = urlString(value)
		case "thinking":
			cfg.Thinking, err = thinkingString(value)
		case "limits":
			cfg.Limits, err = config.ParseLimits(value)
		case "theme", "code_mode", "display", "auto_compaction", "auto_retry", "steering_mode", "follow_up_mode":
		case "enable_coordinator_mode":
			cfg.EnableCoordinatorMode, err = boolValue(value)
		case "enable_memory":
			cfg.EnableMemory, err = boolValue(value)
		case "prompts":
			cfg.Prompts, err = config.ParseResourceSettings(value)
		case "skills":
			cfg.Skills, err = config.ParseResourceSettings(value)
		case "workflow":
			cfg.Workflow, err = config.ParseResourceSettings(value)
		case "hooks":
			cfg.Hooks, err = parseProjectHooks(value)
		case "mcp_servers":
			cfg.McpServers, err = parseProjectMcpList(value)
		case "extensions":
			cfg.Extensions, err = config.ParseExtensions(value)
		case "env":
			cfg.Env, err = parseEnvBlock(value)
		case "shell_path":
			cfg.ShellPath, err = nonEmptyString(value)
		case "shell_command_prefix":
			var prefix string
			prefix, err = stringValue(value)
			cfg.ShellCommandPrefix = &prefix
		default:
			err = fmt.Errorf("unrecognized key")
		}
		if err != nil {
			fail(field, err)
		}
	}
	if len(issues) > 0 {
		return nil, configError(fmt.Sprintf("%s in %s (%s)", InvalidProjectConfig, path, strings.Join(issues, ", ")))
	}
	sort.Strings(cfg.fieldOrder)
	return cfg, nil
}

func stringValue(value any) (string, error) {
	s, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("expected a string, got %T", value)
	}
	return s, nil
}

func nonEmptyString(value any) (*string, error) {
	s, err := stringValue(value)
	if err != nil {
		return nil, err
	}
	if s == "" {
		return nil, fmt.Errorf("must not be empty")
	}
	return &s, nil
}

func urlString(value any) (*string, error) {
	s, err := nonEmptyString(value)
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(*s)
	if err != nil || parsed.Scheme == "" {
		return nil, fmt.Errorf("invalid URL")
	}
	return s, nil
}

func thinkingString(value any) (*string, error) {
	s, err := stringValue(value)
	if err != nil {
		return nil, err
	}
	if !config.IsValidThinkingLevel(s) {
		return nil, fmt.Errorf("invalid enum value '%s'", s)
	}
	return &s, nil
}

func boolValue(value any) (*bool, error) {
	b, ok := value.(bool)
	if !ok {
		return nil, fmt.Errorf("expected a boolean, got %T", value)
	}
	return &b, nil
}

func parseProviderSelections(value any) ([]ProjectProviderSelection, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("expected a list, got %T", value)
	}
	out := make([]ProjectProviderSelection, 0, len(list))
	for i, item := range list {
		record, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("[%d]: expected a mapping", i)
		}
		selection := ProjectProviderSelection{}
		for key, entry := range record {
			var err error
			switch key {
			case "name":
				var name *string
				name, err = nonEmptyString(entry)
				if name != nil {
					selection.Name = *name
				}
			case "protocol":
				var protocol string
				protocol, err = stringValue(entry)
				if err == nil && !config.ValidProtocols[protocol] {
					err = fmt.Errorf("invalid enum value '%s'", protocol)
				}
				if err == nil {
					selection.Protocol = &protocol
				}
			case "base_url":
				selection.BaseURL, err = urlString(entry)
			case "model":
				selection.Model, err = nonEmptyString(entry)
			case "thinking":
				selection.Thinking, err = thinkingString(entry)
			case "sampling_params":
				selection.SamplingParams, err = config.ParseSamplingParams(entry)
			case "sampling_params_by_thinking_level":
				selection.SamplingParamsByThinkingLevel, err = config.ParseSamplingByLevel(entry)
			case "context_window":
				selection.ContextWindow, err = config.ParseIntegerAtLeast(entry, 1)
			case "max_output_tokens":
				selection.MaxOutputTokens, err = config.ParseIntegerAtLeast(entry, 1)
			default:
				err = fmt.Errorf("unrecognized key")
			}
			if err != nil {
				return nil, fmt.Errorf("[%d].%s: %w", i, key, err)
			}
		}
		if selection.Name == "" {
			return nil, fmt.Errorf("[%d].name: required", i)
		}
		out = append(out, selection)
	}
	return out, nil
}

func parseProjectHooks(value any) ([]ProjectHook, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("expected a list, got %T", value)
	}
	out := make([]ProjectHook, 0, len(list))
	for i, item := range list {
		record, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("[%d]: expected a mapping", i)
		}
		hook := ProjectHook{}
		for key, entry := range record {
			var err error
			switch key {
			case "id":
				var id *string
				id, err = nonEmptyString(entry)
				if id != nil {
					hook.ID = *id
				}
			case "event":
				hook.Event, err = stringValue(entry)
			case "condition":
				hook.Condition, err = stringValue(entry)
			case "action":
				hook.Action, err = parseHookAction(entry)
			case "reject":
				hook.Reject, err = boolValue(entry)
			case "once":
				hook.Once, err = boolValue(entry)
			case "async":
				hook.Async, err = boolValue(entry)
			case "on_error":
				hook.OnError, err = stringValue(entry)
			case "enabled":
				hook.Enabled, err = boolValue(entry)
			default:
				err = fmt.Errorf("unrecognized key")
			}
			if err != nil {
				return nil, fmt.Errorf("[%d].%s: %w", i, key, err)
			}
		}
		if hook.ID == "" {
			return nil, fmt.Errorf("[%d].id: required", i)
		}
		if hook.Enabled != nil && !*hook.Enabled {
			out = append(out, hook)
			continue
		}
		if hook.Event == "" || hook.Action == nil {
			return nil, fmt.Errorf("[%d]: enabled hooks require event and action", i)
		}
		out = append(out, hook)
	}
	return out, nil
}

func parseHookAction(value any) (*config.HookActionConfig, error) {
	record, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a mapping, got %T", value)
	}
	action := &config.HookActionConfig{}
	for key, entry := range record {
		s, err := stringValue(entry)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		switch key {
		case "type":
			action.Type = s
		case "command":
			action.Command = s
		case "url":
			action.URL = s
		case "method":
			action.Method = s
		case "prompt":
			action.Prompt = s
		default:
			return nil, fmt.Errorf("unrecognized key %q", key)
		}
	}
	if _, ok := record["type"]; !ok {
		return nil, fmt.Errorf("type: required")
	}
	return action, nil
}

func parseEnvBlock(value any) (map[string]string, error) {
	if value == nil {
		return map[string]string{}, nil
	}
	merged := map[string]string{}
	add := func(key string, item any) error {
		s, err := envValueString(item)
		if err != nil {
			return fmt.Errorf("'%s': %w", key, err)
		}
		merged[key] = s
		return nil
	}
	switch block := value.(type) {
	case map[string]any:
		for key, item := range block {
			if err := add(key, item); err != nil {
				return nil, err
			}
		}
	case []any:
		for _, item := range block {
			record, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("list entries must be single-key mappings")
			}
			for key, entry := range record {
				if err := add(key, entry); err != nil {
					return nil, err
				}
			}
		}
	default:
		return nil, fmt.Errorf("expected a mapping or a list of mappings, got %T", value)
	}
	return merged, nil
}

func envValueString(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case bool:
		if v {
			return "true", nil
		}
		return "false", nil
	case int:
		return fmt.Sprintf("%d", v), nil
	case int64:
		return fmt.Sprintf("%d", v), nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	default:
		return "", fmt.Errorf("expected a scalar value, got %T", value)
	}
}

var projectMcpKeys = map[string]bool{
	"name": true, "enabled": true, "command": true, "args": true, "url": true,
	"transport": true, "headers": true, "env": true, "exposure": true, "tool_exposure": true,
}

func parseProjectMcpList(value any) ([]config.MCPServerConfig, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("expected a list, got %T", value)
	}
	out := make([]config.MCPServerConfig, 0, len(list))
	for i, item := range list {
		record, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("[%d]: expected a mapping", i)
		}
		server, err := projectMcpServerFromRecord(record)
		if err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
		out = append(out, server)
	}
	return out, nil
}

func projectMcpServerFromRecord(record map[string]any) (config.MCPServerConfig, error) {
	var server config.MCPServerConfig
	for key := range record {
		if !projectMcpKeys[key] {
			return server, fmt.Errorf("%s: %s", key, InvalidProjectConfig)
		}
	}
	return config.ParseMCPServerConfig(record)
}

func validateMcpServers(servers []config.MCPServerConfig) error {
	if err := config.ValidateMCPServers(servers); err != nil {
		return configError(err.Error())
	}
	return nil
}

var projectLog = logger.CreateChildLogger("project")

func parseMcpFile(data []byte, path string, sources map[string]string) ([]config.MCPServerConfig, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil || top == nil || len(top) > 1 {
		return nil, configError(InvalidMcpError)
	}
	if len(top) == 0 {
		return nil, nil
	}
	raw := top["mcpServers"]
	names, err := objectKeyOrder(raw)
	if err != nil {
		return nil, err
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	var servers []config.MCPServerConfig
	for _, name := range names {
		server, err := parseMcpEntry(name, entries[name])
		if err != nil || sources[name] != "" {
			projectLog.Warn(map[string]any{"path": path, "name": name}, "Skipping invalid or duplicate .mcp.json server.")
			continue
		}
		servers = append(servers, server)
		sources[name] = path
	}
	return servers, nil
}

func parseMcpEntry(name string, raw json.RawMessage) (config.MCPServerConfig, error) {
	var record map[string]any
	if err := json.Unmarshal(raw, &record); err != nil || record == nil {
		return config.MCPServerConfig{}, configError(InvalidMcpError)
	}
	for key := range record {
		if key == "name" || key == "transport" {
			return config.MCPServerConfig{}, configError(InvalidMcpError)
		}
	}
	transport := "http"
	if value, ok := record["type"]; ok {
		if value != "stdio" && value != "http" {
			return config.MCPServerConfig{}, configError(InvalidMcpError)
		}
		transport = value.(string)
		delete(record, "type")
	} else if command, _ := record["command"].(string); command != "" {
		transport = "stdio"
	}
	record["name"] = name
	record["transport"] = transport
	return projectMcpServerFromRecord(record)
}

func objectKeyOrder(raw json.RawMessage) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("expected a JSON object")
	}
	var keys []string
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("expected a string key")
		}
		keys = append(keys, key)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

var envReferenceRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

func expandProjectValue(value string, environment, safe map[string]string) (string, error) {
	var missing bool
	expanded := envReferenceRe.ReplaceAllStringFunc(value, func(match string) string {
		groups := envReferenceRe.FindStringSubmatchIndex(match)
		braced := groups[2] >= 0
		name := ""
		if braced {
			name = match[groups[2]:groups[3]]
		} else {
			name = match[groups[6]:groups[7]]
		}
		if v, ok := environment[name]; ok {
			return v
		}
		if v, ok := safe[name]; ok {
			return v
		}
		if braced && groups[4] >= 0 {
			return match[groups[4]:groups[5]]
		}
		missing = true
		return match
	})
	if missing || envReferenceRe.MatchString(expanded) {
		return "", configError(CredentialReferenceError)
	}
	return expanded, nil
}

func SafeChildEnv() map[string]string {
	safe := map[string]string{}
	for _, key := range safeChildEnvKeys {
		if value, ok := os.LookupEnv(key); ok {
			safe[key] = value
		}
	}
	return safe
}

// PrepareProjectMcpServer expands environment references against explicit
// project values and safe subprocess variables only; global credentials never
// reach project subprocesses.
func PrepareProjectMcpServer(server config.MCPServerConfig, projectEnv map[string]string) (config.MCPServerConfig, error) {
	if err := config.ValidateMCPServers([]config.MCPServerConfig{server}); err != nil {
		return server, configError(InvalidMcpError)
	}
	if server.Enabled != nil && !*server.Enabled {
		disabled := false
		return config.MCPServerConfig{Name: server.Name, Enabled: &disabled}, nil
	}
	safe := SafeChildEnv()
	own := map[string]string{}
	for key, value := range projectEnv {
		own[key] = value
	}
	for key, value := range server.Env {
		own[key] = value
	}
	environment := map[string]string{}
	for key, value := range own {
		expanded, err := expandProjectValue(value, projectEnv, safe)
		if err != nil {
			return server, err
		}
		environment[key] = expanded
	}
	expand := func(value string) (string, error) { return expandProjectValue(value, environment, safe) }
	prepared := server
	prepared.InheritEnv = new(false)
	var err error
	if server.Command != "" {
		if prepared.Command, err = expand(server.Command); err != nil {
			return server, err
		}
	}
	if server.Args != nil {
		prepared.Args = make([]string, len(server.Args))
		for i, arg := range server.Args {
			if prepared.Args[i], err = expand(arg); err != nil {
				return server, err
			}
		}
	}
	if server.URL != "" {
		if prepared.URL, err = expand(server.URL); err != nil {
			return server, err
		}
	}
	if server.Headers != nil {
		prepared.Headers = map[string]string{}
		for key, value := range server.Headers {
			if prepared.Headers[key], err = expand(value); err != nil {
				return server, err
			}
		}
	}
	if server.Command != "" {
		prepared.Env = map[string]string{}
		for key, value := range safe {
			prepared.Env[key] = value
		}
		for key, value := range environment {
			prepared.Env[key] = value
		}
	} else {
		prepared.Env = nil
	}
	if err := validateMcpServers([]config.MCPServerConfig{prepared}); err != nil {
		return server, err
	}
	if prepared.URL != "" {
		parsed, err := url.Parse(prepared.URL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return server, configError(InvalidMcpURLError)
		}
		if parsed.Scheme != "https" && parsed.Scheme != "http" || parsed.User != nil {
			return server, configError(UnsafeMcpURLError)
		}
	}
	return prepared, nil
}

type ProjectSource struct {
	Field string `json:"field"`
	Scope string `json:"scope"`
	Path  string `json:"path,omitempty"`
}

// Overrides carries call-level settings applied after the trusted project
// merge; nil fields leave the merged value untouched.
type Overrides struct {
	Provider              *string
	DefaultProvider       *int
	Model                 *string
	Endpoint              *string
	Thinking              *string
	Limits                *config.Limits
	Theme                 *string
	CodeMode              *config.CodeModePatch
	PermissionMode        *string
	MCPServers            *[]config.MCPServerConfig
	Hooks                 *[]config.HookConfig
	Prompts               *config.ResourceSettings
	ShellPath             *string
	ShellCommandPrefix    *string
	EnableCoordinatorMode *bool
	EnableMemory          *bool
	Sandbox               *config.SandboxYamlConfig
	Env                   map[string]string
}

type MergedProject struct {
	Config         *config.AppConfig
	Sources        []ProjectSource
	ProjectServers []config.MCPServerConfig
	Extensions     []config.ExtensionConfig
}

type selection struct {
	Protocol        *string
	Provider        *string
	DefaultProvider *int
	Model           *string
	Endpoint        *string
	Thinking        *string
	Limits          *config.Limits
}

func projectSelection(cfg *ProjectConfig) selection {
	return selection{Provider: cfg.Provider, DefaultProvider: cfg.DefaultProvider, Model: cfg.Model, Endpoint: cfg.Endpoint, Thinking: cfg.Thinking, Limits: cfg.Limits}
}

func selectedIndex(cfg *config.AppConfig, sel selection) (int, error) {
	index := cfg.DefaultProvider
	if sel.Provider != nil {
		index = -1
		for i, provider := range cfg.Providers {
			if provider.Name == *sel.Provider {
				index = i
				break
			}
		}
	} else if sel.DefaultProvider != nil {
		index = *sel.DefaultProvider
	}
	if index < 0 || len(cfg.Providers) > 0 && index >= len(cfg.Providers) {
		return 0, configError(ProviderMissingError)
	}
	return index, nil
}

func providerIdentity(provider config.ProviderConfig) config.ProviderConfig {
	return config.ProviderConfig{
		Name: provider.Name, Protocol: provider.Protocol, BaseURL: provider.BaseURL,
		Model: provider.Model, APIKey: provider.APIKey,
	}
}

func credentialFreeProvider(provider config.ProviderConfig) config.ProviderConfig {
	out := providerIdentity(provider)
	out.APIKey = ""
	return out
}

func sameURL(a, b string) (bool, error) {
	left, err := url.Parse(a)
	if err != nil {
		return false, err
	}
	right, err := url.Parse(b)
	if err != nil {
		return false, err
	}
	return left.String() == right.String(), nil
}

func providerForTarget(provider config.ProviderConfig, target selection) (config.ProviderConfig, error) {
	if target.Endpoint != nil {
		same, err := sameURL(*target.Endpoint, provider.BaseURL)
		if err != nil {
			return provider, configError(IncompleteProviderError)
		}
		if !same {
			return credentialFreeProvider(provider), nil
		}
	}
	if target.Model != nil && *target.Model != provider.Model || target.Protocol != nil && *target.Protocol != provider.Protocol {
		return providerIdentity(provider), nil
	}
	return provider, nil
}

func applySelection(cfg *config.AppConfig, sel selection) error {
	index, err := selectedIndex(cfg, sel)
	if err != nil {
		return err
	}
	cfg.DefaultProvider = index
	if sel.Provider != nil {
		cfg.Provider = *sel.Provider
	}
	if sel.Model != nil {
		cfg.Model = *sel.Model
	}
	if sel.Endpoint != nil {
		cfg.Endpoint = *sel.Endpoint
	}
	if sel.Thinking != nil {
		cfg.Thinking = *sel.Thinking
	}
	if sel.Limits != nil {
		cfg.Limits = sel.Limits.Clone()
	}
	if index >= len(cfg.Providers) {
		if sel.Model != nil || sel.Endpoint != nil {
			return configError(ProviderRequiredError)
		}
		return nil
	}
	provider, err := providerForTarget(cfg.Providers[index], sel)
	if err != nil {
		return err
	}
	if sel.Model != nil {
		provider.Model = *sel.Model
	}
	if sel.Endpoint != nil {
		provider.BaseURL = *sel.Endpoint
	}
	if sel.Thinking != nil {
		provider.Thinking = *sel.Thinking
	}
	if sel.Limits != nil {
		if sel.Limits.ContextWindow != nil {
			provider.ContextWindow = float64(*sel.Limits.ContextWindow)
		}
		if sel.Limits.MaxOutputTokens != nil {
			provider.MaxOutputTokens = float64(*sel.Limits.MaxOutputTokens)
		}
	}
	cfg.Providers[index] = config.WithProviderDefaults(provider)
	return nil
}

func namedMerge[T any](global, project []T, nameOf func(T) string, disabled func(T) bool) ([]T, error) {
	out := append([]T(nil), global...)
	index := map[string]int{}
	for i, value := range out {
		index[nameOf(value)] = i
	}
	seen := map[string]bool{}
	for _, value := range project {
		name := nameOf(value)
		if seen[name] {
			return nil, configError(DuplicateResourceError)
		}
		seen[name] = true
		at, exists := index[name]
		if disabled(value) {
			if exists {
				out = append(out[:at], out[at+1:]...)
				index = map[string]int{}
				for i, entry := range out {
					index[nameOf(entry)] = i
				}
			}
			continue
		}
		if exists {
			out[at] = value
		} else {
			index[name] = len(out)
			out = append(out, value)
		}
	}
	return out, nil
}

func mergeProjectProviders(global *config.AppConfig, selections []ProjectProviderSelection) ([]config.ProviderConfig, error) {
	seen := map[string]bool{}
	out := make([]config.ProviderConfig, 0, len(selections))
	for _, sel := range selections {
		if seen[sel.Name] {
			return nil, configError(DuplicateProviderError)
		}
		seen[sel.Name] = true
		merged := config.ProviderConfig{APIKey: ""}
		for _, existing := range global.Providers {
			if existing.Name != sel.Name {
				continue
			}
			inherited, err := providerForTarget(existing, selection{Endpoint: sel.BaseURL, Model: sel.Model, Protocol: sel.Protocol})
			if err != nil {
				return nil, err
			}
			merged = inherited.Clone()
			break
		}
		merged.Name = sel.Name
		if sel.SamplingParams != nil {
			if merged.SamplingParams == nil {
				merged.SamplingParams = map[string]any{}
			}
			maps.Copy(merged.SamplingParams, sel.SamplingParams)
		}
		for level, params := range sel.SamplingParamsByThinkingLevel {
			if merged.SamplingParamsByThinkingLevel == nil {
				merged.SamplingParamsByThinkingLevel = map[string]map[string]any{}
			}
			if merged.SamplingParamsByThinkingLevel[level] == nil {
				merged.SamplingParamsByThinkingLevel[level] = map[string]any{}
			}
			maps.Copy(merged.SamplingParamsByThinkingLevel[level], params)
		}
		if sel.Protocol != nil {
			merged.Protocol = *sel.Protocol
		}
		if sel.BaseURL != nil {
			merged.BaseURL = *sel.BaseURL
		}
		if sel.Model != nil {
			merged.Model = *sel.Model
		}
		if sel.Thinking != nil {
			merged.Thinking = *sel.Thinking
		}
		if sel.ContextWindow != nil {
			merged.ContextWindow = float64(*sel.ContextWindow)
		}
		if sel.MaxOutputTokens != nil {
			merged.MaxOutputTokens = float64(*sel.MaxOutputTokens)
		}
		if merged.Protocol == "" || merged.BaseURL == "" || merged.Model == "" || !config.ValidProtocols[merged.Protocol] {
			return nil, configError(IncompleteProviderError)
		}
		out = append(out, config.WithProviderDefaults(merged))
	}
	return out, nil
}

func MergeProjectConfig(global *config.AppConfig, discovery *ProjectDiscovery, overrides *Overrides, trusted bool) (*MergedProject, error) {
	cfg := cloneAppConfig(global)
	sourceMap := map[string]ProjectSource{}
	var sourceOrder []string
	setSource := func(source ProjectSource) {
		if _, exists := sourceMap[source.Field]; !exists {
			sourceOrder = append(sourceOrder, source.Field)
		}
		sourceMap[source.Field] = source
	}
	for _, field := range globalConfigFields(cfg) {
		setSource(ProjectSource{Field: field.name, Scope: field.scope, Path: field.path})
	}
	project := discovery.Config
	var projectServers []config.MCPServerConfig
	extensions := cfg.Extensions
	if trusted {
		if project.Prompts != nil {
			cfg.Prompts = project.Prompts.Clone()
			if cfg.Prompts.PathsSet {
				cfg.Prompts.Paths = slices.Clone(discovery.Resources.Prompts)
			}
		}
		if project.Workflow != nil {
			cfg.Workflow = project.Workflow.Clone()
		}
		if project.Skills != nil {
			cfg.Skills.Disabled = append(cfg.Skills.Disabled, project.Skills.Disabled...)
		}
		cfg.RuntimePreferences = config.MergePreferences(cfg.RuntimePreferences, &project.PreferencesPatch)
		if project.ShellPath != nil {
			cfg.ShellPath = *project.ShellPath
		}
		if project.ShellCommandPrefix != nil {
			cfg.ShellCommandPrefix = *project.ShellCommandPrefix
		}
		if project.EnableCoordinatorMode != nil {
			cfg.EnableCoordinatorMode = *project.EnableCoordinatorMode
		}
		if project.EnableMemory != nil {
			cfg.EnableMemory = project.EnableMemory
		}
		for _, field := range project.fieldOrder {
			if field != "env" {
				setSource(ProjectSource{Field: field, Scope: "project", Path: discovery.ConfigPath})
			}
		}
		if project.Providers != nil {
			providers, err := mergeProjectProviders(global, project.Providers)
			if err != nil {
				return nil, err
			}
			cfg.Providers = providers
		}
		if err := applySelection(cfg, projectSelection(project)); err != nil {
			return nil, err
		}
		names := map[string]string{}
		for _, server := range cfg.MCPServers {
			if server.Enabled == nil || *server.Enabled {
				names[utils.MCPNameSegment(server.Name)] = server.Name
			}
		}
		for _, server := range discovery.McpServers {
			path := discovery.McpSources[server.Name]
			fromJSON := path != "" && path != discovery.ConfigPath
			key := utils.MCPNameSegment(server.Name)
			if other, exists := names[key]; fromJSON && exists && other != server.Name && (server.Enabled == nil || *server.Enabled) {
				projectLog.Warn(map[string]any{"path": path, "name": server.Name}, "Skipping invalid or duplicate .mcp.json server.")
				continue
			}
			prepared, err := PrepareProjectMcpServer(server, project.Env)
			if err != nil {
				if !fromJSON {
					return nil, err
				}
				projectLog.Warn(map[string]any{"path": path, "name": server.Name}, "Skipping .mcp.json server with invalid environment or endpoint.")
				continue
			}
			if prepared.Enabled == nil || *prepared.Enabled {
				names[key] = server.Name
			} else if names[key] == server.Name {
				delete(names, key)
			}
			prepared.ProjectRoot = discovery.Cwd
			projectServers = append(projectServers, prepared)
		}
		merged, err := namedMerge(cfg.MCPServers, projectServers,
			func(server config.MCPServerConfig) string { return server.Name },
			func(server config.MCPServerConfig) bool { return server.Enabled != nil && !*server.Enabled })
		if err != nil {
			return nil, err
		}
		cfg.MCPServers = merged
		if len(projectServers) > 0 {
			source := discovery.McpSources[projectServers[len(projectServers)-1].Name]
			setSource(ProjectSource{Field: "mcp_servers", Scope: "project", Path: source})
		}
		if project.Hooks != nil {
			globalHooks := make([]ProjectHook, len(cfg.Hooks))
			for i, hook := range cfg.Hooks {
				id := hook.ID
				if id == "" {
					id = fmt.Sprintf("global:%d", i)
				}
				action := hook.Action
				globalHooks[i] = ProjectHook{
					ID: id, Event: hook.Event, Condition: hook.Condition, Action: &action,
					Reject: &hook.Reject, Once: &hook.Once, Async: &hook.Async, OnError: hook.OnError,
				}
			}
			mergedHooks, err := namedMerge(globalHooks, project.Hooks,
				func(hook ProjectHook) string { return hook.ID },
				func(hook ProjectHook) bool { return hook.Enabled != nil && !*hook.Enabled })
			if err != nil {
				return nil, err
			}
			cfg.Hooks = make([]config.HookConfig, len(mergedHooks))
			for i, hook := range mergedHooks {
				converted := config.HookConfig{ID: hook.ID, Event: hook.Event, Condition: hook.Condition, OnError: hook.OnError}
				if hook.Action != nil {
					converted.Action = *hook.Action
				}
				if hook.Reject != nil {
					converted.Reject = *hook.Reject
				}
				if hook.Once != nil {
					converted.Once = *hook.Once
				}
				if hook.Async != nil {
					converted.Async = *hook.Async
				}
				cfg.Hooks[i] = converted
			}
		}
		if project.Extensions != nil {
			mergedExtensions, err := namedMerge(extensions, project.Extensions,
				func(extension config.ExtensionConfig) string { return extension.Name },
				func(extension config.ExtensionConfig) bool { return extension.Enabled != nil && !*extension.Enabled })
			if err != nil {
				return nil, err
			}
			for i := range mergedExtensions {
				if mergedExtensions[i].Path != "" && !filepath.IsAbs(mergedExtensions[i].Path) {
					mergedExtensions[i].Path = filepath.Join(filepath.Dir(discovery.ConfigPath), mergedExtensions[i].Path)
				}
			}
			extensions = mergedExtensions
			cfg.Extensions = mergedExtensions
		}
	}
	if overrides != nil {
		cfg.RuntimePreferences = config.MergePreferences(cfg.RuntimePreferences, &config.PreferencesPatch{Theme: overrides.Theme, CodeMode: overrides.CodeMode})
		if overrides.Prompts != nil {
			cfg.Prompts = overrides.Prompts.Clone()
		}
		if overrides.PermissionMode != nil {
			cfg.PermissionMode = *overrides.PermissionMode
		}
		if overrides.MCPServers != nil {
			cfg.MCPServers = append([]config.MCPServerConfig(nil), *overrides.MCPServers...)
		}
		if overrides.Hooks != nil {
			cfg.Hooks = append([]config.HookConfig(nil), *overrides.Hooks...)
		}
		if overrides.ShellPath != nil {
			cfg.ShellPath = *overrides.ShellPath
		}
		if overrides.ShellCommandPrefix != nil {
			cfg.ShellCommandPrefix = *overrides.ShellCommandPrefix
		}
		if overrides.EnableCoordinatorMode != nil {
			cfg.EnableCoordinatorMode = *overrides.EnableCoordinatorMode
		}
		if overrides.EnableMemory != nil {
			cfg.EnableMemory = overrides.EnableMemory
		}
		if overrides.Sandbox != nil {
			cfg.Sandbox = overrides.Sandbox
		}
		if overrides.Env != nil {
			cfg.Env = map[string]string{}
			for key, value := range overrides.Env {
				cfg.Env[key] = value
			}
		}
		sel := selection{Provider: overrides.Provider, DefaultProvider: overrides.DefaultProvider, Model: overrides.Model, Endpoint: overrides.Endpoint, Thinking: overrides.Thinking, Limits: overrides.Limits}
		if sel.Provider != nil || sel.DefaultProvider != nil || sel.Model != nil || sel.Endpoint != nil || sel.Thinking != nil || sel.Limits != nil {
			if err := applySelection(cfg, sel); err != nil {
				return nil, err
			}
		}
		for _, field := range overrideFields(overrides) {
			setSource(ProjectSource{Field: field, Scope: "override"})
		}
	}
	if overrides != nil && overrides.MCPServers != nil {
		projectServers = nil
	} else {
		var enabled []config.MCPServerConfig
		for _, server := range projectServers {
			if server.Enabled == nil || *server.Enabled {
				enabled = append(enabled, server)
			}
		}
		projectServers = enabled
	}
	if err := validateMcpServers(cfg.MCPServers); err != nil {
		return nil, err
	}
	sources := make([]ProjectSource, 0, len(sourceOrder))
	for _, field := range sourceOrder {
		sources = append(sources, sourceMap[field])
	}
	return &MergedProject{Config: cfg, Sources: sources, ProjectServers: projectServers, Extensions: extensions}, nil
}

type globalField struct {
	name  string
	scope string
	path  string
	set   bool
}

func globalConfigFields(cfg *config.AppConfig) []globalField {
	path := config.GlobalConfigPath()
	fields := []globalField{
		{name: "default_provider", set: cfg.DefaultProvider != 0},
		{name: "providers", set: len(cfg.Providers) > 0},
		{name: "permission_mode", set: cfg.PermissionMode != ""},
		{name: "theme", set: cfg.Theme != "auto"},
		{name: "display", set: cfg.Display != config.DefaultDisplayPreferences()},
		{name: "auto_retry", set: !cfg.AutoRetry},
		{name: "auto_compaction", set: !cfg.AutoCompaction},
		{name: "steering_mode", set: cfg.SteeringMode != "all"},
		{name: "follow_up_mode", set: cfg.FollowUpMode != "one-at-a-time"},
		{name: "code_mode", set: cfg.CodeMode.Mode != "off" || cfg.CodeMode.InlineBudget != 12000},
		{name: "skills", set: cfg.Skills.PathsSet || len(cfg.Skills.Disabled) > 0},
		{name: "mcp_servers", set: len(cfg.MCPServers) > 0},
		{name: "hooks", set: len(cfg.Hooks) > 0},
		{name: "sandbox", set: cfg.Sandbox != nil},
		{name: "shell_path", set: cfg.ShellPath != ""},
		{name: "shell_command_prefix", set: cfg.ShellCommandPrefix != ""},
		{name: "enable_coordinator_mode", set: cfg.EnableCoordinatorMode},
		{name: "enable_memory", set: cfg.EnableMemory != nil},
		{name: "env", set: len(cfg.Env) > 0},
	}
	for _, field := range []globalField{
		{name: "provider", set: cfg.Provider != ""},
		{name: "model", set: cfg.Model != ""},
		{name: "endpoint", set: cfg.Endpoint != ""},
		{name: "thinking", set: cfg.Thinking != ""},
		{name: "limits", set: cfg.Limits != nil},
		{name: "extensions", set: cfg.Extensions != nil},
		{name: "prompts", set: cfg.Prompts.PathsSet || cfg.Prompts.Disabled != nil},
		{name: "workflow", set: cfg.Workflow.PathsSet || cfg.Workflow.Disabled != nil},
	} {
		if field.set {
			fields = append(fields, field)
		}
	}
	out := make([]globalField, 0, len(fields))
	for _, field := range fields {
		if field.set {
			field.scope = "global"
			field.path = path
		} else {
			field.scope = "default"
		}
		out = append(out, field)
	}
	return out
}

func overrideFields(overrides *Overrides) []string {
	var fields []string
	if overrides.Provider != nil {
		fields = append(fields, "provider")
	}
	if overrides.DefaultProvider != nil {
		fields = append(fields, "default_provider")
	}
	if overrides.Model != nil {
		fields = append(fields, "model")
	}
	if overrides.Endpoint != nil {
		fields = append(fields, "endpoint")
	}
	if overrides.Thinking != nil {
		fields = append(fields, "thinking")
	}
	if overrides.Limits != nil {
		fields = append(fields, "limits")
	}
	if overrides.Theme != nil {
		fields = append(fields, "theme")
	}
	if overrides.CodeMode != nil {
		fields = append(fields, "code_mode")
	}
	if overrides.PermissionMode != nil {
		fields = append(fields, "permission_mode")
	}
	if overrides.MCPServers != nil {
		fields = append(fields, "mcp_servers")
	}
	if overrides.Hooks != nil {
		fields = append(fields, "hooks")
	}
	if overrides.Prompts != nil {
		fields = append(fields, "prompts")
	}
	if overrides.ShellPath != nil {
		fields = append(fields, "shell_path")
	}
	if overrides.ShellCommandPrefix != nil {
		fields = append(fields, "shell_command_prefix")
	}
	if overrides.EnableCoordinatorMode != nil {
		fields = append(fields, "enable_coordinator_mode")
	}
	if overrides.EnableMemory != nil {
		fields = append(fields, "enable_memory")
	}
	if overrides.Sandbox != nil {
		fields = append(fields, "sandbox")
	}
	if overrides.Env != nil {
		fields = append(fields, "env")
	}
	return fields
}

func cloneAppConfig(cfg *config.AppConfig) *config.AppConfig {
	out := *cfg
	out.Extensions = config.CloneExtensions(cfg.Extensions)
	out.Limits = cfg.Limits.Clone()
	out.Prompts = cfg.Prompts.Clone()
	out.Skills = cfg.Skills.Clone()
	out.Workflow = cfg.Workflow.Clone()
	out.Providers = append([]config.ProviderConfig(nil), cfg.Providers...)
	for i := range out.Providers {
		out.Providers[i] = cfg.Providers[i].Clone()
	}
	out.MCPServers = append([]config.MCPServerConfig(nil), cfg.MCPServers...)
	for i := range out.MCPServers {
		server := cfg.MCPServers[i]
		server.Args = slices.Clone(server.Args)
		server.ToolExposure = slices.Clone(server.ToolExposure)
		server.Headers = maps.Clone(server.Headers)
		server.Env = maps.Clone(server.Env)
		if server.Enabled != nil {
			server.Enabled = new(*server.Enabled)
		}
		if server.ExpandEnv != nil {
			server.ExpandEnv = new(*server.ExpandEnv)
		}
		if server.Dynamic != nil {
			server.Dynamic = new(*server.Dynamic)
		}
		if server.InheritEnv != nil {
			server.InheritEnv = new(*server.InheritEnv)
		}
		if server.OAuth != nil {
			server.OAuth = new(*server.OAuth)
			if cb := server.OAuth.Callback; cb != nil {
				server.OAuth.Callback = new(*cb)
				if cb.Port != nil {
					server.OAuth.Callback.Port = new(*cb.Port)
				}
			}
		}
		out.MCPServers[i] = server
	}
	out.Hooks = append([]config.HookConfig(nil), cfg.Hooks...)
	if cfg.Sandbox != nil {
		sandbox := *cfg.Sandbox
		out.Sandbox = &sandbox
	}
	if cfg.EnableMemory != nil {
		enabled := *cfg.EnableMemory
		out.EnableMemory = &enabled
	}
	out.Env = maps.Clone(cfg.Env)
	return &out
}
