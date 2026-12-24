package ui

import (
	"context"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/compact"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/file_history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/prompt"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	"github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func (m *Model) newRunAgent(ctx context.Context) *agent.Agent {
	handle := m.ag
	running := agent.New(handle.Client, m.registry, handle.Protocol)
	running.OnPermissionRequest = func(ctx context.Context, ev agent.PermissionRequestEvent) agent.PermissionReply {
		return agent.PermissionReply{Response: agent.PermissionResponse(m.requestHostPermission(ctx, tools.PermissionRequest{
			ToolName: ev.ToolName, Desc: ev.Desc, AgentName: ev.AgentName, Cwd: ev.Cwd,
			ToolCallID: ev.ToolID, Args: ev.Args, RememberPatterns: ev.Decision.RememberPatterns,
		}))}
	}
	running.Cache = handle.Cache
	running.SetPreferences(handle.Preferences())
	running.Checker = handle.Checker
	running.WorkDir = m.getWorkDir()
	running.SetSessionID(m.sessionID)
	running.ContextWindow = handle.ContextWindow
	running.MaxOutputTokens = handle.MaxOutputTokens
	running.GoalManager = m.currentGoal()
	running.ShouldContinueGoal = handle.NoPendingFollowUps
	running.Hooks = handle.Hooks
	running.FileHistory = m.fileHistory
	running.FileStateCache = handle.FileStateCache
	running.TaskManager = m.taskMgr
	running.RecoveryState = handle.RecoveryState
	running.ShareActiveSkills(handle)
	running.ShareRecall(handle)
	running.Instructions = m.loadCustomInstructions(m.getWorkDir())
	if m.memoryEnabled && m.memoryMgr != nil {
		running.MemoryContent = m.memoryMgr.BuildSystemReminder()
	}
	if m.skillCatalog != nil {
		running.SkillSection = skills.BuildSkillSection(m.skillCatalog)
	}
	running.SkillDeltaFn = m.skillDelta
	running.ToolNameFilter = handle.ToolNameFilter
	running.CoordinatorActiveFn = handle.CoordinatorActiveFn
	running.NotificationFn = m.drainTaskNotifications
	m.wireMemoryTasks(running)
	query := ""
	for _, message := range m.conversation.GetMessages() {
		if message.Role == "user" {
			query = message.ContentText()
		}
	}
	running.MemoryRecallCh = m.prefetchRelevantMemories(ctx, query)
	return running
}

func (m *Model) switchSession(id string, runtime sessionRuntime) error {
	store, err := todo.NewStore(id)
	if err != nil {
		return err
	}
	bindTodos, err := m.todoList.PrepareStore(store)
	if err != nil {
		return err
	}
	if m.taskMgr != nil {
		if err := m.taskMgr.StopAll(m.lifeCtx); err != nil {
			return err
		}
		if err := m.taskMgr.UseSession(id); err != nil {
			return err
		}
	}
	if m.teamMgr != nil {
		m.teamMgr.StopAll()
	}
	m.stopMemoryTasks()
	m.chatMessages = nil
	m.committedUpTo = 0
	m.conversation.Reset()
	m.pendingMessages = nil
	m.steeringPending = nil
	m.queuePaused = false
	m.sessionID = id
	m.applySessionRuntime(runtime)
	m.resetSessionContext()
	m.resume = nil
	m.subagents = nil
	m.fileHistory = file_history.New(id)
	m.defaultTools.EditFile.FileHistory = m.fileHistory
	m.defaultTools.WriteFile.FileHistory = m.fileHistory
	bindTodos()
	if m.ag != nil {
		m.ag.SetSessionID(id)
		m.ag.FileHistory = m.fileHistory
		m.ag.GoalManager = m.currentGoal()
		m.resetWarming()
		if m.ag.Checker != nil {
			m.ag.Checker.SetPlanFilePath("")
		}
	}
	clear(m.mcpAnnounced)
	m.totalInput, m.totalOutput, m.totalCacheRead, m.totalCacheCreation = 0, 0, 0, 0
	m.interactionStats = bootstrap.InteractionSummary{StartedAt: float64(time.Now().UnixMilli())}
	m.activeToolIDs = nil
	m.agentStartedAt, m.toolBatchStartedAt = time.Time{}, time.Time{}
	return nil
}

func (m *Model) resetSessionContext() {
	clear(m.announcedSkills)
	if m.ag != nil {
		m.ag.FileStateCache.Clear()
		m.ag.ResetRecall()
		m.ag.RecoveryState = compact.NewRecoveryState()
	}
	m.syncTreeSession()
}

