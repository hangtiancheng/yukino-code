package sdk

import (
	"context"
	"errors"
	"reflect"
	"slices"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/workflow"
)

func resolveProject(ctx context.Context, id, cwd string, global *config.AppConfig, opts project.ResolveOptions, ask TrustFunc) (*project.ResolvedProject, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if ask != nil {
		opts.OnTrustRequest = func(request project.ProjectTrustRequest) (project.TrustDecision, error) {
			decision, err := ask(ctx, id, request)
			if err != nil {
				return project.TrustDeny, err
			}
			if err := ctx.Err(); err != nil {
				return project.TrustDeny, err
			}
			return decision, nil
		}
	}
	return project.ResolveProjectConfig(cwd, global, opts)
}

func (s *Session) setProject(resolved *project.ResolvedProject) {
	s.authorized = resolved.Project.Authorized()
	s.trusted = resolved.Project.Trusted()
	s.sources = s.sources[:0]
	for _, source := range resolved.Project.GetSources() {
		switch source.Field {
		case "theme", "code_mode", "display", "auto_retry", "auto_compaction", "steering_mode", "follow_up_mode":
			if s.overrides.Has(source.Field) {
				source.Scope = "override"
			}
			s.sources = append(s.sources, source)
		}
	}
}

func (s *Session) configureWorkflow() {
	if !s.trusted || !s.toolAllowed(workflow.WorkflowToolName) {
		s.registry.Unregister(workflow.WorkflowToolName)
		return
	}
	workflow.AttachWorkflow(workflow.WorkflowServiceOptions{
		WorkflowBackendOptions: workflow.WorkflowBackendOptions{Registry: s.registry, GetClient: func() llm.Client { return s.client }, GetProvider: func() *config.ProviderConfig { return s.provider }},
		Cwd:                    s.cwd, TaskManager: s.taskMgr,
	})
}

func (s *Session) refreshProject(force bool) error {
	if s.taskMgr.HasRunning() {
		return errors.New("session busy")
	}
	global := s.global
	if s.configPath != "" {
		cfg, err := config.LoadConfig(s.configPath, config.LoadOptions{AllowEmptyProviders: true})
		if err != nil {
			return err
		}
		global = *cfg
	}
	resolved, err := resolveProject(s.runContext, s.sessionID, s.cwd, &global, project.ResolveOptions{AuthorizedProject: s.authorized, Disabled: s.disabled}, s.onTrustRequest)
	if err != nil {
		return err
	}
	defer resolved.Project.Dispose()
	next := resolved.Project.ConfigSnapshot()
	if err := hooks.Validate(next.Hooks); err != nil {
		return err
	}
	if err := s.runContext.Err(); err != nil {
		return err
	}
	if !force && reflect.DeepEqual(s.authorized, resolved.Project.Authorized()) && reflect.DeepEqual(next, s.cfg) {
		return nil
	}
	if err := s.applyReload(resolved, &global, next); err != nil {
		return err
	}
	s.connectServers(s.runContext, next)
	return s.runContext.Err()
}

func (s *Session) applyReload(resolved *project.ResolvedProject, global, next *config.AppConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.IsDisposed() {
		return errors.New("session disposed")
	}
	if s.trusted && !resolved.Project.Trusted() {
		if service := workflow.GetWorkflowService(s.registry); service != nil {
			if err := service.Shutdown(); err != nil {
				return err
			}
		}
	}
	catalog, err := bootstrap.LoadSkillCatalog(resolved)
	if err != nil {
		return err
	}
	s.catalog = catalog
	s.setProject(resolved)
	s.bindSkills()
	s.global, s.cfg = *global, next
	s.teamMgr.SetCoordinatorMode(next.EnableCoordinatorMode)
	s.engine = nil
	if len(next.Hooks) > 0 {
		s.engine = hooks.NewEngine(next.Hooks)
	}
	s.configureWorkflow()
	prefs := config.MergePreferences(next.RuntimePreferences, &s.overrides)
	if s.allowCodeMode && prefs.CodeMode != s.preferences.CodeMode {
		code_mode.Configure(s.registry, prefs.CodeMode)
	}
	s.preferences = prefs
	bootstrap.ConfigureBashShell(s.registry, next)
	bootstrap.ConfigureBashSandbox(s.registry, s.cwd, next.Sandbox, s.checker)
	s.registry.RevalidateRestoredTools(s.lastState, s.toolSources())
	s.resetAgent()
	return nil
}

func (s *Session) connectServers(ctx context.Context, next *config.AppConfig) {
	if !reflect.DeepEqual(s.servers, next.MCPServers) {
		for _, cfg := range s.servers {
			s.mcpMgr.Unregister(cfg.Name)
		}
		for _, tool := range s.registry.ListTools() {
			if _, ok := tool.(*mcp.MCPToolWrapper); ok {
				s.registry.Unregister(tool.Name())
			}
		}
		s.servers = slices.Clone(next.MCPServers)
		result := s.mcpMgr.ConnectAll(ctx, s.servers)
		for _, item := range result.Tools {
			if s.toolAllowed(item.Tool.Name()) {
				s.registry.Register(item.Tool)
			}
		}
	}
	mcp.DecideAndApply(s.registry, s.provider.BaseURL, s.provider.Protocol)
}
