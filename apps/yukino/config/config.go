package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

type ConfigError struct {
	Message string
}

func (e *ConfigError) Error() string { return e.Message }

func ResolveAPIKey(p *ProviderConfig) string {
	if p.APIKey != "" {
		return p.APIKey
	}
	envVar := EnvKeyMap[p.Protocol]
	if envVar == "" {
		return ""
	}
	return os.Getenv(envVar)
}

type MCPExposureRule struct {
	Tool     string `json:"tool"`
	Exposure string `json:"exposure"`
}

func ValidMCPExposure(v string) bool {
	return v == "hidden" || v == "code-mode" || v == "deferred" || v == "direct"
}

type MCPOAuthCallbackConfig struct {
	Mode        string `json:"mode"`
	Port        *int   `json:"port,omitempty"`
	RedirectURI string `json:"redirect_uri,omitempty"`
}

type MCPOAuthConfig struct {
	Issuer       string                  `json:"issuer"`
	Resource     string                  `json:"resource,omitempty"`
	ClientID     string                  `json:"client_id,omitempty"`
	ClientSecret string                  `json:"client_secret,omitempty"`
	Registration string                  `json:"registration,omitempty"`
	Scope        string                  `json:"scope,omitempty"`
	Callback     *MCPOAuthCallbackConfig `json:"callback,omitempty"`
}

// JSON field order is part of the session tool source fingerprint.
type MCPServerConfig struct {
	Runtime      bool              `json:"-" yaml:"-"`
	Name         string            `json:"name"`
	Enabled      *bool             `json:"enabled,omitempty"`
	Command      string            `json:"command,omitempty"`
	Args         []string          `json:"args,omitzero"`
	URL          string            `json:"url,omitempty"`
	Transport    string            `json:"transport,omitempty"`
	Headers      map[string]string `json:"headers,omitzero"`
	Env          map[string]string `json:"env,omitzero"`
	InheritEnv   *bool             `json:"inherit_env,omitempty" yaml:"-"`
	ExpandEnv    *bool             `json:"expand_env,omitempty"`
	Dynamic      *bool             `json:"dynamic,omitempty"`
	ProjectRoot  string            `json:"cwd,omitempty" yaml:"-"`
	Exposure     string            `json:"exposure,omitempty"`
	ToolExposure []MCPExposureRule `json:"tool_exposure,omitzero"`
	OAuth        *MCPOAuthConfig   `json:"oauth,omitempty"`
}

func (c MCPServerConfig) InheritsEnvironment() bool {
	return c.ProjectRoot == "" && !c.Runtime && (c.InheritEnv == nil || *c.InheritEnv)
}

type HookActionConfig struct {
	Type    string `json:"type"`
	Command string `json:"command,omitempty"`
	URL     string `json:"url,omitempty"`
	Method  string `json:"method,omitempty"`
	Prompt  string `json:"prompt,omitempty"`
}

type HookConfig struct {
	ID        string
	Event     string
	Condition string
	Action    HookActionConfig
	Reject    bool
	Once      bool
	Async     bool
	OnError   string
}

type SandboxYamlConfig struct {
	Enabled       *bool
	AutoAllow     *bool
	EnableNetwork *bool
}

// SandboxEnabled mirrors config?.enabled ?? false.
func (c *SandboxYamlConfig) SandboxEnabled() bool {
	return c != nil && c.Enabled != nil && *c.Enabled
}

// SandboxAutoAllow mirrors config?.auto_allow ?? false.
func (c *SandboxYamlConfig) SandboxAutoAllow() bool {
	return c != nil && c.AutoAllow != nil && *c.AutoAllow
}

// SandboxNetworkEnabled mirrors config?.enable_network ?? true.
func (c *SandboxYamlConfig) SandboxNetworkEnabled() bool {
	return c == nil || c.EnableNetwork == nil || *c.EnableNetwork
}

type CodeModeConfig struct {
	Mode         string `json:"mode"`
	InlineBudget int    `json:"inline_budget"`
}

func defaultConfig() *AppConfig {
	return &AppConfig{RuntimePreferences: DefaultRuntimePreferences()}
}

type AppConfig struct {
	Prompts, Skills, Workflow           ResourceSettings
	Extensions                          []ExtensionConfig
	Limits                              *Limits
	Provider, Model, Endpoint, Thinking string
	RuntimePreferences
	DefaultProvider       int
	Providers             []ProviderConfig
	PermissionMode        string
	MCPServers            []MCPServerConfig
	Hooks                 []HookConfig
	Sandbox               *SandboxYamlConfig
	ShellPath             string
	ShellCommandPrefix    string
	EnableCoordinatorMode bool
	// Whether auto memory is enabled: gates index injection, recall, and
	// background extraction, plus consolidation. Defaults to enabled;
	// `enable_memory: false` turns the whole automatic memory pipeline off.
	// Left a pointer so "not set" and "explicitly false" stay distinguishable.
	EnableMemory *bool
	// Environment defaults applied only to unset variables.
	Env map[string]string
}

