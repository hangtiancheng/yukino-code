package ui

import (
	"context"
	"errors"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/workflow"
)

type ProjectResources struct {
	catalog    *skills.Catalog
	authorized *project.AuthorizedProject
	prompts    []*commands.Command
	sources    []project.ProjectSource
	configPath string
	disabled   bool
}

func ReadProjectResources(resolved *project.ResolvedProject, path string, disabled bool) (ProjectResources, error) {
	prompts, err := bootstrap.LoadPromptCommands(resolved)
	if err != nil {
		return ProjectResources{}, err
	}
	catalog, err := bootstrap.LoadSkillCatalog(resolved)
	if err != nil {
		return ProjectResources{}, err
	}
	return ProjectResources{catalog: catalog, authorized: resolved.Project.Authorized(), prompts: prompts, sources: resolved.Project.GetSources(), configPath: path, disabled: disabled}, nil
}

type resourcesLoaded struct {
	resources ProjectResources
	cfg       *config.AppConfig

	err error
}

type mcpCommandDone string

func (m Model) askQuestion(ctx context.Context, q tools.Question) (string, error) {
	response := make(chan tools.QuestionResponse, 1)
	select {
	case m.askUserCh <- tools.AskUserRequest{Questions: []tools.Question{q}, ResponseCh: response, Context: ctx}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case result := <-response:
		return result.Answers[q.Text], nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (m Model) askChoice(ctx context.Context, text string, labels []string, custom bool) (string, error) {
	answer, err := m.askQuestion(ctx, tools.ChoiceQuestion(text, labels, custom))
	if answer == "" && err == nil {
		return "", context.Canceled
	}
	return answer, err
}

func (m Model) loadResources() (msg resourcesLoaded) {
	global, err := config.LoadConfig(m.configPath, config.LoadOptions{AllowEmptyProviders: true})
	if err != nil {
		return resourcesLoaded{err: err}
	}
	resolved, err := bootstrap.ResolveProjectResources(m.mcpCommandCtx, m.getWorkDir(), global, bootstrap.ProjectTrustOptions{AuthorizedProject: m.authorized, Disabled: m.disabled, Ask: m.askQuestion})
	if err != nil {
		return resourcesLoaded{err: err}
	}
	defer func() { msg.err = errors.Join(msg.err, resolved.Project.Dispose()) }()
	msg.cfg = resolved.Project.ConfigSnapshot()
	if msg.err = hooks.Validate(msg.cfg.Hooks); msg.err != nil {
		return
	}
	if msg.resources, msg.err = ReadProjectResources(resolved, m.configPath, m.disabled); msg.err != nil {
		return
	}

	return
}

func (m Model) applyResources(msg resourcesLoaded) (tea.Model, tea.Cmd) {
	if m.mcpCommandCtx != nil && m.mcpCommandCtx.Err() != nil {
		m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: mcp.MCPCommandCancelled})
		return m.finishMCPCommand()
	}
	if msg.err != nil {
		m.chatMessages = append(m.chatMessages, chatMessage{role: "error", content: "Reload failed: " + msg.err.Error()})
		return m.finishMCPCommand()
	}
	m.ProjectResources = msg.resources
	m.EnableCoordinatorMode = msg.cfg.EnableCoordinatorMode
	if m.teamMgr != nil {
		m.teamMgr.SetCoordinatorMode(m.EnableCoordinatorMode)
	}
	bootstrap.ConfigureBashShell(m.registry, msg.cfg)
	if m.settingSources == nil {
		m.settingSources = map[string]string{}
	}
	m.mcpConfigs = msg.cfg.MCPServers
	m.hookConfigs = msg.cfg.Hooks
	if m.ag != nil {
		m.ag.Hooks = nil
		if len(m.hookConfigs) > 0 {
			m.ag.Hooks = hooks.NewEngine(m.hookConfigs)
			m.ag.Hooks.AgentRunner = newAgentHookRunner(m.client)
		}
		if m.ag.Cache != nil {
			m.ag.Cache.Invalidate("reload")
		}
	}
	m.skillCatalog = msg.resources.catalog
	m.registry.RegisterBorrowed(&skills.LoadSkillTool{Catalog: m.skillCatalog, Host: m, ForkHost: m})
	m.registerInstallSkill(m.getWorkDir())
	clear(m.announcedSkills)
	registry := newUICommandRegistry()
	for _, cmd := range m.prompts {
		if !registry.Has(cmd.Name) {
			registry.Register(cmd)
		}
	}
	bootstrap.WireSkillsToRegistry(m.skillCatalog, registry, &m)
	if service := workflow.GetWorkflowService(m.registry); m.authorized != nil && service != nil {
		_ = service.RegisterNamedCommands(registry)
	}
	*m.cmdRegistry = *registry
	m.injectSessionContext()
	prefs := msg.cfg.RuntimePreferences
	for _, source := range m.sources {
		if m.settingSources[source.Field] != "override" {
			m.settingSources[source.Field] = source.Scope
		}
	}
	for _, patch := range m.settingOverrides {
		prefs = config.MergePreferences(prefs, patch)
	}
	m.applyPreferences(prefs)
	if m.ag == nil && m.selectedProvider != nil {
		if m.cancelMCPCommand != nil {
			m.cancelMCPCommand()
		}
		m.cancelMCPCommand, m.mcpCommandCtx, m.commandBusy = nil, nil, false
		p := m.selectedProvider
		for i := range msg.cfg.Providers {
			candidate := &msg.cfg.Providers[i]
			if candidate.Name == p.Name && candidate.BaseURL == p.BaseURL {
				p = candidate
				break
			}
		}
		m.selectedProvider = p
		cmd := m.activateInitialProvider(p)
		return m, cmd
	}
	return m.reloadMCP()
}
