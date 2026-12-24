package bootstrap

import (
	"errors"
	"net/url"
	"reflect"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func ProviderTarget(p *config.ProviderConfig) session.ProviderTarget {
	endpoint := p.BaseURL
	if u, err := url.Parse(endpoint); err == nil && u.IsAbs() {
		u.Host = strings.ToLower(u.Host)
		if u.Scheme == "https" && u.Port() == "443" || u.Scheme == "http" && u.Port() == "80" {
			u.Host = strings.TrimSuffix(u.Host, ":"+u.Port())
		}
		endpoint = strings.TrimRight(u.String(), "/")
	}
	id := session.Fingerprint(struct {
		Protocol string `json:"protocol"`
		Endpoint string `json:"endpoint"`
	}{p.Protocol, endpoint})
	return session.ProviderTarget{Name: p.Name, Model: p.Model, Protocol: p.Protocol, EndpointFingerprint: id}
}

func ResolveSessionProvider(state *session.RuntimeState, providers []config.ProviderConfig, current *config.ProviderConfig) (*config.ProviderConfig, error) {
	target := state.Provider
	for i := 0; i <= len(providers); i++ {
		p := current
		if i < len(providers) {
			p = &providers[i]
		}
		if p == nil || p.Name != target.Name || p.Protocol != target.Protocol || ProviderTarget(p).EndpointFingerprint != target.EndpointFingerprint {
			continue
		}
		next := p.WithModel(target.Model)
		next.Thinking = state.Thinking
		next = config.WithProviderDefaults(next)
		return &next, nil
	}
	return nil, errors.New("Session provider target is unavailable; choose a configured provider explicitly")
}

func ToolSources(configs []config.MCPServerConfig, authorized *project.AuthorizedProject) func(tools.Tool) string {
	type source struct {
		Category           tools.ToolCategory      `json:"category"`
		Server             string                  `json:"server"`
		Scope              string                  `json:"scope"`
		ProjectRoot        string                  `json:"projectRoot,omitempty"`
		ProjectFingerprint string                  `json:"projectFingerprint,omitempty"`
		Config             *config.MCPServerConfig `json:"config"`
	}
	servers := make(map[string]*config.MCPServerConfig, len(configs))
	for i := range configs {
		servers[configs[i].Name] = &configs[i]
	}
	type key struct {
		server   string
		category tools.ToolCategory
	}
	cache := make(map[key]string)
	return func(tool tools.Tool) string {
		server, ok := tool.(interface{ MCPServerName() string })
		if !ok {
			return session.Fingerprint(struct {
				Scope    string             `json:"scope"`
				Name     string             `json:"name"`
				Category tools.ToolCategory `json:"category"`
			}{"native", tool.Name(), tool.Category()})
		}
		k := key{server.MCPServerName(), tool.Category()}
		if fingerprint, ok := cache[k]; ok {
			return fingerprint
		}
		cfg := servers[k.server]
		if cfg == nil {
			return ""
		}
		value := source{Category: k.category, Server: k.server, Scope: "global", Config: cfg}
		if cfg.ProjectRoot != "" {
			value.Scope = "project"
			value.ProjectRoot = cfg.ProjectRoot
		} else if cfg.Runtime {
			value.Scope = "runtime"
		}
		if value.Scope != "global" && authorized != nil {
			value.ProjectFingerprint = authorized.Fingerprint
		}
		fingerprint := session.Fingerprint(value)
		cache[k] = fingerprint
		return fingerprint
	}
}

type RuntimeSnapshot struct {
	Provider *config.ProviderConfig
	Client   llm.Client
	Registry *tools.Registry
	Sources  func(tools.Tool) string
}

func (r RuntimeSnapshot) Capture() (*session.RuntimeState, error) {
	provider, client := r.Provider, r.Client
	declarations, err := r.Registry.SnapshotDeclarations(r.Sources)
	if err != nil {
		return nil, err
	}
	thinking := provider.Thinking
	if control, ok := client.(llm.ThinkingLevelControl); ok {
		thinking = control.GetThinkingLevel()
	}
	if thinking == "" {
		thinking = "off"
	}
	state := &session.RuntimeState{Provider: ProviderTarget(provider), Thinking: thinking, Tools: declarations, Discovered: []string{}}
	for _, d := range declarations {
		if r.Registry.IsDiscovered(d.Name) {
			state.Discovered = append(state.Discovered, d.Name)
		}
	}
	if !state.Valid() {
		return nil, errors.New("invalid session runtime state")
	}
	return state, nil
}

func (r RuntimeSnapshot) Save(cwd, id string, previous **session.RuntimeState) error {
	state, err := r.Capture()
	if err != nil {
		return err
	}
	if reflect.DeepEqual(*previous, state) {
		return nil
	}
	if err := session.SaveMessage(cwd, id, session.Message{Role: "system", Type: session.TypeRuntimeState, Timestamp: session.Now(), State: state}); err != nil {
		return err
	}
	*previous = state
	return nil
}