func (c *AppConfig) MemoryEnabled() bool { return c.EnableMemory == nil || *c.EnableMemory }

// ApplyConfigEnv fills only variables that are unset in the real environment —
// explicit environment always wins. Idempotent: repeated config loads never
// clobber anything.
func ApplyConfigEnv(env map[string]string) {
	for key, value := range env {
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
}

// HydrateConfigEnv fills the process environment from the global config's env
// block before anything reads it. Tolerant by design: a missing or broken
// config is reported by the real LoadConfig call later; hydration must never
// block startup.
func HydrateConfigEnv() {
	_, _ = LoadConfig("", LoadOptions{AllowEmptyProviders: true})
}

// yamlLineRE extracts the position from yaml.v3 messages such as
// "line 3: mapping values are not allowed in this context" and from the
// per-error lines of its unmarshal TypeErrors.
var yamlLineRE = regexp.MustCompile(`line (\d+): ?`)

// yamlErrorDetail reports a parse failure as reason + line only, keeping the
// message shape stable and free of raw parser internals.
func yamlErrorDetail(err error) string {
	message := strings.TrimPrefix(err.Error(), "yaml: ")
	if loc := yamlLineRE.FindStringSubmatchIndex(message); loc != nil {
		reason := strings.TrimSpace(message[loc[1]:])
		if newline := strings.IndexByte(reason, '\n'); newline >= 0 {
			reason = strings.TrimSpace(reason[:newline])
		}
		if reason == "" {
			reason = YAMLParseError
		}
		return fmt.Sprintf("%s (line %s)", reason, message[loc[2]:loc[3]])
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return YAMLParseError
	}
	return message
}

func loadSingleFile(path string) (*AppConfig, error) {
	data, err := storage.ReadPrivateFileSync(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, &ConfigError{Message: fmt.Sprintf("Invalid YAML in %s: %s", path, yamlErrorDetail(err))}
	}
	cfg, err := parseAppConfig(raw)
	if err != nil {
		return nil, &ConfigError{Message: fmt.Sprintf("Invalid configuration in %s: %s", path, err)}
	}
	for i, entry := range cfg.Skills.Paths {
		if !filepath.IsAbs(entry) {
			entry = filepath.Join(filepath.Dir(path), entry)
		}
		absolute, err := filepath.Abs(entry)
		if err != nil {
			return nil, err
		}
		cfg.Skills.Paths[i] = absolute
	}
	// Hydrate before LoadConfig's validation below, so the defaults apply even
	// when the real load later reports a provider/MCP validation error.
	ApplyConfigEnv(cfg.Env)
	for i := range cfg.Providers {
		cfg.Providers[i] = WithProviderDefaults(cfg.Providers[i])
	}
	return cfg, nil
}

var validPermissionModes = map[string]bool{
	"default": true, "acceptEdits": true, "plan": true, "bypassPermissions": true,
}

func parseAppConfig(raw map[string]any) (*AppConfig, error) {
	cfg := defaultConfig()
	prefs, err := preferencesFromConfig(raw)
	if err != nil {
		return nil, err
	}
	cfg.RuntimePreferences = prefs
	for key, value := range raw {
		switch key {
		case "shell_path":
			cfg.ShellPath, err = asString(value)
			if err != nil || cfg.ShellPath == "" {
				return nil, fmt.Errorf("shell_path: expected a nonempty string")
			}
		case "shell_command_prefix":
			cfg.ShellCommandPrefix, err = asString(value)
			if err != nil {
				return nil, fmt.Errorf("shell_command_prefix: %w", err)
			}
		case "default_provider":
			n, err := asNumber(value)
			if err != nil {
				return nil, fmt.Errorf("default_provider: %w", err)
			}
			cfg.DefaultProvider = int(n)
		case "providers":
			list, ok := value.([]any)
			if !ok {
				return nil, fmt.Errorf("providers: expected a list, got %T", value)
			}
			for i, item := range list {
				rec, ok := item.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("providers[%d]: expected a mapping, got %T", i, item)
				}
				p, err := parseProviderConfig(rec)
				if err != nil {
					return nil, fmt.Errorf("providers[%d]: %w", i, err)
				}
				cfg.Providers = append(cfg.Providers, p)
			}
		case "permission_mode":
			mode, err := asString(value)
			if err != nil || !validPermissionModes[mode] {
				return nil, fmt.Errorf("permission_mode: invalid enum value '%v'", value)
			}
			cfg.PermissionMode = mode
		case "skills", "prompts", "workflow":
			settings, err := ParseResourceSettings(value)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			switch key {
			case "skills":
				cfg.Skills = *settings
			case "prompts":
				cfg.Prompts = *settings
			case "workflow":
				cfg.Workflow = *settings
			}
		case "mcp_servers":
			list, ok := value.([]any)
			if !ok {
				return nil, fmt.Errorf("mcp_servers: expected a list, got %T", value)
			}
			for i, item := range list {
				rec, ok := item.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("mcp_servers[%d]: expected a mapping, got %T", i, item)
				}
				server, err := parseMCPServerConfig(rec)
				if err != nil {
					return nil, fmt.Errorf("mcp_servers[%d]: %w", i, err)
				}
				cfg.MCPServers = append(cfg.MCPServers, server)
			}
		case "hooks":
			list, ok := value.([]any)
			if !ok {
				return nil, fmt.Errorf("hooks: expected a list, got %T", value)
			}
			for i, item := range list {
				rec, ok := item.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("hooks[%d]: expected a mapping, got %T", i, item)
				}
				hook, err := parseHookConfig(rec)
				if err != nil {
					return nil, fmt.Errorf("hooks[%d]: %w", i, err)
				}
				cfg.Hooks = append(cfg.Hooks, hook)
			}
		case "sandbox":
			rec, ok := value.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("sandbox: expected a mapping, got %T", value)
			}
			sandbox, err := parseSandboxConfig(rec)
			if err != nil {
				return nil, fmt.Errorf("sandbox: %w", err)
			}
			cfg.Sandbox = &sandbox
		case "enable_coordinator_mode":
			b, err := asBool(value)
			if err != nil {
				return nil, fmt.Errorf("enable_coordinator_mode: %w", err)
			}
			cfg.EnableCoordinatorMode = b
		case "enable_memory":
			b, err := asBool(value)
			if err != nil {
				return nil, fmt.Errorf("enable_memory: %w", err)
			}
			cfg.EnableMemory = &b
		case "env":
			env, err := parseEnvBlock(value)
			if err != nil {
				return nil, err
			}
			cfg.Env = env
		case "theme", "display", "code_mode", "auto_retry", "auto_compaction", "steering_mode", "follow_up_mode":
			// Parsed together by preferencesFromConfig.
		case "provider", "model", "endpoint", "thinking":
			text, ok := value.(string)
			if !ok || key == "thinking" && !IsValidThinkingLevel(text) {
				return nil, fmt.Errorf("invalid %s", key)
			}
			switch key {
			case "provider":
				cfg.Provider = text
			case "model":
				cfg.Model = text
			case "endpoint":
				cfg.Endpoint = text
			case "thinking":
				cfg.Thinking = text
			}
		case "limits":
			cfg.Limits, err = ParseLimits(value)
		case "extensions":
			cfg.Extensions, err = ParseExtensions(value)
		default:
			return nil, fmt.Errorf("unknown configuration field %q", key)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return cfg, nil
}

