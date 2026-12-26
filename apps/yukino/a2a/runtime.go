package a2a

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/compact"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/file_history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/goal"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory/background"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/prompt"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	"github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/workflow"
)

// Runtime is the minimal agent runtime surface the A2A executor drives,
// mirroring the reference A2aRuntime interface.
type Runtime interface {
	SessionID() string
	Cwd() string
	Run(text string) (<-chan agent.AgentEvent, error)
	Abort()
	Dispose() error
}

// agentRuntime boots the full yukino agent stack for a cwd.
type agentRuntime struct {
	trusted   bool
	sessionID string
	cwd       string

	provider       *config.ProviderConfig
	preferences    config.RuntimePreferences
	client         llm.Client
	conv           *conversation.Manager
	registry       *tools.Registry
	checker        *permissions.Checker
	fileHistory    *file_history.History
	fileStateCache *tools.FileStateCache
	recoveryState  *compact.RecoveryState
	goalManager    *goal.GoalManager
	hookEngine     *hooks.Engine
	skillCatalog   *skills.Catalog
	activeSkills   map[string]string
	teamMgr        *teams.TeamManager
	taskMgr        *subagent.TaskManager
	todoList       *todo.TaskList
	memoryMgr      *memory.Manager
	memoryTasks    *background.Tasks
	memoryEnabled  bool
	contextWindow  int

	enableCoordinatorMode bool

	mcpMgr       *mcp.Manager
	mcpAnnounced map[string]bool
	currentAgent *agent.Agent

	mu       sync.Mutex
	cancel   context.CancelFunc
	disposed bool
}

// RuntimeFactory builds a runtime for cwd. When sessionID is supplied the
// runtime is a recreation of a previously evicted session and restores that
// session's transcript so the conversation continues across eviction.
type RuntimeFactory func(cwd string, sessionID string) (Runtime, error)

