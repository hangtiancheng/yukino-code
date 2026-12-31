package project

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/frontmatter"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type TrustDecision string

const (
	TrustOnce       TrustDecision = "once"
	TrustPersistent TrustDecision = "persistent"
	TrustDeny       TrustDecision = "deny"
)

type ProjectTrustRequest struct {
	Cwd         string          `json:"cwd"`
	Identity    string          `json:"identity"`
	Fingerprint string          `json:"fingerprint"`
	Manifest    []ManifestEntry `json:"manifest"`
	Changed     bool            `json:"changed"`
}

type AuthorizedProject struct {
	Identity    string
	Fingerprint string
}

type ResolveOptions struct {
	Trust             TrustDecision
	AuthorizedProject *AuthorizedProject
	OnTrustRequest    func(ProjectTrustRequest) (TrustDecision, error)
	Overrides         *Overrides
	Disabled          bool
}

type ProjectMcpRegistration struct {
	Owner  string
	Source string
	Scope  string
}

// ProjectResourceHooks lets the host register project MCP servers. Unregister
// must be idempotent: drift cleanup may race an in-flight registration.
type ProjectResourceHooks struct {
	RegisterMcpServer   func(config.MCPServerConfig, ProjectMcpRegistration) error
	UnregisterMcpServer func(name, owner string) error
}

type ResolvedProject struct {
	Config  *config.AppConfig
	Project *ResolvedProjectContext
}

type ownerState struct {
	hooks     ProjectResourceHooks
	names     map[string]bool
	closing   bool
	extension *extensionRuntime
}

type ResolvedProjectContext struct {
	Cwd         string
	Identity    string
	Fingerprint string

	discovery      *ProjectDiscovery
	globalConfig   *config.AppConfig
	options        ResolveOptions
	config         *config.AppConfig
	sources        []ProjectSource
	projectServers []config.MCPServerConfig
	extensions     []config.ExtensionConfig

	opMu             sync.Mutex
	mu               sync.Mutex
	authorized       bool
	disposed         bool
	serversLoaded    bool
	extensionsLoaded bool
	owners           map[string]*ownerState
}

var liveContexts = struct {
	sync.Mutex
	m map[string]map[*ResolvedProjectContext]struct{}
}{m: map[string]map[*ResolvedProjectContext]struct{}{}}

func registerLive(ctx *ResolvedProjectContext) {
	liveContexts.Lock()
	defer liveContexts.Unlock()
	contexts := liveContexts.m[ctx.Identity]
	if contexts == nil {
		contexts = map[*ResolvedProjectContext]struct{}{}
		liveContexts.m[ctx.Identity] = contexts
	}
	contexts[ctx] = struct{}{}
}

func unregisterLive(ctx *ResolvedProjectContext) {
	liveContexts.Lock()
	defer liveContexts.Unlock()
	contexts := liveContexts.m[ctx.Identity]
	delete(contexts, ctx)
	if len(contexts) == 0 {
		delete(liveContexts.m, ctx.Identity)
	}
}

func liveFor(identity string) []*ResolvedProjectContext {
	liveContexts.Lock()
	defer liveContexts.Unlock()
	var out []*ResolvedProjectContext
	for ctx := range liveContexts.m[identity] {
		out = append(out, ctx)
	}
	return out
}

func disposeLive(identity string) error {
	var errs []error
	for _, ctx := range liveFor(identity) {
		if err := ctx.Dispose(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (c *ResolvedProjectContext) Trusted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.authorized && !c.disposed
}

func (c *ResolvedProjectContext) Manifest() []ManifestEntry {
	return append([]ManifestEntry(nil), c.discovery.Manifest...)
}

func (c *ResolvedProjectContext) GetSources() []ProjectSource {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]ProjectSource(nil), c.sources...)
}

func (c *ResolvedProjectContext) GetResourcePaths(kind ManifestKind) []string {
	if !c.Trusted() {
		return nil
	}
	return append([]string(nil), c.discovery.Resources.kind(kind)...)
}

func (c *ResolvedProjectContext) Extensions() []config.ExtensionConfig {
	return config.CloneExtensions(c.extensions)
}

func (c *ResolvedProjectContext) ConfigSnapshot() *config.AppConfig {
	c.mu.Lock()
	defer c.mu.Unlock()
	return cloneAppConfig(c.config)
}

func (c *ResolvedProjectContext) GlobalConfig() *config.AppConfig {
	return c.globalConfig
}

func (c *ResolvedProjectContext) Authorized() *AuthorizedProject {
	if !c.Trusted() {
		return nil
	}
	return &AuthorizedProject{Identity: c.Identity, Fingerprint: c.Fingerprint}
}