func ParseMCPServerConfig(raw map[string]any) (MCPServerConfig, error) {
	server, err := parseMCPServerConfig(raw)
	if err != nil {
		return server, err
	}
	return server, ValidateMCPServers([]MCPServerConfig{server})
}

const mcpVariable = `\$(?:\{[A-Za-z_]\w*(?::-[^${}]*)?\}|[A-Za-z_]\w*)`

var mcpURLTemplate = regexp.MustCompile(`^(?:` + mcpVariable + `|https?://[^\s]*` + mcpVariable + `[^\s]*)$`)

func parseMCPServerConfig(raw map[string]any) (MCPServerConfig, error) {
	var server MCPServerConfig
	name, err := requireString(raw, "name")
	if err != nil {
		return server, err
	}
	server.Name = name
	for key := range raw {
		switch key {
		case "name", "enabled", "command", "args", "url", "transport", "env", "headers", "oauth", "tool_exposure", "exposure", "inherit_env", "cwd", "expand_env", "dynamic":
		default:
			return server, fmt.Errorf("unknown MCP server field %q", key)
		}
	}
	for key, field := range map[string]**bool{"inherit_env": &server.InheritEnv, "expand_env": &server.ExpandEnv, "dynamic": &server.Dynamic} {
		if v, ok := raw[key]; ok {
			flag, ok := v.(bool)
			if !ok {
				return server, fmt.Errorf("%s: expected a boolean", key)
			}
			*field = &flag
		}
	}
	if v, ok := raw["exposure"]; ok {
		server.Exposure, _ = v.(string)
		if !ValidMCPExposure(server.Exposure) {
			return server, fmt.Errorf("invalid MCP exposure")
		}
	}
	if v, ok := raw["tool_exposure"]; ok {
		list, ok := v.([]any)
		if !ok {
			return server, fmt.Errorf("tool_exposure: expected a list")
		}
		server.ToolExposure = make([]MCPExposureRule, 0, len(list))
		for _, entry := range list {
			fields, _ := entry.(map[string]any)
			tool, _ := fields["tool"].(string)
			exposure, _ := fields["exposure"].(string)
			if len(fields) != 2 || tool == "" || !ValidMCPExposure(exposure) {
				return server, fmt.Errorf("invalid MCP tool exposure")
			}
			server.ToolExposure = append(server.ToolExposure, MCPExposureRule{Tool: tool, Exposure: exposure})
		}
	}
	if v, ok, err := optionalValue(raw, "enabled"); err != nil {
		return server, err
	} else if ok {
		enabled, err := asBool(v)
		if err != nil {
			return server, fmt.Errorf("enabled: %w", err)
		}
		server.Enabled = &enabled
	}
	for field, target := range map[string]*string{"cwd": &server.ProjectRoot, "command": &server.Command, "url": &server.URL, "transport": &server.Transport} {
		v, ok, err := optionalValue(raw, field)
		if err != nil {
			return server, err
		}
		if ok {
			s, err := asString(v)
			if err != nil {
				return server, fmt.Errorf("%s: expected a string, got %T", field, v)
			}
			if field != "cwd" && s == "" {
				return server, fmt.Errorf("%s: expected non-empty string", field)
			}
			if field == "transport" && s != "stdio" && s != "http" {
				return server, fmt.Errorf("invalid MCP transport")
			}
			if field == "url" && !validOAuthURL(s) && !mcpURLTemplate.MatchString(s) {
				return server, fmt.Errorf("invalid MCP URL")
			}
			*target = s
		}
	}
	if v, ok, err := optionalValue(raw, "args"); err != nil {
		return server, err
	} else if ok {
		args, err := asStringList(v)
		if err != nil {
			return server, fmt.Errorf("args: %w", err)
		}
		server.Args = args
	}
	for field, target := range map[string]*map[string]string{"headers": &server.Headers, "env": &server.Env} {
		v, ok, err := optionalValue(raw, field)
		if err != nil {
			return server, err
		}
		if ok {
			m, err := asStringMap(v)
			if err != nil {
				return server, fmt.Errorf("%s: %w", field, err)
			}
			*target = m
		}
	}
	if v, ok, err := optionalValue(raw, "oauth"); err != nil {
		return server, err
	} else if ok {
		rec, ok := v.(map[string]any)
		if !ok {
			return server, fmt.Errorf("oauth: expected a mapping, got %T", v)
		}
		oauth, err := parseMCPOAuthConfig(rec)
		if err != nil {
			return server, fmt.Errorf("oauth: %w", err)
		}
		server.OAuth = &oauth
	}

	return server, nil
}

