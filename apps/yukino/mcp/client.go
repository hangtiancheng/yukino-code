package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/images"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/buildinfo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

var log = logger.CreateChildLogger("mcp")

type MCPTool struct {
	Name        string
	Description string
	InputSchema map[string]any
	Meta        map[string]any
}

// expandEnv implements Claude-compatible environment expansion. Missing
// required variables fail the connection instead of silently becoming an
// empty command, URL, or credential.
var envRefRe = regexp.MustCompile(`\$\{([A-Za-z_]\w*)(?::-([^}]*))?\}|\$([A-Za-z_]\w*)`)

func ExpandEnv(value string, environment map[string]string) (string, error) {
	var expandErr error
	expanded := envRefRe.ReplaceAllStringFunc(value, func(match string) string {
		groups := envRefRe.FindStringSubmatch(match)
		name := groups[1]
		if name == "" {
			name = groups[3]
		}
		if resolved, ok := environment[name]; ok {
			return resolved
		}
		if groups[2] != "" || strings.Contains(match, ":-") {
			return groups[2]
		}
		expandErr = fmt.Errorf("MCP config references unset environment variable %q", name)
		return match
	})
	if expandErr != nil {
		return "", expandErr
	}
	return expanded, nil
}

func processEnvironment() map[string]string {
	environment := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			environment[key] = value
		}
	}
	return environment
}

// ExpandMCPServerConfigEnvironment expands environment references in every
// location supported by project .mcp.json files without mutating the config.
func ExpandMCPServerConfigEnvironment(cfg config.MCPServerConfig, environment map[string]string) (config.MCPServerConfig, error) {
	var err error
	if cfg.Env != nil {
		env := make(map[string]string, len(cfg.Env))
		for key, value := range cfg.Env {
			if env[key], err = ExpandEnv(value, environment); err != nil {
				return cfg, err
			}
		}
		cfg.Env = env
		merged := make(map[string]string, len(environment)+len(env))
		maps.Copy(merged, environment)
		maps.Copy(merged, env)
		environment = merged
	}
	if cfg.Command, err = ExpandEnv(cfg.Command, environment); err != nil {
		return cfg, err
	}
	if cfg.Args != nil {
		args := make([]string, len(cfg.Args))
		for i, arg := range cfg.Args {
			if args[i], err = ExpandEnv(arg, environment); err != nil {
				return cfg, err
			}
		}
		cfg.Args = args
	}
	if cfg.URL, err = ExpandEnv(cfg.URL, environment); err != nil {
		return cfg, err
	}
	if cfg.Headers != nil {
		headers := make(map[string]string, len(cfg.Headers))
		for key, value := range cfg.Headers {
			if headers[key], err = ExpandEnv(value, environment); err != nil {
				return cfg, err
			}
		}
		cfg.Headers = headers
	}
	return cfg, nil
}

func connectionConfig(cfg config.MCPServerConfig) (config.MCPServerConfig, error) {
	if cfg.ExpandEnv != nil && !*cfg.ExpandEnv {
		return cfg, nil
	}
	if !cfg.InheritsEnvironment() {
		return ExpandMCPServerConfigEnvironment(cfg, nil)
	}
	return ExpandMCPServerConfigEnvironment(cfg, processEnvironment())
}

func serverCommand(cfg config.MCPServerConfig) *exec.Cmd {
	cmd := exec.Command(cfg.Command, cfg.Args...)
	cmd.Dir = cfg.ProjectRoot
	cmd.Env = make([]string, 0, len(cfg.Env))
	if cfg.InheritsEnvironment() {
		cmd.Env = os.Environ()
	}
	for key, value := range cfg.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	cmd.Stderr = io.Discard
	return cmd
}

type headerRoundTripper struct {
	base    http.RoundTripper
	headers map[string]string
}

func (h *headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for key, value := range h.headers {
		clone.Header.Set(key, value)
	}
	return h.base.RoundTrip(clone)
}

