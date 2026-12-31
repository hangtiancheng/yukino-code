package yukino

import (
	"slices"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func (s *AgentSession) toolSources() func(tools.Tool) string {
	return bootstrap.ToolSources(s.servers, s.authorized)
}

func (s *AgentSession) saveRuntimeState() error {
	return s.captureRuntimeState(s.provider, s.client)
}

func (s *AgentSession) captureRuntimeState(provider *config.ProviderConfig, client llm.Client) error {
	if !s.persist || s.conv.HasPendingToolResults() {
		return nil
	}
	snapshot := bootstrap.RuntimeSnapshot{Provider: provider, Client: client, Registry: s.registry, Sources: s.toolSources()}
	return snapshot.Save(s.cwd, s.sessionID, &s.lastState)
}

type runtimeRestore struct {
	state *session.RuntimeState
	modelRuntime
}

func (s *AgentSession) prepareRuntime(state *session.RuntimeState) (runtimeRestore, error) {
	if err := s.refreshProject(false); err != nil || state == nil {
		return runtimeRestore{}, err
	}
	providers := s.cfg.Providers
	s.mu.Lock()
	binding := s.binding(state.Provider)
	s.mu.Unlock()
	var fallback *config.ProviderConfig
	matchesName := func(p config.ProviderConfig) bool { return p.Name == state.Provider.Name }
	if !slices.ContainsFunc(providers, matchesName) {
		fallback = binding.fallback
	}
	provider, err := bootstrap.ResolveSessionProvider(state, providers, fallback)
	if err != nil {
		return runtimeRestore{}, err
	}
	model, err := prepareModel(*provider, binding.borrowed, s.cwd, s.systemPrompt)
	if err != nil {
		return runtimeRestore{}, err
	}
	return runtimeRestore{state, model}, nil
}

func (s *AgentSession) applyRuntime(restore runtimeRestore) {
	s.lastState = restore.state
	if restore.provider != nil {
		restore.configureClient()
		s.installModel(restore.modelRuntime)
	}
	s.registry.RestoreDeclarations(restore.state, s.toolSources(), s.explicitTools)
}