func validateMCPOAuthServer(server MCPServerConfig) error {
	if server.OAuth == nil {
		return nil
	}
	if server.URL == "" || server.Command != "" || server.Transport == "stdio" {
		return fmt.Errorf("OAuth requires Streamable HTTP")
	}
	for key := range server.Headers {
		switch strings.ToLower(key) {
		case "authorization", "cookie", "proxy-authorization":
			return fmt.Errorf("OAuth cannot be combined with credential headers")
		}
	}
	return nil
}

func validOAuthURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme != "" && u.Host != "" && u.Opaque == ""
}

func parseMCPOAuthConfig(raw map[string]any) (MCPOAuthConfig, error) {
	var oauth MCPOAuthConfig
	for key := range raw {
		switch key {
		case "issuer", "resource", "client_id", "client_secret", "registration", "scope", "callback":
		default:
			return oauth, fmt.Errorf("unknown field %q", key)
		}
	}
	issuer, err := requireString(raw, "issuer")
	if err != nil {
		return oauth, err
	}
	if !validOAuthURL(issuer) {
		return oauth, fmt.Errorf("issuer: expected a URL")
	}
	oauth.Issuer = issuer
	for field, target := range map[string]*string{
		"resource": &oauth.Resource, "client_id": &oauth.ClientID, "client_secret": &oauth.ClientSecret,
		"registration": &oauth.Registration, "scope": &oauth.Scope,
	} {
		v, ok, err := optionalValue(raw, field)
		if err != nil {
			return oauth, err
		}
		if !ok {
			continue
		}
		s, err := asString(v)
		if err != nil {
			return oauth, fmt.Errorf("%s: expected a string, got %T", field, v)
		}
		if s == "" && field != "scope" {
			return oauth, fmt.Errorf("%s: must not be empty", field)
		}
		*target = s
	}
	if oauth.Resource != "" && !validOAuthURL(oauth.Resource) {
		return oauth, fmt.Errorf("resource: expected a URL")
	}
	if oauth.Registration != "" && oauth.Registration != "registered" && oauth.Registration != "dynamic" {
		return oauth, fmt.Errorf("registration: expected registered or dynamic")
	}
	if v, ok, err := optionalValue(raw, "callback"); err != nil {
		return oauth, err
	} else if ok {
		rec, ok := v.(map[string]any)
		if !ok {
			return oauth, fmt.Errorf("callback: expected a mapping, got %T", v)
		}
		callback, err := parseMCPOAuthCallback(rec)
		if err != nil {
			return oauth, fmt.Errorf("callback: %w", err)
		}
		oauth.Callback = &callback
	}
	if oauth.Registration != "dynamic" && oauth.ClientID == "" {
		return oauth, fmt.Errorf("OAuth requires a registered client_id or explicit dynamic registration")
	}
	if oauth.ClientSecret != "" && oauth.ClientID == "" {
		return oauth, fmt.Errorf("client_secret requires client_id")
	}
	return oauth, nil
}