// ConnectionError carries a machine-readable diagnostic for a failed connect,
// mirroring the TypeScript MCPConnectionError shape.
type ConnectionError struct {
	ServerName string
	Transport  string
	Phase      string
	Code       string
	HTTPStatus int
	Message    string
	Cause      error
}

func (e *ConnectionError) Error() string { return e.Message }
func (e *ConnectionError) Unwrap() error { return e.Cause }

type authRequiredError struct{ status int }

func (e *authRequiredError) Error() string { return MCPAuthRequiredMessage }

func validateMCPEndpoint(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, errors.New("MCP endpoint requires HTTP(S) without URL credentials")
	}
	return u, nil
}

func endpointOrigin(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

type guardedTransport struct {
	base   http.RoundTripper
	origin string
	oauth  *OAuthProvider
}

func (g *guardedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	target, err := validateMCPEndpoint(req.URL.String())
	if err != nil {
		return nil, err
	}
	if endpointOrigin(target) != g.origin {
		return nil, errors.New("MCP transport endpoint crossed its authorized origin")
	}
	if g.oauth != nil {
		tokens, err := g.oauth.StoredTokens()
		if err != nil {
			return nil, err
		}
		if tokens == nil {
			return nil, &authRequiredError{status: http.StatusUnauthorized}
		}
	}
	resp, err := g.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_ = resp.Body.Close()
		return nil, errors.New("MCP transport redirects are forbidden")
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		_ = resp.Body.Close()
		return nil, &authRequiredError{status: resp.StatusCode}
	}
	return resp, nil
}

func guardedHTTPClient(endpoint *url.URL, headers map[string]string, oauth *OAuthProvider) *http.Client {
	var base http.RoundTripper = http.DefaultTransport
	if len(headers) > 0 {
		base = &headerRoundTripper{base: base, headers: headers}
	}
	if oauth != nil {
		base = oauth.TransportRoundTripper(base)
	}
	return &http.Client{
		Transport: &guardedTransport{base: base, origin: endpointOrigin(endpoint), oauth: oauth},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("MCP transport redirects are forbidden")
		},
	}
}

func connectFailure(cfg config.MCPServerConfig, err error) error {
	transport := "http"
	if cfg.Command != "" {
		transport = "stdio"
	}
	var auth *authRequiredError
	if errors.As(err, &auth) || errors.Is(err, errOAuthRequired) {
		status := http.StatusUnauthorized
		if auth != nil {
			status = auth.status
		}
		return &ConnectionError{
			ServerName: cfg.Name, Transport: transport, Phase: "connect",
			Code: MCPConnectionCodeAuth, HTTPStatus: status, Message: MCPAuthRequiredMessage, Cause: err,
		}
	}
	return fmt.Errorf("connect MCP server %s: %w", cfg.Name, err)
}

type ClientOptions struct {
	OAuth               *OAuthProvider
	OAuthTokenDirectory string
}

type Client struct {
	exposure    func(string) string
	Name        string
	config      config.MCPServerConfig
	AppsEnabled bool
	options     ClientOptions
	oauth       *OAuthProvider

	lifecycle  sync.Mutex
	session    *mcp.ClientSession
	transport  mcp.Transport
	unregister func()
	tools      map[string]MCPTool
	pages      map[string]resourcePage
	mu         sync.Mutex
}

func NewClient(cfg config.MCPServerConfig, appsEnabled bool) *Client {
	return NewClientWithOptions(cfg, appsEnabled, ClientOptions{})
}

func NewClientWithOptions(cfg config.MCPServerConfig, appsEnabled bool, options ClientOptions) *Client {
	return &Client{exposure: compileExposure(cfg), Name: cfg.Name, config: cfg, AppsEnabled: appsEnabled, options: options, oauth: options.OAuth, tools: map[string]MCPTool{}}
}