// AssertCurrent re-discovers the project and disposes the context when the
// execution declarations drifted since trust was granted.
func (c *ResolvedProjectContext) AssertCurrent() error {
	if !c.Trusted() {
		return configError(NotTrustedError)
	}
	current, err := DiscoverProject(c.Cwd, false)
	if err != nil || current.Fingerprint != c.Fingerprint {
		c.mu.Lock()
		c.authorized = false
		c.mu.Unlock()
		_ = c.Dispose()
		return configError(ChangedError)
	}
	return nil
}

func (c *ResolvedProjectContext) LoadCommands() ([]*commands.Command, error) {
	globalPaths := []string{storage.YukinoPath(commands.PromptsDirName)}
	globalDisabled := c.globalConfig.Prompts.Disabled
	if c.globalConfig.Prompts.PathsSet {
		globalPaths = c.globalConfig.Prompts.Paths
	}
	if c.options.Overrides != nil && c.options.Overrides.Prompts != nil {
		if c.options.Overrides.Prompts.PathsSet {
			globalPaths = c.options.Overrides.Prompts.Paths
		}
		if c.options.Overrides.Prompts.Disabled != nil {
			globalDisabled = c.options.Overrides.Prompts.Disabled
		}
	}
	if !c.Trusted() {
		return loadPromptCommands(globalPaths, globalDisabled), nil
	}
	if err := c.AssertCurrent(); err != nil {
		return nil, err
	}
	paths := globalPaths
	disabled := globalDisabled
	if c.options.Overrides == nil || c.options.Overrides.Prompts == nil || !c.options.Overrides.Prompts.PathsSet {
		paths = append(append([]string(nil), globalPaths...), c.discovery.Resources.Prompts...)
	}
	if c.options.Overrides == nil || c.options.Overrides.Prompts == nil || c.options.Overrides.Prompts.Disabled == nil {
		if c.discovery.Config.Prompts != nil {
			disabled = append(append([]string(nil), globalDisabled...), c.discovery.Config.Prompts.Disabled...)
		}
	}
	return loadPromptCommands(paths, disabled), nil
}

func (c *ResolvedProjectContext) RegisterMcpServers(hooks ProjectResourceHooks) error {
	if !c.Trusted() {
		return nil
	}
	c.opMu.Lock()
	defer c.opMu.Unlock()
	if err := c.AssertCurrent(); err != nil {
		return err
	}
	c.mu.Lock()
	if c.serversLoaded {
		c.mu.Unlock()
		return nil
	}
	owner := "project:" + uuid.NewString()
	state := &ownerState{hooks: hooks, names: map[string]bool{}}
	c.owners[owner] = state
	servers := append([]config.MCPServerConfig(nil), c.projectServers...)
	c.mu.Unlock()
	var registered []string
	fail := func(err error) error {
		c.mu.Lock()
		var remove []string
		if current, exists := c.owners[owner]; exists {
			for _, name := range registered {
				if current.names[name] {
					delete(current.names, name)
					remove = append(remove, name)
				}
			}
			if len(current.names) == 0 {
				delete(c.owners, owner)
			}
		} else {
			remove = registered
		}
		c.mu.Unlock()
		var errs []error
		if err != nil {
			errs = append(errs, err)
		}
		for _, name := range remove {
			if uErr := hooks.UnregisterMcpServer(name, owner); uErr != nil {
				errs = append(errs, uErr)
			}
		}
		return errors.Join(errs...)
	}
	for _, server := range servers {
		c.mu.Lock()
		state.names[server.Name] = true
		c.mu.Unlock()
		source := c.discovery.McpSources[server.Name]
		if source == "" {
			source = c.discovery.ConfigPath
		}
		if err := hooks.RegisterMcpServer(server, ProjectMcpRegistration{Owner: owner, Source: source, Scope: "project"}); err != nil {
			return fail(err)
		}
		registered = append(registered, server.Name)
		if !c.Trusted() {
			return fail(configError(NotTrustedError))
		}
	}
	c.mu.Lock()
	c.serversLoaded = true
	c.mu.Unlock()
	return nil
}