func parseMCPOAuthCallback(raw map[string]any) (MCPOAuthCallbackConfig, error) {
	var callback MCPOAuthCallbackConfig
	mode, err := requireString(raw, "mode")
	if err != nil {
		return callback, err
	}
	callback.Mode = mode
	switch mode {
	case "loopback":
		for key := range raw {
			if key != "mode" && key != "port" {
				return callback, fmt.Errorf("unknown field %q", key)
			}
		}
		if v, ok, err := optionalValue(raw, "port"); err != nil {
			return callback, err
		} else if ok {
			n, err := asNumber(v)
			if err != nil || n < 0 || n > 65535 || float64(int(n)) != n {
				return callback, fmt.Errorf("port: expected an integer in [0, 65535]")
			}
			port := int(n)
			callback.Port = &port
		}
	case "headless":
		for key := range raw {
			if key != "mode" && key != "redirect_uri" {
				return callback, fmt.Errorf("unknown field %q", key)
			}
		}
		redirect, err := requireString(raw, "redirect_uri")
		if err != nil {
			return callback, err
		}
		if !validOAuthURL(redirect) {
			return callback, fmt.Errorf("redirect_uri: expected a URL")
		}
		callback.RedirectURI = redirect
	default:
		return callback, fmt.Errorf("mode: expected loopback or headless")
	}
	return callback, nil
}

func parseMCPOAuthJSON(raw json.RawMessage) (MCPOAuthConfig, error) {
	var rec map[string]any
	if err := json.Unmarshal(raw, &rec); err != nil {
		return MCPOAuthConfig{}, err
	}
	if rec == nil {
		return MCPOAuthConfig{}, fmt.Errorf("oauth: expected a mapping")
	}
	return parseMCPOAuthConfig(rec)
}

func parseSandboxConfig(raw map[string]any) (SandboxYamlConfig, error) {
	var sandbox SandboxYamlConfig
	fields := map[string]**bool{"enabled": &sandbox.Enabled, "auto_allow": &sandbox.AutoAllow, "enable_network": &sandbox.EnableNetwork}
	for field, value := range raw {
		target, ok := fields[field]
		if !ok {
			return sandbox, fmt.Errorf("unknown field %q", field)
		}
		b, err := asBool(value)
		if err != nil {
			return sandbox, fmt.Errorf("%s: %w", field, err)
		}
		*target = &b
	}
	return sandbox, nil
}

func parseHookConfig(raw map[string]any) (HookConfig, error) {
	var hook HookConfig
	event, err := requireString(raw, "event")
	if err != nil {
		return hook, err
	}
	hook.Event = event
	if v, ok, err := optionalValue(raw, "id"); err != nil {
		return hook, err
	} else if ok {
		if hook.ID, err = asString(v); err != nil {
			return hook, fmt.Errorf("id: expected a string, got %T", v)
		}
	}
	if v, ok, err := optionalValue(raw, "condition"); err != nil {
		return hook, err
	} else if ok {
		if hook.Condition, err = asString(v); err != nil {
			return hook, fmt.Errorf("condition: expected a string, got %T", v)
		}
	}
	actionRaw, ok := raw["action"]
	if !ok || actionRaw == nil {
		return hook, fmt.Errorf("action: required")
	}
	actionRec, ok := actionRaw.(map[string]any)
	if !ok {
		return hook, fmt.Errorf("action: expected a mapping, got %T", actionRaw)
	}
	actionType, err := requireString(actionRec, "type")
	if err != nil {
		return hook, fmt.Errorf("action: %w", err)
	}
	hook.Action.Type = actionType
	for field, target := range map[string]*string{
		"command": &hook.Action.Command, "url": &hook.Action.URL,
		"method": &hook.Action.Method, "prompt": &hook.Action.Prompt,
	} {
		v, ok, err := optionalValue(actionRec, field)
		if err != nil {
			return hook, fmt.Errorf("action: %w", err)
		}
		if ok {
			s, err := asString(v)
			if err != nil {
				return hook, fmt.Errorf("action.%s: expected a string, got %T", field, v)
			}
			*target = s
		}
	}
	for field, target := range map[string]*bool{"reject": &hook.Reject, "once": &hook.Once, "async": &hook.Async} {
		v, ok, err := optionalValue(raw, field)
		if err != nil {
			return hook, err
		}
		if ok {
			b, err := asBool(v)
			if err != nil {
				return hook, fmt.Errorf("%s: %w", field, err)
			}
			*target = b
		}
	}
	if v, ok, err := optionalValue(raw, "on_error"); err != nil {
		return hook, err
	} else if ok {
		if hook.OnError, err = asString(v); err != nil {
			return hook, fmt.Errorf("on_error: expected a string, got %T", v)
		}
	}
	return hook, nil
}