func (m *Model) injectSessionContext() {
	instructions := m.loadCustomInstructions(m.getWorkDir())
	memories := ""
	if m.memoryEnabled && m.memoryMgr != nil {
		memories = m.memoryMgr.BuildSystemReminder()
	}
	m.conversation.InjectLongTermMemory(instructions, memories, "")
	if m.mcpMgr != nil {
		mcp.SyncMcpInstructions(m.conversation, m.mcpAnnounced, m.mcpMgr)
	}
}

func (m Model) promptEnvironment(cwd string) prompt.EnvironmentContext {
	return prompt.ProjectEnvironment(cwd, m.authorized != nil)
}
func (m Model) providerSystemPrompt(provider *config.ProviderConfig, cwd string) string {
	env := m.promptEnvironment(cwd)
	env.Model = provider.Model
	return m.Invocation.SystemPrompt(env)
}

func (m *Model) resetWarming() {
	if m.ag == nil {
		return
	}
	if m.ag.Cache != nil {
		m.ag.Cache.Dispose()
		m.ag.Cache = nil
	}
	m.ag.Client = m.client
	if m.systemPrompt != "" {
		m.ag.EnableCacheWarming(m.selectedProvider, m.systemPrompt)
	}
}
func (m *Model) bindClient(client llm.Client, provider *config.ProviderConfig, systemPrompt string) {
	m.systemPrompt = systemPrompt
	m.client = client
	if m.ag != nil {
		defer m.resetWarming()
		m.registry.RegisterBorrowed(&skills.LoadSkillTool{Catalog: m.skillCatalog, Host: m, ForkHost: m})
		m.registry.RevalidateRestoredTools(m.lastState, bootstrap.ToolSources(m.mcpConfigs, m.authorized))
		m.ag.Protocol = provider.Protocol
		m.ag.ContextWindow = config.GetContextWindow(provider)
		m.ag.MaxOutputTokens = config.GetMaxOutputTokens(provider)
		if m.ag.Hooks != nil {
			m.ag.Hooks.AgentRunner = newAgentHookRunner(client)
		}
	}
	if tool, ok := m.registry.Get("Agent").(*subagent.AgentTool); ok {
		tool.SetClient(client, provider)
	}
}

func (m *Model) saveRuntimeState() error {
	if m.ag == nil || m.selectedProvider == nil || m.mcpConnecting || m.conversation.HasPendingToolResults() {
		return nil
	}
	snapshot := bootstrap.RuntimeSnapshot{Provider: m.selectedProvider, Client: m.client, Registry: m.registry, Sources: bootstrap.ToolSources(m.mcpConfigs, m.authorized)}
	return snapshot.Save(m.getWorkDir(), m.sessionID, &m.lastState)
}

func (m *Model) restoreDeclarations(state *session.RuntimeState) {
	m.lastState = state
	m.registry.RestoreDeclarations(state, bootstrap.ToolSources(m.mcpConfigs, m.authorized), m.Invocation.Policy.Explicit())
}

type sessionRuntime struct {
	state       *session.RuntimeState
	replacement *providerChangeDoneMsg
}

func (m Model) prepareSessionRuntime(state *session.RuntimeState) (sessionRuntime, error) {
	var replacement *providerChangeDoneMsg
	if state != nil && !m.Invocation.ExplicitProvider {
		provider, err := bootstrap.ResolveSessionProvider(state, m.providers, nil)
		if err != nil {
			return sessionRuntime{}, err
		}
		systemPrompt := m.providerSystemPrompt(provider, m.getWorkDir())
		client, err := llm.NewClient(provider, systemPrompt)
		if err != nil {
			return sessionRuntime{}, err
		}
		replacement = &providerChangeDoneMsg{provider: *provider, systemPrompt: systemPrompt, client: client}
	}
	return sessionRuntime{state, replacement}, nil
}

func (m *Model) applySessionRuntime(runtime sessionRuntime) {
	replacement := runtime.replacement
	if m.ag != nil {
		m.ag.ClearActiveSkills()
		m.ag.SetToolFilter(teams.CoordinatorToolFilter(m.EnableCoordinatorMode))
	}
	if replacement != nil {
		m.registry.RestoreDeclarations(nil, nil, false)
		m.selectedProvider = &replacement.provider
		m.bindClient(replacement.client, m.selectedProvider, replacement.systemPrompt)
		mcp.DecideAndApply(m.registry, m.selectedProvider.BaseURL, m.selectedProvider.Protocol)
	}
	m.restoreDeclarations(runtime.state)
}