func (c *Client) Connect(ctx context.Context) error {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	if err := config.ValidateMCPServers([]config.MCPServerConfig{c.config}); err != nil {
		return err
	}
	if c.currentSession() != nil {
		return fmt.Errorf("MCP server %q is already connected", c.Name)
	}
	if c.config.Enabled != nil && !*c.config.Enabled {
		return fmt.Errorf("MCP server %q is disabled", c.config.Name)
	}
	cfg, err := connectionConfig(c.config)
	if err != nil {
		return err
	}

	impl := &mcp.Implementation{Name: "yukino", Version: buildinfo.Version}
	options := &mcp.ClientOptions{}
	if c.AppsEnabled {
		options.Capabilities = &mcp.ClientCapabilities{
			Extensions: map[string]any{MCPAppsExtension: map[string]any{"mimeTypes": []string{MCPAppMIMEType}}},
		}
	}
	client := mcp.NewClient(impl, options)

	switch {
	case cfg.Command != "":
		c.transport = &mcp.CommandTransport{Command: serverCommand(cfg)}
	case cfg.URL != "":
		endpoint, err := validateMCPEndpoint(cfg.URL)
		if err != nil {
			return err
		}
		if cfg.OAuth != nil && c.oauth == nil {
			if c.options.OAuthTokenDirectory == "" {
				return errors.New("Host OAuth token storage is required")
			}
			provider, err := NewOAuthProvider(cfg.URL, *cfg.OAuth, OAuthOptions{TokenDirectory: c.options.OAuthTokenDirectory})
			if err != nil {
				return err
			}
			c.oauth = provider
		}
		httpClient := guardedHTTPClient(endpoint, cfg.Headers, c.oauth)
		c.transport = &mcp.StreamableClientTransport{Endpoint: endpoint.String(), HTTPClient: httpClient}
	default:
		return fmt.Errorf("MCP server '%s': needs either 'command' (stdio) or 'url' (Streamable HTTP)", c.Name)
	}

	// Match the TypeScript SDK's handshake. Discovery would retry a denied request.
	session, err := client.Connect(ctx, c.transport, &mcp.ClientSessionOptions{ProtocolVersion: buildinfo.MCPProtocolVersion})
	if err != nil {
		return connectFailure(c.config, err)
	}
	c.mu.Lock()
	c.session = session
	c.mu.Unlock()

	if commandTransport, ok := c.transport.(*mcp.CommandTransport); ok && commandTransport.Command.Process != nil {
		pid := commandTransport.Command.Process.Pid
		if pid > 0 {
			process := commandTransport.Command.Process
			c.unregister = tools.RegisterExitCleanup(func() {
				_ = process.Kill()
			})
		}
	}
	return nil
}

func (c *Client) currentSession() *mcp.ClientSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session
}
func (c *Client) Instructions() string {
	session := c.currentSession()
	if session == nil {
		return ""
	}
	if result := session.InitializeResult(); result != nil {
		return result.Instructions
	}
	return ""
}