// LoadExtensions activates discovered ESM extensions in sandboxed QuickJS VMs,
// re-validating the execution manifest before each activation. Failures clean
// up every owner activated by this call.
func (c *ResolvedProjectContext) LoadExtensions(hooks ProjectResourceHooks) error {
	if !c.Trusted() {
		return nil
	}
	c.opMu.Lock()
	defer c.opMu.Unlock()
	if err := c.AssertCurrent(); err != nil {
		return err
	}
	c.mu.Lock()
	loaded := c.extensionsLoaded
	c.mu.Unlock()
	if loaded {
		return nil
	}
	var activated []string
	fail := func(err error) error {
		errs := []error{err}
		for _, owner := range activated {
			if cleanupErr := c.cleanupOwner(owner); cleanupErr != nil {
				errs = append(errs, cleanupErr)
			}
		}
		return errors.Join(errs...)
	}
	for _, extension := range c.discovery.Extensions {
		if err := c.AssertCurrent(); err != nil {
			return fail(err)
		}
		owner := "project:" + uuid.NewString()
		state := &ownerState{hooks: hooks, names: map[string]bool{}}
		c.mu.Lock()
		c.owners[owner] = state
		c.mu.Unlock()
		activated = append(activated, owner)
		rt, err := c.activateExtension(owner, extension)
		if err != nil {
			return fail(err)
		}
		c.mu.Lock()
		current := c.owners[owner]
		alive := current != nil && !current.closing && !c.disposed
		if alive {
			current.extension = rt
		}
		c.mu.Unlock()
		if !alive {
			_ = rt.dispose()
			return fail(configError(NotTrustedError))
		}
		if err := c.AssertCurrent(); err != nil {
			return fail(err)
		}
	}
	c.mu.Lock()
	c.extensionsLoaded = true
	c.mu.Unlock()
	return nil
}

func (c *ResolvedProjectContext) Reload(opts ResolveOptions) (*ResolvedProject, error) {
	authorized := c.Authorized()
	if err := c.Dispose(); err != nil {
		return nil, err
	}
	merged := c.options
	if merged.Trust != TrustDeny {
		merged.Trust = ""
	}
	merged.AuthorizedProject = authorized
	if opts.Trust != "" {
		merged.Trust = opts.Trust
	}
	if opts.AuthorizedProject != nil {
		merged.AuthorizedProject = opts.AuthorizedProject
	}
	if opts.OnTrustRequest != nil {
		merged.OnTrustRequest = opts.OnTrustRequest
	}
	if opts.Overrides != nil {
		merged.Overrides = opts.Overrides
	}
	if opts.Disabled {
		merged.Disabled = true
	}
	return ResolveProjectConfig(c.Cwd, c.globalConfig, merged)
}

func (c *ResolvedProjectContext) Revoke() error {
	err := RemoveTrust(c.Identity)
	if disposeErr := disposeLive(c.Identity); disposeErr != nil {
		err = errors.Join(err, disposeErr)
	}
	return err
}