// CreateA2aRuntime is the default factory: it boots the full yukino agent
// stack for cwd in non-interactive mode.
func CreateA2aRuntime(cwd string, sessionID string) (Runtime, error) {
	restoring := sessionID != ""
	var saved []session.Message
	var replay []conversation.Message
	if restoring {
		var lerr error
		saved, lerr = code_mode.LoadForResume(cwd, sessionID, true)
		if lerr != nil {
			return nil, lerr
		}
		if len(saved) == 0 {
			return nil, errors.New(TranscriptUnavailableError)
		}
		replay, lerr = session.RebuildFromSession(saved, false)
		if lerr != nil {
			return nil, lerr
		}
	} else {
		sessionID = session.NewID()
	}
	cfg, err := config.LoadConfig("", config.LoadOptions{})
	if err != nil {
		return nil, err
	}
	resolved, err := bootstrap.ResolveProjectResources(context.Background(), cwd, cfg, bootstrap.ProjectTrustOptions{})
	if err != nil {
		return nil, err
	}
	defer resolved.Project.Dispose()
	cfg = resolved.Project.ConfigSnapshot()
	catalog, err := bootstrap.LoadSkillCatalog(resolved)
	if err != nil {
		return nil, err
	}
	provider := config.ResolveDefaultProvider(cfg.Providers, cfg.DefaultProvider)
	if err := hooks.Validate(cfg.Hooks); err != nil {
		return nil, err
	}

	r := &agentRuntime{
		sessionID:             sessionID,
		cwd:                   cwd,
		provider:              provider,
		conv:                  conversation.NewManager(),
		fileHistory:           file_history.New(sessionID),
		fileStateCache:        tools.NewFileStateCache(),
		recoveryState:         &compact.RecoveryState{},
		goalManager:           goal.NewGoalManager(cwd, sessionID),
		skillCatalog:          catalog,
		trusted:               resolved.Project.Trusted(),
		activeSkills:          map[string]string{},
		teamMgr:               teams.NewTeamManager(cwd),
		memoryMgr:             memory.NewManager(cwd, nil),
		memoryEnabled:         cfg.MemoryEnabled(),
		preferences:           cfg.RuntimePreferences,
		contextWindow:         config.GetContextWindow(provider),
		enableCoordinatorMode: cfg.EnableCoordinatorMode,
		mcpAnnounced:          map[string]bool{},
	}
	r.teamMgr.CoordinatorMode = cfg.EnableCoordinatorMode
	// Restore pending notifications and reclaim interrupted teammates' work.
	r.teamMgr.RestoreFromDisk()
	_ = history.RegisterProject(cwd)

	store, err := todo.NewStore(sessionID)
	if err != nil {
		return nil, err
	}
	if r.todoList, err = todo.NewTaskList(store); err != nil {
		return nil, err
	}
	r.taskMgr = subagent.NewTaskManager()
	if err := r.taskMgr.UseSession(sessionID); err != nil {
		return nil, err
	}

	defaultTools := bootstrap.CreateToolRegistry(r.todoList, bootstrap.ToolRegistryOptions{
		CodeMode:        cfg.CodeMode,
		InteractionMode: "non-interactive",
		TeamMgr:         r.teamMgr,
		WorkDir:         cwd,
		GoalManager:     func() *goal.GoalManager { return r.goalManager },
	})
	r.registry = defaultTools.Registry
	bootstrap.ConfigureBashShell(r.registry, cfg)
	bootstrap.ConfigureBashSandbox(r.registry, cwd, cfg.Sandbox, nil)
	defaultTools.EditFile.FileHistory = r.fileHistory
	defaultTools.WriteFile.FileHistory = r.fileHistory

	env := prompt.DetectEnvironment(cwd)
	env.Model = provider.Model
	systemPrompt := prompt.BuildSystemPrompt(env)
	if r.client, err = llm.NewClient(provider, systemPrompt); err != nil {
		return nil, err
	}

	instructions := bootstrap.ProjectInstructions(cwd, r.trusted)
	memReminder := ""
	if r.memoryEnabled {
		memReminder = r.memoryMgr.BuildSystemReminder()
	}
	r.conv.InjectLongTermMemory(instructions, memReminder, "")

	if len(cfg.Hooks) > 0 {
		r.hookEngine = hooks.NewEngine(cfg.Hooks)
		r.hookEngine.AgentRunner = agentHookRunner(r.client)
	}

	tools.AttachBackgroundTaskManager(r.registry, r.taskMgr)
	manager := r.taskMgr
	r.registry.AddCleanup(func() error { return manager.StopAll(context.Background()) })
	r.registry.Register(&skills.LoadSkillTool{Catalog: r.skillCatalog, Host: r, ForkHost: r})
	r.registry.Register(&skills.InstallSkillTool{Cwd: cwd, Catalog: r.skillCatalog})

	r.registry.Register(&teams.TeamCreateTool{TeamMgr: r.teamMgr})
	r.registry.Register(&teams.TeamDeleteTool{TeamMgr: r.teamMgr})
	r.registry.Register(&teams.TeamListTool{TeamMgr: r.teamMgr})
	r.registry.Register(&teams.SendMessageTool{TeamMgr: r.teamMgr, SenderName: "leader"})
	r.registry.Register(&teams.TaskStopTool{TeamMgr: r.teamMgr, TaskManager: r.taskMgr})
	loader := subagent.NewAgentLoader()
	loader.LoadAll()
	r.registry.Register(&subagent.AgentTool{
		Client:        r.client,
		Provider:      provider,
		MemoryContent: memReminder,
		Registry:      r.registry,
		Protocol:      provider.Protocol,
		TaskMgr:       r.taskMgr,
		Loader:        loader,
		Conversation:  r.conv,
		TeamMgr:       r.teamMgr,
	})
	workflow.AttachWorkflow(workflow.WorkflowServiceOptions{
		WorkflowBackendOptions: workflow.WorkflowBackendOptions{
			Registry:    r.registry,
			GetClient:   func() llm.Client { return r.client },
			GetProvider: func() *config.ProviderConfig { return r.provider },
		},
		Cwd:         cwd,
		TaskManager: r.taskMgr,
	})

	if len(cfg.MCPServers) > 0 {
		mgr := mcp.NewManager(false)
		result := mgr.ConnectAll(context.Background(), cfg.MCPServers)
		r.mcpMgr = mgr
		for _, connected := range result.Tools {
			r.registry.Register(connected.Tool)
		}
		if len(result.Tools) > 0 {
			mcp.DecideAndApply(r.registry, provider.BaseURL, provider.Protocol)
		}
	}

	mcp.RegisterResourceTools(r.registry, r.mcpMgr)
	r.checker = permissions.NewChecker(
		permissions.NewPathSandbox(cwd, true),
		permissions.NewRuleEngine(cwd),
		permissions.ModeDefault,
	)
	r.teamMgr.SetPermissionChecker(r.checker)
	if at, ok := r.registry.Get("Agent").(*subagent.AgentTool); ok {
		at.ParentChecker = r.checker
	}
	mode := cfg.PermissionMode
	if mode == "" {
		mode = string(permissions.ModeDefault)
	}
	r.checker.SetMode(permissions.PermissionMode(mode))

	if restoring {
		// Recreation after idle eviction: replay the persisted transcript.
		// Long-term memory/instructions were already injected at the front of
		// the conversation, so appending keeps that ordering intact.
		r.conv.AppendMessages(replay)
	}
	return r, nil
}