func (c *Client) ListTools(ctx context.Context) ([]MCPTool, error) {
	session := c.currentSession()
	if session == nil {
		return nil, fmt.Errorf("%s", MCPNotConnectedError)
	}
	var tools []MCPTool
	seenNames := make(map[string]bool)
	seenCursors := map[string]bool{}
	cursor := ""
	for {
		params := &mcp.ListToolsParams{}
		if cursor != "" {
			params.Cursor = cursor
		}
		result, err := session.ListTools(ctx, params)
		if err != nil {
			return nil, err
		}
		if len(tools)+len(result.Tools) > maxListItems || len(result.NextCursor) > maxCursorBytes {
			return nil, fmt.Errorf("MCP tool listing exceeds limit")
		}
		for _, tool := range result.Tools {
			name := BuildMCPToolName(c.Name, tool.Name)
			if seenNames[name] {
				return nil, fmt.Errorf("MCP sanitized tool name collision")
			}
			seenNames[name] = true
			schema := map[string]any{}
			switch value := tool.InputSchema.(type) {
			case map[string]any:
				for key, item := range value {
					schema[key] = item
				}
			case nil:
			default:
				if data, err := json.Marshal(value); err == nil {
					_ = json.Unmarshal(data, &schema)
				}
			}
			if _, ok := schema["properties"]; !ok {
				schema["properties"] = map[string]any{}
			}
			meta := map[string]any{}
			for key, item := range tool.Meta {
				meta[key] = item
			}
			entry := MCPTool{Name: tool.Name, Description: tool.Description, InputSchema: schema}
			if len(meta) > 0 {
				entry.Meta = meta
			}
			tools = append(tools, entry)
		}
		cursor = result.NextCursor
		if cursor == "" {
			break
		}
		if len(seenCursors) >= maxResourcePages-1 {
			return nil, fmt.Errorf("MCP tool page limit exceeded")
		}
		if seenCursors[cursor] {
			return nil, fmt.Errorf("MCP server %q repeated tools cursor", c.Name)
		}
		seenCursors[cursor] = true
	}

	c.mu.Lock()
	if session != c.session {
		c.mu.Unlock()
		return nil, fmt.Errorf("%s", MCPNotConnectedError)
	}
	c.tools = make(map[string]MCPTool, len(tools))
	for _, tool := range tools {
		c.tools[tool.Name] = tool
	}
	c.mu.Unlock()

	visible := tools[:0]
	for _, tool := range tools {
		ui, _ := tool.Meta["ui"].(map[string]any)
		visibility, isArray := ui["visibility"].([]any)
		if !isArray {
			visible = append(visible, tool)
			continue
		}
		for _, value := range visibility {
			if value == "model" {
				visible = append(visible, tool)
				break
			}
		}
	}
	return visible, nil
}

func (c *Client) registryNames() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	names := make([]string, 0, len(c.tools))
	for name := range c.tools {
		names = append(names, BuildMCPToolName(c.Name, name))
	}
	return names
}

func (c *Client) GetTool(name string) (MCPTool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	tool, ok := c.tools[name]
	return tool, ok
}

func (c *Client) ReadResource(ctx context.Context, uri string) (*mcp.ReadResourceResult, error) {
	if strings.HasPrefix(uri, MCPAppURIPrefix) {
		return nil, errors.New("MCP Apps resources require the dedicated Apps host")
	}
	return c.readResourceResult(ctx, uri)
}

func (c *Client) ReadAppResource(ctx context.Context, uri, toolName string) (*mcp.ReadResourceResult, error) {
	tool, _ := c.GetTool(toolName)
	ui, _ := tool.Meta["ui"].(map[string]any)
	if !c.AppsEnabled || !strings.HasPrefix(uri, MCPAppURIPrefix) || ui["resourceUri"] != uri {
		return nil, errors.New("Invalid MCP Apps resource")
	}
	return c.readResourceResult(ctx, uri)
}

func (c *Client) readResourceResult(ctx context.Context, uri string) (*mcp.ReadResourceResult, error) {
	if len(uri) > maxResourceURILength {
		return nil, errors.New("MCP resource URI limit exceeded")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	session, err := c.resourceSession()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, MCPRequestTimeout)
	defer cancel()
	result, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		return nil, err
	}
	if data, err := json.Marshal(result); err != nil || len(data) > 2*maxResourceBytes {
		return nil, errors.New("MCP resource response exceeds byte limit")
	}
	return result, ctx.Err()
}

