package yukino

import (
	"errors"
	"slices"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/prompt"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
)

const maxClientBindings = 16

type clientBinding struct {
	target   session.ProviderTarget
	fallback *config.ProviderConfig
	borrowed llm.Client
}

func (s *AgentSession) binding(target session.ProviderTarget) clientBinding {
	for i := len(s.bindings) - 1; i >= 0; i-- {
		if s.bindings[i].target == target {
			return s.bindings[i]
		}
	}
	return clientBinding{}
}

func (s *AgentSession) rememberProvider(p *config.ProviderConfig, borrowed llm.Client) {
	target := bootstrap.ProviderTarget(p)
	s.bindings = slices.DeleteFunc(s.bindings, func(b clientBinding) bool { return b.target == target })
	if len(s.bindings) == maxClientBindings {
		s.bindings = slices.Delete(s.bindings, 0, 1)
	}
	binding := clientBinding{target: target, borrowed: borrowed}
	if !slices.ContainsFunc(s.global.Providers, func(entry config.ProviderConfig) bool { return entry.Name == p.Name }) {
		binding.fallback = new(*p)
	}
	s.bindings = append(s.bindings, binding)
}

func clientProtocol(client llm.Client) string {
	if c, ok := client.(interface{ Protocol() string }); ok {
		return c.Protocol()
	}
	return ""
}

type modelRuntime struct {
	provider     *config.ProviderConfig
	client       llm.Client
	borrowed     llm.Client
	clientPrompt string
}

func prepareModel(p config.ProviderConfig, borrowed llm.Client, cwd, systemPrompt string) (modelRuntime, error) {
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Model) == "" {
		return modelRuntime{}, errors.New("provider name and model are required")
	}
	if p.Thinking != "" && !config.IsValidThinkingLevel(p.Thinking) {
		return modelRuntime{}, errors.New("invalid thinking level")
	}
	p = config.WithProviderDefaults(p)
	if borrowed != nil {
		if protocol := clientProtocol(borrowed); protocol != "" && protocol != p.Protocol {
			return modelRuntime{}, errors.New("provider and client protocols do not match")
		}
		return modelRuntime{&p, borrowed, borrowed, systemPrompt}, nil
	}
	if p.BaseURL == "" {
		return modelRuntime{}, errors.New("model changes require a configured provider target or a replacement client")
	}
	if systemPrompt == "" {
		env := prompt.EnvironmentWithoutGit(cwd)
		env.Model = p.Model
		systemPrompt = prompt.BuildSystemPrompt(env)
	}
	client, err := llm.NewClient(&p, systemPrompt)
	if err != nil {
		return modelRuntime{}, err
	}
	return modelRuntime{&p, client, nil, systemPrompt}, nil
}

func (m modelRuntime) configureClient() {
	if m.borrowed == nil {
		return
	}
	if m.clientPrompt != "" {
		m.borrowed.SetSystemPrompt(m.clientPrompt)
	}
	if control, ok := m.borrowed.(llm.ThinkingLevelControl); ok {
		m.provider.Thinking = control.SetThinkingLevel(m.provider.Thinking)
	}
}

func (s *AgentSession) installModel(model modelRuntime) {
	s.modelRuntime = model
	p := model.provider
	s.rememberProvider(p, model.borrowed)
	mcp.DecideAndApply(s.registry, p.BaseURL, p.Protocol)
	if tool, ok := s.registry.Get("Agent").(*subagent.AgentTool); ok {
		tool.SetClient(model.client, p)
	}
}

// SetModel switches the session to a provider. Pass nil to use an exact
// borrowed binding or build a client from the provider's endpoint.
func (s *AgentSession) SetModel(provider config.ProviderConfig, client llm.Client) error {
	p := provider.Clone()
	return s.changeModel(func() (config.ProviderConfig, error) { return p, nil }, client)
}

func (s *AgentSession) requestedModel(command string, args map[string]any) (config.ProviderConfig, error) {
	provider := *s.provider
	providers := s.cfg.Providers
	if command == "cycle_model" {
		if len(providers) == 0 {
			return provider, nil
		}
		i := slices.IndexFunc(providers, func(p config.ProviderConfig) bool {
			return p.Name == provider.Name && p.BaseURL == provider.BaseURL && p.Model == provider.Model
		})
		return providers[cycleIndex(i, len(providers), args)], nil
	}
	model := str(args, "model")
	if model == "" {
		return provider, errors.New("model is required")
	}
	if name := str(args, "provider"); name != "" {
		i := slices.IndexFunc(providers, func(p config.ProviderConfig) bool { return p.Name == name })
		if i < 0 {
			return provider, errors.New("unknown provider")
		}
		provider = providers[i]
	}
	return provider.WithModel(model), nil
}

func (s *AgentSession) changeModel(selectProvider func() (config.ProviderConfig, error), borrowed llm.Client) error {
	ctx, end, err := s.beginRun(s.signal, 0)
	if err != nil {
		return err
	}
	defer end()
	if err := s.refreshProject(false); err != nil {
		return err
	}
	p, err := selectProvider()
	if err != nil {
		return err
	}
	if borrowed == nil {
		s.mu.Lock()
		borrowed = s.binding(bootstrap.ProviderTarget(&p)).borrowed
		s.mu.Unlock()
	}
	if p.Thinking == "" {
		p.Thinking = s.provider.Thinking
	}
	model, err := prepareModel(p, borrowed, s.cwd, s.systemPrompt)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.IsDisposed() || s.closing {
		return ErrSessionDisposed
	}
	var old string
	control, _ := borrowed.(llm.ThinkingLevelControl)
	if control != nil {
		old = control.GetThinkingLevel()
	}
	model.configureClient()
	if err := s.captureRuntimeState(model.provider, model.client); err != nil {
		if control != nil {
			control.SetThinkingLevel(old)
		}
		return err
	}

	s.installModel(model)
	s.resetAgent()
	return nil
}