// SessionID implements Runtime.
func (r *agentRuntime) SessionID() string { return r.sessionID }

// Cwd implements Runtime.
func (r *agentRuntime) Cwd() string { return r.cwd }

// SetPermissionMode applies the configured permission mode.
func (r *agentRuntime) SetPermissionMode(mode permissions.PermissionMode) {
	r.checker.SetMode(mode)
}

// AppendMessages replays transcript messages into the conversation.
func (r *agentRuntime) AppendMessages(messages []conversation.Message) {
	r.conv.AppendMessages(messages)
}

// Run executes one agent turn for the user text and returns the event
// stream, mirroring the reference AgentHandleImpl.run for the A2A path.
func (r *agentRuntime) Run(text string) (<-chan agent.AgentEvent, error) {
	r.mu.Lock()
	if r.disposed {
		r.mu.Unlock()
		return nil, errors.New("agent runtime is disposed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.mu.Unlock()

	out := make(chan agent.AgentEvent, 32)

	commandName, commandArgs, isCommand := commands.Parse(text)
	isGoal := isCommand && commandName == "goal"

	inputOptions := history.InputOptions{Cwd: r.cwd, SessionID: &r.sessionID, Source: "sdk", Text: text}
	if isGoal {
		name := "goal"
		inputOptions.CommandName = &name
	}
	input, err := history.RecordInput(inputOptions)
	if err != nil {
		cancel()
		return nil, err
	}

	if isGoal {
		result := goal.HandleGoalCommand(r.goalManager, commandArgs)
		go func() {
			defer close(out)
			out <- agent.StreamText{Text: result.Message + "\n"}
			if result.Prompt == "" {
				out <- agent.LoopComplete{StopReason: "end_turn"}
				return
			}
			out <- agent.TurnComplete{}
			r.runAgent(ctx, out, result.Prompt, input)
		}()
		return out, nil
	}

	go func() {
		defer close(out)
		r.runAgent(ctx, out, text, input)
	}()
	return out, nil
}

// runAgent saves the user message, announces MCP instructions (replay-aware,
// per run like the reference AgentHandleImpl.run), builds the agent and
// forwards its events to out.
func (r *agentRuntime) runAgent(ctx context.Context, out chan<- agent.AgentEvent, text string, input history.InputEntry) {
	if _, err := session.SaveUserMessage(r.cwd, r.sessionID, input, session.Message{Content: text}); err != nil {
		out <- agent.ErrorEvent{Message: err.Error()}
		return
	}
	r.conv.AddUserMessage(text)

	if r.mcpMgr != nil {
		mcp.SyncMcpInstructions(r.conv, r.mcpAnnounced, r.mcpMgr)
	}

	ag := agent.New(r.client, r.registry, r.provider.Protocol)
	ag.SetPreferences(r.preferences)
	ag.WorkDir = r.cwd
	r.mu.Lock()
	r.currentAgent = ag
	r.mu.Unlock()
	ag.ContextWindow = r.contextWindow
	ag.MaxOutputTokens = config.GetMaxOutputTokens(r.provider)
	ag.InstructionsFn = func() string { return bootstrap.ProjectInstructions(r.cwd, r.trusted) }
	ag.MemoryContentFn = func() string {
		if !r.memoryEnabled {
			return ""
		}
		return r.memoryMgr.BuildSystemReminder()
	}
	ag.SkillSection = skills.BuildSkillSection(r.skillCatalog)
	ag.SkillDeltaFn = func() string {
		section := skills.BuildSkillSection(r.skillCatalog)
		if section != "" && !r.conv.HasReminderContaining(section) {
			return section
		}
		return ""
	}
	ag.FileHistory = r.fileHistory
	ag.FileStateCache = r.fileStateCache
	ag.RecoveryState = r.recoveryState
	ag.SetSessionID(r.sessionID)
	ag.GoalManager = r.goalManager
	ag.Checker = r.checker
	ag.Hooks = r.hookEngine
	ag.TaskManager = r.taskMgr
	ag.ToolNameFilter = teams.CoordinatorToolFilter(r.enableCoordinatorMode)
	ag.CoordinatorActiveFn = teams.CoordinatorActiveFn(r.enableCoordinatorMode)
	ag.NotificationFn = func() ([]string, error) {
		var messages []string
		if r.taskMgr != nil {
			drained, err := r.taskMgr.DrainNotifications()
			if err != nil {
				return nil, err
			}
			for _, n := range drained {
				messages = append(messages, subagent.FormatAgentTaskNotification(n))
			}
		}
		return append(messages, teams.DrainLeadMailbox(r.teamMgr)...), nil
	}
	for name, body := range r.activeSkills {
		ag.ActivateSkill(name, body)
	}
	if r.memoryEnabled {
		// Mirrors the reference onLoopComplete: lazily create the tasks on the
		// first loop completion and skip them once the runtime is disposed.
		ag.OnLoopComplete = func(loopConv *conversation.Manager) {
			r.mu.Lock()
			if r.disposed {
				r.mu.Unlock()
				return
			}
			if r.memoryTasks == nil {
				r.memoryTasks = background.New(r.client, r.cwd, background.Callbacks{
					AppendSystem: func(s string) { r.conv.AddSystemReminder(s) },
				})
			}
			tasks := r.memoryTasks
			r.mu.Unlock()
			tasks.Run(loopConv)
		}
	}

	for event := range ag.Run(ctx, r.conv) {
		out <- event
	}
}

// Abort cancels the active run.
func (r *agentRuntime) Abort() {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Dispose releases the runtime's resources.

func (r *agentRuntime) ActivateSkill(name, body string) {
	r.activeSkills[name] = body
	r.mu.Lock()
	agentRef := r.currentAgent
	r.mu.Unlock()
	if agentRef != nil {
		agentRef.ActivateSkill(name, body)
	}
}

func (r *agentRuntime) SnapshotParentMessages(count int) string {
	return r.conv.SnapshotParentMessages(count)
}

func (r *agentRuntime) RunSubagent(ctx context.Context, prompt string) (string, error) {
	return bootstrap.RunSkillSubagent(ctx, prompt, r.client, r.registry, r.provider, r.cwd, r.checker)
}

func (r *agentRuntime) Dispose() error {
	r.mu.Lock()
	if r.disposed {
		r.mu.Unlock()
		return nil
	}
	r.disposed = true
	if r.cancel != nil {
		r.cancel()
	}
	tasks := r.memoryTasks
	r.memoryTasks = nil
	r.mu.Unlock()
	if tasks != nil {
		tasks.Dispose()
	}
	if r.teamMgr != nil {
		r.teamMgr.CloseAll()
	}
	if r.mcpMgr != nil {
		r.mcpMgr.DisconnectAll()
	}
	if r.registry != nil {
		return r.registry.Dispose()
	}
	return nil
}

// agentHookRunner runs a hook's agent prompt through the LLM client.
func agentHookRunner(client llm.Client) func(prompt string, ctx hooks.HookContext) (string, error) {
	return func(p string, _ hooks.HookContext) (string, error) {
		c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		conv := conversation.NewManager()
		conv.AddUserMessage(p)
		events, errs := client.Stream(c, conv, nil)
		var text string
		for ev := range events {
			if td, ok := ev.(llm.TextDelta); ok {
				text += td.Text
			}
		}
		select {
		case err := <-errs:
			if err != nil {
				return "", err
			}
		default:
		}
		return text, nil
	}
}