// parseEnvBlock accepts a plain mapping (env: {KEY: value}) or a list of
// single-key mappings. Scalars are stringified for the process environment;
// an empty value (KEY:) becomes "".
func parseEnvBlock(value any) (map[string]string, error) {
	if value == nil {
		return map[string]string{}, nil
	}
	merged := map[string]string{}
	addEntry := func(k string, v any) error {
		s, err := envValueString(v)
		if err != nil {
			return fmt.Errorf("env: '%s': %w", k, err)
		}
		merged[k] = s
		return nil
	}
	switch block := value.(type) {
	case map[string]any:
		for k, v := range block {
			if err := addEntry(k, v); err != nil {
				return nil, err
			}
		}
	case []any:
		for _, item := range block {
			entry, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("env: list entries must be single-key mappings")
			}
			for k, v := range entry {
				if err := addEntry(k, v); err != nil {
					return nil, err
				}
			}
		}
	default:
		return nil, fmt.Errorf("env: expected a mapping or a list of mappings, got %T", value)
	}
	return merged, nil
}

func envValueString(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		return t, nil
	case bool:
		return strconv.FormatBool(t), nil
	case int:
		return strconv.Itoa(t), nil
	case int64:
		return strconv.FormatInt(t, 10), nil
	case uint64:
		return strconv.FormatUint(t, 10), nil
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), nil
	default:
		return "", fmt.Errorf("expected a scalar value, got %T", v)
	}
}

func validateProviders(cfg *AppConfig) error {
	if len(cfg.Providers) == 0 {
		return &ConfigError{Message: NoProvidersError}
	}
	baseURLs := map[string]int{}
	for i, p := range cfg.Providers {
		values := map[string]string{
			"name": p.Name, "protocol": p.Protocol, "base_url": p.BaseURL, "model": p.Model,
		}
		var missing []string
		for _, field := range []string{"name", "protocol", "base_url", "model"} {
			if strings.TrimSpace(values[field]) == "" {
				missing = append(missing, field)
			}
		}
		if len(missing) > 0 {
			return &ConfigError{Message: fmt.Sprintf("Provider #%d: missing fields: %s", i+1, strings.Join(missing, ", "))}
		}
		if previous, dup := baseURLs[p.BaseURL]; dup {
			return &ConfigError{Message: fmt.Sprintf(
				"Provider #%d: duplicate base_url '%s' (already used by provider #%d).",
				i+1, p.BaseURL, previous+1,
			)}
		}
		baseURLs[p.BaseURL] = i
	}
	return nil
}

func ValidateMCPServers(servers []MCPServerConfig) error {
	names := map[string]int{}
	for i, server := range servers {
		position := fmt.Sprintf("MCP server #%d", i+1)
		if strings.TrimSpace(server.Name) == "" {
			return &ConfigError{Message: position + ": name must not be empty."}
		}
		if previous, dup := names[server.Name]; dup {
			return &ConfigError{Message: fmt.Sprintf(
				"%s: duplicate name '%s' (already used by MCP server #%d).", position, server.Name, previous+1,
			)}
		}
		names[server.Name] = i
		if err := validateMCPOAuthServer(server); err != nil {
			return &ConfigError{Message: err.Error()}
		}
		if server.Transport != "" && server.Transport != "http" && server.Transport != "stdio" {
			return &ConfigError{Message: "invalid MCP transport"}
		}
		if server.Exposure != "" && !ValidMCPExposure(server.Exposure) {
			return &ConfigError{Message: "invalid MCP exposure"}
		}
		exact := map[string]bool{}
		for _, rule := range server.ToolExposure {
			if rule.Tool == "" || !ValidMCPExposure(rule.Exposure) {
				return &ConfigError{Message: "invalid MCP tool exposure"}
			}
			if !strings.Contains(rule.Tool, "*") {
				if exact[rule.Tool] {
					return &ConfigError{Message: "Duplicate exact tool exposure rule"}
				}
				exact[rule.Tool] = true
			}
		}
		hasCommand := strings.TrimSpace(server.Command) != ""
		hasURL := strings.TrimSpace(server.URL) != ""
		if server.Enabled != nil && !*server.Enabled && !hasCommand && !hasURL {
			continue
		}
		if hasCommand == hasURL {
			return &ConfigError{Message: fmt.Sprintf("%s '%s': configure exactly one of command or url.", position, server.Name)}
		}
		if hasCommand && server.Transport != "" && server.Transport != "stdio" {
			return &ConfigError{Message: fmt.Sprintf("%s '%s': command servers must use stdio.", position, server.Name)}
		}
		if hasURL && server.Transport != "" && server.Transport != "http" {
			return &ConfigError{Message: fmt.Sprintf("%s '%s': URL transport must be http.", position, server.Name)}
		}
	}
	return nil
}