func (c *ResolvedProjectContext) Dispose() error {
	c.mu.Lock()
	if c.disposed {
		c.mu.Unlock()
		return nil
	}
	c.authorized = false
	c.disposed = true
	baseline, err := MergeProjectConfig(c.globalConfig, c.discovery, c.options.Overrides, false)
	if err != nil {
		// A call-level selection can name a provider removed by revocation.
		baseline, err = MergeProjectConfig(c.globalConfig, c.discovery, nil, false)
		if err != nil {
			c.mu.Unlock()
			return err
		}
	}
	*c.config = *baseline.Config
	c.sources = baseline.Sources
	owners := c.owners
	c.owners = map[string]*ownerState{}
	c.mu.Unlock()
	unregisterLive(c)
	var errs []error
	for owner, state := range owners {
		if err := c.cleanupState(owner, state); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func ResolveProjectConfig(cwd string, global *config.AppConfig, opts ResolveOptions) (*ResolvedProject, error) {
	discovery, err := DiscoverProject(cwd, opts.Disabled)
	if err != nil {
		canonical, canonicalErr := utils.CanonicalPath(cwd, 0)
		if canonicalErr != nil {
			canonical = filepath.Clean(cwd)
		}
		_ = disposeLive(Digest(canonical))
		return nil, err
	}
	for _, ctx := range liveFor(discovery.Identity) {
		if ctx.Fingerprint != discovery.Fingerprint || opts.Disabled || opts.Trust == TrustDeny {
			_ = ctx.Dispose()
		}
	}
	var record *TrustRecord
	if !opts.Disabled && opts.Trust != TrustDeny {
		if record, err = ReadTrust(discovery.Identity); err != nil {
			return nil, err
		}
	}
	persisted := record != nil && record.Cwd == discovery.Cwd && record.Identity == discovery.Identity && record.Fingerprint == discovery.Fingerprint
	approved := opts.AuthorizedProject
	bound := approved != nil && approved.Identity == discovery.Identity && approved.Fingerprint == discovery.Fingerprint
	// Invocation approval is consumed once; rebuilds may only reuse its exact grant.
	decision := opts.Trust
	if opts.Disabled || opts.Trust == TrustDeny {
		decision = TrustDeny
	} else if approved != nil {
		decision = ""
		if bound {
			decision = TrustOnce
		}
	}
	if decision == "" && persisted {
		decision = TrustOnce
	}
	if decision == "" && len(discovery.Manifest) > 0 && opts.OnTrustRequest != nil {
		decision, err = opts.OnTrustRequest(ProjectTrustRequest{
			Cwd:         discovery.Cwd,
			Identity:    discovery.Identity,
			Fingerprint: discovery.Fingerprint,
			Manifest:    append([]ManifestEntry(nil), discovery.Manifest...),
			Changed:     record != nil && !persisted || approved != nil && approved.Identity == discovery.Identity && !bound,
		})
		if err != nil {
			return nil, err
		}
	}
	trusted := decision == TrustOnce || decision == TrustPersistent
	// Close the approval TOCTOU window before applying any project settings.
	current, err := DiscoverProject(discovery.Cwd, opts.Disabled)
	if err == nil && current.Fingerprint != discovery.Fingerprint {
		err = configError(ChangedError)
	}
	if err != nil {
		_ = disposeLive(discovery.Identity)
		return nil, err
	}
	merged, err := MergeProjectConfig(global, current, opts.Overrides, trusted)
	if err != nil {
		return nil, err
	}
	if decision == TrustPersistent {
		if err := WriteTrust(current.Cwd, current.Identity, current.Fingerprint); err != nil {
			return nil, err
		}
	}
	ctx := &ResolvedProjectContext{
		Cwd:            current.Cwd,
		Identity:       current.Identity,
		Fingerprint:    current.Fingerprint,
		discovery:      current,
		globalConfig:   cloneAppConfig(global),
		options:        opts,
		config:         merged.Config,
		sources:        merged.Sources,
		projectServers: merged.ProjectServers,
		extensions:     merged.Extensions,
		authorized:     trusted,
		owners:         map[string]*ownerState{},
	}
	registerLive(ctx)
	return &ResolvedProject{Config: merged.Config, Project: ctx}, nil
}

type loadedPrompt struct {
	command    *commands.Command
	sourcePath string
}

// loadPromptCommands mirrors the TS loader: later directories replace earlier
// named prompts, the lexicographically smallest path wins within a directory,
// and disabled names win last.
func loadPromptCommands(directories []string, disabled []string) []*commands.Command {
	byName := map[string]*commands.Command{}
	var order []string
	for _, base := range directories {
		info, err := os.Lstat(base)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		loaded := walkPromptDir(base, base)
		sort.Slice(loaded, func(i, j int) bool { return loaded[i].sourcePath < loaded[j].sourcePath })
		seen := map[string]bool{}
		for _, item := range loaded {
			if seen[item.command.Name] {
				continue
			}
			seen[item.command.Name] = true
			if _, exists := byName[item.command.Name]; !exists {
				order = append(order, item.command.Name)
			}
			byName[item.command.Name] = item.command
		}
	}
	for _, name := range disabled {
		delete(byName, name)
	}
	out := make([]*commands.Command, 0, len(order))
	for _, name := range order {
		if command, exists := byName[name]; exists {
			out = append(out, command)
		}
	}
	return out
}

func walkPromptDir(base, dir string) []loadedPrompt {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []loadedPrompt
	for _, entry := range entries {
		full := filepath.Join(dir, entry.Name())
		info, err := os.Lstat(full)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if info.IsDir() {
			out = append(out, walkPromptDir(base, full)...)
			continue
		}
		if !strings.HasSuffix(entry.Name(), commands.CommandFileExtension) {
			continue
		}
		if command := parsePromptFile(base, full); command != nil {
			out = append(out, loadedPrompt{command: command, sourcePath: full})
		}
	}
	return out
}

func parsePromptFile(base, full string) *commands.Command {
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	rel := strings.TrimPrefix(full, base+string(filepath.Separator))
	rel = strings.TrimSuffix(rel, commands.CommandFileExtension)
	parts := strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' })
	for i, part := range parts {
		parts[i] = strings.ReplaceAll(strings.ToLower(part), " ", "-")
	}
	name := strings.Join(parts, ":")
	if name == "" {
		return nil
	}
	description := ""
	hint := ""
	raw := strings.TrimPrefix(string(data), "\ufeff")
	fm, body, ok := frontmatter.Split(raw)
	if !ok {
		body = raw
	} else {
		var fields map[string]any
		if yaml.Unmarshal([]byte(fm), &fields) == nil {
			if value, exists := fields["description"]; exists {
				description, _ = value.(string)
			}
			if value, exists := fields["argument-hint"]; exists {
				hint, _ = value.(string)
			}
		}
	}
	if description == "" {
		if hint != "" {
			description = "custom command (args: " + hint + ")"
		} else {
			description = "custom command"
		}
	}
	rendered := body
	return &commands.Command{
		Name:        name,
		Type:        commands.TypePrompt,
		Description: description + " " + commands.CustomCommandTag,
		Handler: func(ctx *commands.Context) string {
			return commands.RenderBody(rendered, ctx.Args)
		},
	}
}