func (c *Client) CallToolResult(ctx context.Context, name string, args map[string]any) (*mcp.CallToolResult, error) {
	if c.exposure != nil {
		mode := c.exposure(name)
		execution, _ := tools.RuntimeContext(ctx)
		if mode == "hidden" || mode == "code-mode" && !execution.FromCodeMode {
			return nil, fmt.Errorf("MCP tool invocation is unavailable")
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	session := c.currentSession()
	if session == nil {
		return nil, fmt.Errorf("%s", MCPNotConnectedError)
	}
	return session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
}

// CallTool calls a tool and preserves both its text fallback and
// provider-native rich content.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (tools.ToolResult, error) {
	result, err := c.CallToolResult(ctx, name, args)
	if err != nil {
		return tools.ToolResult{}, err
	}
	output, contentBlocks, err := mcpContentToToolOutput(ctx, result.Content)
	if err != nil {
		return tools.ToolResult{}, err
	}
	structured, _ := result.StructuredContent.(map[string]any)
	toolResult := tools.ToolResult{Output: output, ContentBlocks: contentBlocks, IsError: result.IsError, RawContent: utils.AnySlice(result.Content), StructuredContent: structured}
	if c.AppsEnabled {
		if tool, ok := c.GetTool(name); ok {
			if ui, ok := tool.Meta["ui"].(map[string]any); ok {
				if resourceURI, ok := ui["resourceUri"].(string); ok && strings.HasPrefix(resourceURI, MCPAppURIPrefix) {
					toolResult.McpApp = &tools.McpAppResult{
						ServerName:  c.Name,
						ToolName:    name,
						ResourceURI: resourceURI,
						Arguments:   args,
						Result:      result,
					}
				}
			}
		}
	}
	return toolResult, nil
}

func mcpContentToToolOutput(ctx context.Context, content []mcp.Content) (string, []map[string]any, error) {
	var textParts []string
	var contentBlocks []map[string]any
	hasImage := false

	for _, raw := range content {
		if err := context.Cause(ctx); err != nil {
			return "", nil, err
		}
		if image, ok := raw.(*mcp.ImageContent); ok {
			if MCPImageMediaTypes[image.MIMEType] {
				mediaType, mediaErr := images.AsImageMediaType(image.MIMEType)
				if mediaErr == nil {
					resized, resizeErr := images.MaybeResizeAndDownsampleImage(ctx, image.Data, mediaType)
					if resizeErr == nil {
						contentBlocks = append(contentBlocks, map[string]any{
							"type": "image",
							"source": map[string]any{
								"type":       "base64",
								"media_type": string(resized.MediaType),
								"data":       resized.Data,
							},
						})
						textParts = append(textParts, "[Image: "+string(resized.MediaType)+"]")
						hasImage = true
						continue
					}
					if err := context.Cause(ctx); err != nil {
						return "", nil, err
					}
					log.Warn(map[string]any{"err": resizeErr}, "mcp image dropped (too large to fit the API limit)")
				}
				note := "[note: an image returned by the tool was too large and was dropped]"
				textParts = append(textParts, note)
				contentBlocks = append(contentBlocks, map[string]any{"type": "text", "text": note})
				continue
			}
			mimeType := image.MIMEType
			if mimeType == "" {
				mimeType = "unknown"
			}
			note := "[Unsupported image: " + mimeType + "]"
			textParts = append(textParts, note)
			contentBlocks = append(contentBlocks, map[string]any{"type": "text", "text": note})
			continue
		}

		text := ""
		if textContent, ok := raw.(*mcp.TextContent); ok {
			text = textContent.Text
		} else if data, err := json.Marshal(raw); err == nil && data != nil {
			text = string(data)
		} else {
			text = fmt.Sprintf("%v", raw)
		}
		textParts = append(textParts, text)
		contentBlocks = append(contentBlocks, map[string]any{"type": "text", "text": text})
	}

	if err := context.Cause(ctx); err != nil {
		return "", nil, err
	}
	output := strings.Join(textParts, "\n")
	if !hasImage {
		return output, nil, nil
	}
	return output, contentBlocks, nil
}

func (c *Client) Disconnect() {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	if c.unregister != nil {
		c.unregister()
		c.unregister = nil
	}
	c.mu.Lock()
	session := c.session
	transport := c.transport
	c.session = nil
	clear(c.tools)
	clear(c.pages)
	c.mu.Unlock()
	c.transport = nil
	if session == nil {
		return
	}
	if err := session.Close(); err != nil {
		log.Error(map[string]any{"err": err}, "mcp operation failed")
		if closer, ok := transport.(interface{ Close() error }); ok {
			if closeErr := closer.Close(); closeErr != nil {
				log.Error(map[string]any{"err": closeErr}, "mcp transport close failed")
			}
		}
	}
}