type mcpJSONEntry struct {
	Exposure     string            `json:"exposure"`
	ToolExposure []MCPExposureRule `json:"tool_exposure"`
	Enabled      *bool             `json:"enabled"`
	Command      *string           `json:"command"`
	Args         []string          `json:"args"`
	Env          map[string]string `json:"env"`
	Type         string            `json:"type"`
	URL          *string           `json:"url"`
	Headers      map[string]string `json:"headers"`
	OAuth        json.RawMessage   `json:"oauth"`
}

// mcpServerFromJSONEntry maps one .mcp.json entry onto an MCPServerConfig. An
// explicit type wins; otherwise stdio is inferred from command and http from
// url. Entries that lack the field their transport needs are rejected.
func mcpServerFromJSONEntry(name string, entry mcpJSONEntry) (MCPServerConfig, bool) {
	if entry.Exposure != "" && !ValidMCPExposure(entry.Exposure) {
		return MCPServerConfig{}, false
	}
	for _, rule := range entry.ToolExposure {
		if rule.Tool == "" || !ValidMCPExposure(rule.Exposure) {
			return MCPServerConfig{}, false
		}
	}
	transport := entry.Type
	if transport == "" {
		if entry.Command != nil {
			transport = "stdio"
		} else {
			transport = "http"
		}
	}
	if transport == "stdio" {
		if entry.Command == nil || *entry.Command == "" || entry.URL != nil || len(entry.OAuth) > 0 {
			return MCPServerConfig{}, false
		}
		return MCPServerConfig{Exposure: entry.Exposure, ToolExposure: entry.ToolExposure, Name: name, Command: *entry.Command, Args: entry.Args, Env: entry.Env}, true
	}
	if entry.URL == nil || *entry.URL == "" || entry.Command != nil {
		return MCPServerConfig{}, false
	}
	server := MCPServerConfig{Exposure: entry.Exposure, ToolExposure: entry.ToolExposure, Name: name, URL: *entry.URL, Env: entry.Env, Transport: transport, Headers: entry.Headers}
	if len(entry.OAuth) > 0 {
		oauth, err := parseMCPOAuthJSON(entry.OAuth)
		if err != nil {
			return MCPServerConfig{}, false
		}
		server.OAuth = &oauth
		if err := validateMCPOAuthServer(server); err != nil {
			return MCPServerConfig{}, false
		}
	}
	return server, true
}

// mcpServersInOrder returns the mcpServers object keys in document order with
// their raw entries, so one pass over the file keeps insertion order.
func mcpServersInOrder(data []byte) ([]string, map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, nil, fmt.Errorf("expected a JSON object")
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key, _ := keyTok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, nil, err
		}
		if key != "mcpServers" {
			continue
		}
		var servers map[string]json.RawMessage
		if err := json.Unmarshal(value, &servers); err != nil {
			return nil, nil, err
		}
		names, err := objectKeyOrder(value)
		if err != nil {
			return nil, nil, err
		}
		return names, servers, nil
	}
	return nil, nil, nil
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
		keys = append(keys, keyTok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// LoadProjectMcpServers reads project-level MCP servers from <cwd>/.mcp.json.
// A missing file yields nil silently and a malformed one yields nil with a log
// entry, so a broken repo-side config does not prevent startup, and an entry
// that cannot be mapped is skipped so one bad server does not hide its
// siblings.
var configLog = logger.CreateChildLogger("config")

func LoadProjectMcpServers(cwd string) []MCPServerConfig {
	path := filepath.Join(cwd, ProjectMCPFilename)
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		configLog.Error(map[string]any{"err": err, "path": path}, "invalid .mcp.json")
		return nil
	}
	names, entries, err := mcpServersInOrder(data)
	if err != nil {
		configLog.Error(map[string]any{"error": err, "path": path}, "invalid .mcp.json")
		return nil
	}
	var servers []MCPServerConfig
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			configLog.Warn(map[string]any{"name": name, "path": path}, "skipping invalid .mcp.json server entry")
			continue
		}
		var entry mcpJSONEntry
		if err := json.Unmarshal(entries[name], &entry); err != nil {
			configLog.Warn(map[string]any{"name": name, "path": path, "error": err}, "skipping invalid .mcp.json server entry")
			continue
		}
		if entry.Type != "" && entry.Type != "stdio" && entry.Type != "http" {
			configLog.Warn(map[string]any{"name": name, "path": path}, "skipping invalid .mcp.json server entry")
			continue
		}
		if entry.Enabled != nil && !*entry.Enabled {
			continue
		}
		if server, ok := mcpServerFromJSONEntry(name, entry); ok {
			servers = append(servers, server)
		} else {
			configLog.Warn(map[string]any{"name": name, "path": path}, "skipping invalid .mcp.json server entry")
		}
	}
	return servers
}

type LoadOptions struct {
	AllowEmptyProviders bool
}

func LoadConfig(path string, options LoadOptions) (*AppConfig, error) {
	load := func(path string) (*AppConfig, error) {
		cfg, err := loadSingleFile(path)
		if err != nil {
			return nil, err
		}
		if err := ValidateMCPServers(cfg.MCPServers); err != nil {
			return nil, err
		}
		if !options.AllowEmptyProviders || len(cfg.Providers) > 0 {
			if err := validateProviders(cfg); err != nil {
				return nil, err
			}
		}
		return cfg, nil
	}

	if path != "" {
		return load(path)
	}

	candidate := GlobalConfigPath()
	if _, err := os.Stat(candidate); err != nil {
		if os.IsNotExist(err) {
			if options.AllowEmptyProviders {
				return defaultConfig(), nil
			}
			return nil, &ConfigError{Message: fmt.Sprintf("No config file found, expected %s.", candidate)}
		}
		return nil, err
	}
	return load(candidate)
}

func requireString(raw map[string]any, key string) (string, error) {
	v, ok := raw[key]
	if !ok || v == nil {
		return "", fmt.Errorf("%s: required", key)
	}
	s, err := asString(v)
	if err != nil {
		return "", fmt.Errorf("%s: expected a string, got %T", key, v)
	}
	return s, nil
}

// optionalValue mirrors zod's .optional(): an absent key is fine, an explicit
// null is rejected.
func optionalValue(raw map[string]any, key string) (any, bool, error) {
	v, ok := raw[key]
	if !ok {
		return nil, false, nil
	}
	if v == nil {
		return nil, false, fmt.Errorf("%s: unexpected null", key)
	}
	return v, true, nil
}

func asString(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("expected a string, got %T", v)
	}
	return s, nil
}

func asBool(v any) (bool, error) {
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("expected a boolean, got %T", v)
	}
	return b, nil
}

func asNumber(v any) (float64, error) {
	switch n := v.(type) {
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case uint64:
		return float64(n), nil
	case float64:
		return n, nil
	case float32:
		return float64(n), nil
	default:
		return 0, fmt.Errorf("expected a number, got %T", v)
	}
}

// asCoercedNumber mirrors z.coerce.number().
func asCoercedNumber(v any) (float64, error) {
	if n, err := asNumber(v); err == nil {
		return n, nil
	}
	switch t := v.(type) {
	case nil:
		return 0, nil
	case []any:
		if len(t) == 0 {
			return 0, nil
		}
		if len(t) == 1 {
			if _, boolean := t[0].(bool); !boolean {
				return asCoercedNumber(t[0])
			}
		}
	case string:
		if strings.TrimSpace(t) == "" {
			return 0, nil
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(t), 64); err == nil {
			return f, nil
		}
	case bool:
		if t {
			return 1, nil
		}
		return 0, nil
	}
	return 0, fmt.Errorf("cannot coerce %T to a number", v)
}

func asStringList(v any) ([]string, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("expected a list, got %T", v)
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, err := asString(item)
		if err != nil {
			return nil, fmt.Errorf("expected a string, got %T", item)
		}
		out = append(out, s)
	}
	return out, nil
}

func asStringMap(v any) (map[string]string, error) {
	rec, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a mapping, got %T", v)
	}
	out := make(map[string]string, len(rec))
	for k, item := range rec {
		s, err := asString(item)
		if err != nil {
			return nil, fmt.Errorf("'%s': expected a string, got %T", k, item)
		}
		out[k] = s
	}
	return out, nil
}

type ResourceSettings struct {
	Paths    []string
	PathsSet bool
	Disabled []string
}

func ParseResourceSettings(value any) (*ResourceSettings, error) {
	record, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a mapping, got %T", value)
	}
	settings := &ResourceSettings{}
	for key, item := range record {
		var err error
		switch key {
		case "paths":
			settings.Paths, err = asStringList(item)
			settings.PathsSet = true
		case "disabled":
			settings.Disabled, err = asStringList(item)
		default:
			err = fmt.Errorf("unrecognized key")
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	for _, values := range [][]string{settings.Paths, settings.Disabled} {
		for _, value := range values {
			if value == "" {
				return nil, fmt.Errorf("resource names and paths must be nonempty")
			}
		}
	}
	return settings, nil
}
