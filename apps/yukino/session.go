// Package yukino provides a headless agent session facade centralizing the
// runtime lifecycle (agent loop, tools, permissions, tasks, teams, MCP,
// workflow) so transports such as RPC can drive it without duplicating wiring.
// It mirrors the role of packages/yukino/src/sdk/agent-session.ts.
package yukino

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/goal"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	"github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

var (
	ErrSessionBusy     = errors.New("Session is busy; select steer or followUp delivery explicitly")
	ErrSessionDisposed = errors.New("Session is disposed")
)

// InteractionFunc routes a host interaction (permission, ask_user, plan,
// mcp_oauth) to the transport. It matches rpc.Server.RequestInteraction.
type InteractionFunc func(ctx context.Context, kind string, payload any, validate func(any) (any, error)) (any, error)

type TrustFunc func(ctx context.Context, sessionID string, request project.ProjectTrustRequest) (project.TrustDecision, error)

type AgentSessionOptions struct {
	Cwd            string
	SessionID      string
	NoPersist      bool
	InputSource    string
	ConfigPath     string
	Config         *config.AppConfig
	Provider       *config.ProviderConfig
	Client         llm.Client
	Model          string
	Thinking       string
	SystemPrompt   string
	HookConfigs    []config.HookConfig
	PermissionMode string
	Tools          map[string]bool
	// CustomTools are borrowed for the session. Their names join the tool allowlist.
	CustomTools        []tools.Tool
	ExcludeTools       map[string]bool
	Signal             context.Context
	Interact           InteractionFunc
	OnTrustRequest     TrustFunc
	TrustProject       bool
	NoProjectResources bool
}

type AgentSession struct {
	modelRuntime
	lastState      *session.RuntimeState
	explicitTools  bool
	mu             sync.Mutex
	preferences    config.RuntimePreferences
	overrides      config.PreferencesPatch
	global         config.AppConfig
	authorized     *project.AuthorizedProject
	disabled       bool
	systemPrompt   string
	trusted        bool
	sources        []project.ProjectSource
	bindings       []clientBinding
	allowCodeMode  bool
	toolAllowed    func(string) bool
	servers        []config.MCPServerConfig
	engine         *hooks.Engine
	todos          *todo.TaskList
	transfers      *rpc.Transfers
	codeCalls      []string
	retry          agent.RetryEvent
	cwd            string
	sessionID      string
	persist        bool
	inputSource    string
	configPath     string
	cfg            *config.AppConfig
	conv           *conversation.Manager
	registry       *tools.Registry
	checker        *permissions.Checker
	taskMgr        *subagent.TaskManager
	teamMgr        *teams.TeamManager
	mcpMgr         *mcp.Manager
	goalManager    *goal.GoalManager
	interact       InteractionFunc
	onTrustRequest TrustFunc
	signal         context.Context

	unsubscribeTasks func()
	listenersMu      sync.Mutex
	listeners        []*subscription
	runID            string
	sequence         atomic.Int64
	busy             atomic.Bool
	disposed         atomic.Bool
	runCancel        context.CancelFunc
	prompting        bool
	closing          bool
	inputSizes       map[string]int
	inputBytes       int
	runContext       context.Context
	activeAgent      *agent.Agent
	catalog          *skills.Catalog

	handlersOnce sync.Once
	handlers     map[string]rpc.Handler
}

func NewAgentSession(opts AgentSessionOptions) (*AgentSession, error) {
	if opts.Signal == nil {
		opts.Signal = context.Background()
	}
	if err := opts.Signal.Err(); err != nil {
		return nil, err
	}
	if opts.InputSource == "" {
		opts.InputSource = "sdk"
	}
	cwd, err := utils.CanonicalPath(opts.Cwd, 0)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(cwd)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("Session cwd must be a directory")
	}
	opts.Cwd = cwd
	if opts.Config == nil && opts.ConfigPath == "" && (opts.Provider != nil || opts.Client != nil) {
		p := config.ProviderConfig{Name: "custom", Model: "custom", Protocol: "anthropic"}
		if opts.Provider != nil {
			p = opts.Provider.Clone()
		} else if protocol := clientProtocol(opts.Client); protocol != "" {
			p.Protocol = protocol
		}
		opts.Config = &config.AppConfig{Providers: []config.ProviderConfig{p}}
	}
	if opts.Config == nil {
		if opts.ConfigPath == "" {
			opts.ConfigPath = config.GlobalConfigPath()
		}
		cfg, err := config.LoadConfig(opts.ConfigPath, config.LoadOptions{AllowEmptyProviders: true})
		if err != nil {
			return nil, err
		}
		opts.Config = cfg
	}
	global := *opts.Config
	if opts.HookConfigs != nil {
		global.Hooks = opts.HookConfigs
	}
	if global.RuntimePreferences == (config.RuntimePreferences{}) {
		global.RuntimePreferences = config.DefaultRuntimePreferences()
	}
	sessionID := opts.SessionID
	if sessionID == "" {
		sessionID = session.NewID()
	}
	resolved, err := resolveProject(opts.Signal, sessionID, opts.Cwd, &global, project.ResolveOptions{Trust: bootstrap.InvocationTrust(opts.TrustProject), Disabled: opts.NoProjectResources}, opts.OnTrustRequest)
	if err != nil {
		return nil, err
	}
	defer resolved.Project.Dispose()
	catalog, err := bootstrap.LoadSkillCatalog(resolved)
	if err != nil {
		return nil, err
	}
	opts.Config = resolved.Project.ConfigSnapshot()
	var state *session.RuntimeState
	conv := conversation.NewManager()
	if opts.SessionID != "" && !opts.NoPersist {
		saved, err := session.LoadSession(opts.Cwd, sessionID)
		if err != nil {
			return nil, err
		}
		if saved == nil {
			return nil, fmt.Errorf("session does not exist: %s", sessionID)
		}
		state = session.LatestRuntimeState(saved)
		replay, err := session.RebuildFromSession(saved, false)
		if err != nil {
			return nil, err
		}
		conv.AppendMessages(replay)
	}
	explicit := opts.Provider != nil || opts.Client != nil || opts.Model != "" || opts.Thinking != ""
	if !explicit && state != nil {
		opts.Provider, err = bootstrap.ResolveSessionProvider(state, opts.Config.Providers, nil)
		if err != nil {
			return nil, err
		}
	}
	if opts.Provider == nil && len(opts.Config.Providers) > 0 {
		opts.Provider = config.ResolveDefaultProvider(opts.Config.Providers, opts.Config.DefaultProvider)
	}
	if opts.Provider == nil {
		return nil, errors.New("yukino: supply a client or provider")
	}
	provider := opts.Provider.Clone()
	if opts.Model != "" {
		provider = provider.WithModel(opts.Model)
	}
	if opts.Thinking != "" {
		provider.Thinking = opts.Thinking
	}
	model, err := prepareModel(provider, opts.Client, opts.Cwd, opts.SystemPrompt)
	if err != nil {
		return nil, err
	}
	model.configureClient()
	s := &AgentSession{
		cwd: opts.Cwd, sessionID: sessionID, persist: !opts.NoPersist, inputSource: opts.InputSource,
		configPath: opts.ConfigPath, cfg: opts.Config, modelRuntime: model, conv: conv,
		interact: opts.Interact, signal: opts.Signal, onTrustRequest: opts.OnTrustRequest,
	}
	s.systemPrompt = opts.SystemPrompt
	policy := tools.ToolPolicy{Allow: opts.Tools, Exclude: opts.ExcludeTools}.Clone()
	if opts.CustomTools != nil {
		if policy.Allow == nil {
			policy.Allow = make(map[string]bool)
		}
		for _, tool := range opts.CustomTools {
			policy.Allow[tool.Name()] = true
		}
	}
	s.explicitTools = policy.Explicit()
	s.lastState = state
	s.global, s.disabled = global, opts.NoProjectResources
	s.rememberProvider(s.provider, opts.Client)
	s.catalog = catalog
	s.setProject(resolved)
	s.preferences = opts.Config.RuntimePreferences
	s.allowCodeMode = policy.Allows(code_mode.Name)
	s.transfers = rpc.NewTransfers(s, s.signal)
	s.taskMgr = subagent.NewTaskManager()
	if !opts.NoPersist {
		if err := s.taskMgr.UseSession(sessionID); err != nil {
			return nil, err
		}
	}
	var store *todo.Store
	if !opts.NoPersist {
		store, err = todo.NewStore(sessionID)
		if err != nil {
			return nil, err
		}
	}
	todoList, err := todo.NewTaskList(store)
	if err != nil {
		return nil, err
	}
	s.todos = todoList
	s.goalManager = s.newGoalManager(sessionID)
	s.teamMgr = teams.NewTeamManager(opts.Cwd)
	s.teamMgr.SetCoordinatorMode(opts.Config.EnableCoordinatorMode)
	if !opts.NoPersist && s.trusted {
		s.teamMgr.RestoreFromDisk()
	}

	toolsOpts := bootstrap.ToolRegistryOptions{
		CodeMode: s.preferences.CodeMode, InteractionMode: "non-interactive",
		TeamMgr: s.teamMgr, WorkDir: opts.Cwd,
		GoalManager: func() *goal.GoalManager { return s.goalManager },
	}
	defaultTools := bootstrap.CreateToolRegistry(todoList, toolsOpts)
	s.registry = defaultTools.Registry
	mode := opts.PermissionMode
	if mode == "" {
		mode = string(opts.Config.PermissionMode)
	}
	s.checker = permissions.NewChecker(permissions.NewPathSandbox(opts.Cwd, true), permissions.NewRuleEngine(opts.Cwd), permissions.PermissionMode(mode))
	bootstrap.ConfigureBashShell(s.registry, opts.Config)
	bootstrap.ConfigureBashSandbox(s.registry, opts.Cwd, opts.Config.Sandbox, s.checker)
	s.teamMgr.SetPermissionChecker(s.checker)
	tools.AttachBackgroundTaskManager(s.registry, s.taskMgr)
	s.registry.Register(&teams.TeamCreateTool{TeamMgr: s.teamMgr})
	s.registry.Register(&teams.TeamDeleteTool{TeamMgr: s.teamMgr})
	s.registry.Register(&teams.TeamListTool{TeamMgr: s.teamMgr})
	s.registry.Register(&teams.SendMessageTool{TeamMgr: s.teamMgr, SenderName: "leader"})
	s.registry.Register(&teams.TaskStopTool{TeamMgr: s.teamMgr, TaskManager: s.taskMgr})
	s.registry.Register(&tools.SyntheticOutputTool{})
	loader := subagent.NewAgentLoader()
	loader.LoadAll()
	s.registry.Register(&subagent.AgentTool{
		NoPersist: opts.NoPersist,
		Client:    s.client, Provider: s.provider, Registry: s.registry, Protocol: s.provider.Protocol,
		TaskMgr: s.taskMgr, Loader: loader, Conversation: conv, TeamMgr: s.teamMgr,
	})
	s.toolAllowed = policy.Allows
	s.configureWorkflow()
	s.mcpMgr = mcp.NewManager(false)
	mcp.RegisterResourceTools(s.registry, s.mcpMgr)
	s.connectServers(opts.Signal, opts.Config)
	for _, tool := range opts.CustomTools {
		s.registry.RegisterBorrowed(tool)
	}
	s.registry.SetPolicy(policy)
	if len(opts.Config.Hooks) > 0 && hooks.Validate(opts.Config.Hooks) == nil {
		s.engine = hooks.NewEngine(opts.Config.Hooks)
	}
	s.bindSkills()
	if state != nil {
		s.registry.RestoreDeclarations(state, s.toolSources(), s.explicitTools)
	}
	s.activeAgent = s.buildAgent()
	s.unsubscribeTasks = s.taskMgr.Subscribe(s.publishTasks)
	if err := s.saveRuntimeState(); err != nil {
		s.Dispose()
		return nil, err
	}
	return s, nil
}
func (s *AgentSession) newGoalManager(id string) *goal.GoalManager {
	if !s.persist {
		id = ""
	}
	return goal.NewGoalManager(s.cwd, id)
}

func (s *AgentSession) SessionID() string { s.mu.Lock(); defer s.mu.Unlock(); return s.sessionID }
func (s *AgentSession) Cwd() string       { return s.cwd }
func (s *AgentSession) IsDisposed() bool  { return s.disposed.Load() }
func (s *AgentSession) IsBusy() bool      { return s.busy.Load() }

func (s *AgentSession) bindSkills() {
	bootstrap.BindSkills(s.registry, s.cwd, s.conv, s.catalog, s.trusted, s.toolAllowed, func() (*agent.Agent, *config.ProviderConfig) {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.activeAgent, s.provider
	})
}

func (s *AgentSession) buildAgent() *agent.Agent {
	ag := agent.New(s.client, s.registry, s.provider.Protocol)
	ag.SetPreferences(s.preferences)
	ag.Hooks = s.engine
	ag.ContextWindow = config.GetContextWindow(s.provider)
	ag.MaxOutputTokens = config.GetMaxOutputTokens(s.provider)
	ag.Instructions = bootstrap.ProjectInstructions(s.cwd, s.trusted)
	ag.WorkDir = s.cwd
	if s.persist {
		ag.SetSessionID(s.sessionID)
	}
	ag.TaskManager = s.taskMgr
	ag.GoalManager = s.goalManager
	ag.Checker = s.checker
	ag.OnPermissionRequest = s.handlePermission
	if s.registry.Get("LoadSkill") != nil {
		ag.SkillSection = skills.BuildSkillSection(s.catalog)
	}
	ag.NotificationFn = func() ([]string, error) {
		messages := teams.DrainLeadMailbox(s.teamMgr)
		drained, err := s.taskMgr.DrainNotifications()
		if err != nil {
			return nil, err
		}
		for _, task := range drained {
			messages = append(messages, subagent.FormatAgentTaskNotification(task))
		}
		return messages, nil
	}
	ag.ToolNameFilter = s.teamMgr.CoordinatorToolFilter(nil)
	ag.CoordinatorActiveFn = s.teamMgr.CoordinatorActive
	if at, ok := s.registry.Get("Agent").(*subagent.AgentTool); ok {
		at.ParentChecker = ag.Checker
	}
	ag.EnableCacheWarming(s.provider, s.clientPrompt)
	return ag
}
func (s *AgentSession) agent() *agent.Agent { s.mu.Lock(); defer s.mu.Unlock(); return s.activeAgent }
func (s *AgentSession) resetAgent() {
	s.activeAgent.Cache.Dispose()
	s.activeAgent = s.buildAgent()
}

func (s *AgentSession) beginRun(ctx context.Context, promptBytes int) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.IsDisposed() {
		return nil, nil, ErrSessionDisposed
	}
	if s.IsBusy() {
		return nil, nil, ErrSessionBusy
	}
	ctx, cancel := context.WithCancel(ctx)
	s.runContext = ctx
	s.runCancel = cancel
	s.prompting = promptBytes > 0
	if s.prompting {
		s.inputSizes = map[string]int{"": promptBytes}
		s.inputBytes = promptBytes
	}
	s.busy.Store(true)
	return ctx, func() {
		cancel()
		s.mu.Lock()
		s.runCancel = nil
		s.runContext = nil
		s.runID = ""
		s.prompting = false
		s.inputSizes = nil
		s.inputBytes = 0
		s.retry = agent.RetryEvent{}
		s.busy.Store(false)
		s.codeCalls = nil
		s.mu.Unlock()
	}, nil
}

type PromptInput struct {
	Text        string           `json:"text"`
	Attachments []map[string]any `json:"attachments,omitempty"`
}

type PromptResult struct {
	Status     string                 `json:"status"`
	StopReason string                 `json:"stopReason"`
	Text       string                 `json:"text"`
	Messages   []conversation.Message `json:"messages"`
	Usage      llm.UsageStatus        `json:"usage"`
	RunID      string                 `json:"runId"`
	SessionID  string                 `json:"sessionId"`
}

const (
	maxQueueEntries = 128
	maxQueueBytes   = 8 << 20
)

func inputSize(text string, attachments []map[string]any) (int, error) {
	if len(text) > maxQueueBytes || strings.TrimSpace(text) == "" && len(attachments) == 0 {
		return 0, errors.New("invalid prompt input")
	}
	data, err := json.Marshal(PromptInput{Text: text, Attachments: attachments})
	if err != nil || len(data) > maxQueueBytes {
		return 0, errors.New("invalid or oversized prompt input")
	}
	return len(data), nil
}

func (s *AgentSession) Prompt(ctx context.Context, prompt PromptInput) (*PromptResult, error) {
	attachments, err := normalizeAttachments(prompt.Attachments)
	if err != nil {
		return nil, err
	}
	return s.prompt(ctx, prompt.Text, attachments)
}

func (s *AgentSession) prompt(ctx context.Context, text string, attachments []map[string]any) (*PromptResult, error) {
	size, err := inputSize(text, attachments)
	if err != nil {
		return nil, err
	}
	runCtx, end, err := s.beginRun(ctx, size)
	if err != nil {
		return nil, err
	}
	defer end()
	ag := s.agent()
	message := agent.SteeringMessage{Text: text, Attachments: attachments}.Message()
	if s.persist {
		if err := s.saveRuntimeState(); err != nil {
			return nil, err
		}
		input, err := history.RecordInput(history.InputOptions{Cwd: s.cwd, SessionID: &s.sessionID, Source: s.inputSource, Text: text})
		if err != nil {
			return nil, err
		}
		message.UserInput = &conversation.UserInput{ID: input.ID, Timestamp: input.Timestamp}
		if _, err := session.SavePrompt(s.conv, s.cwd, s.sessionID, input, session.FromConversation(message)); err != nil {
			return nil, err
		}
	} else {
		message.UserInput = &conversation.UserInput{ID: uuid.NewString(), Timestamp: time.Now().UnixMilli()}
	}
	s.conv.AppendMessages([]conversation.Message{message})
	runID := llm.NewRunID()
	s.mu.Lock()
	s.runID = runID
	s.mu.Unlock()
	input := map[string]any{"text": text}
	if len(attachments) > 0 {
		input["attachments"] = attachments
	}
	s.publish("run_started", map[string]any{"input": input})
	var usage llm.UsageStatus
	stopReason := "end_turn"
	var output strings.Builder
	var runErr error
	for ev := range ag.Run(runCtx, s.conv) {
		switch e := ev.(type) {
		case agent.StreamText:
			output.WriteString(e.Text)
			s.publish("stream_text", map[string]any{"text": e.Text})
		case agent.ThinkingText:
			s.publish("thinking_text", map[string]any{"text": e.Text})
		case agent.ThinkingComplete:
			s.publish("thinking_complete", map[string]any{"thinking": e.Thinking, "signature": e.Signature})
		case agent.CompactEvent:
			s.publish("compact", e.Payload())
		case agent.RetryEvent:
			s.mu.Lock()
			s.retry = e
			s.mu.Unlock()
			s.publish("retry", retryPayload(e))
		case agent.SteeringDelivered:
			s.queueChanged()
			s.publish("steering_delivered", map[string]any{"text": e.Text, "inputId": e.InputID})
		case agent.FollowUpDelivered:
			s.queueChanged()
		case agent.ToolUseEvent:
			if e.ToolName == code_mode.Name {
				s.mu.Lock()
				s.codeCalls = append(s.codeCalls, e.ToolID)
				s.mu.Unlock()
			}
			s.publish("tool_use", map[string]any{"toolName": e.ToolName, "toolId": e.ToolID, "args": e.Args})
		case agent.ToolResultEvent:
			if e.ToolName == code_mode.Name {
				s.mu.Lock()
				s.codeCalls = slices.DeleteFunc(s.codeCalls, func(id string) bool { return id == e.ToolID })
				s.mu.Unlock()
			}
			s.publish("tool_result", e.Payload())
		case agent.PermissionRequestEvent:
			e.ResponseCh <- s.handlePermission(e.Context, e)
		case agent.AskUserQuestionEvent:
			s.handleAsk(runCtx, e)
		case agent.UsageEvent:
			usage.InputTokens += e.InputTokens
			usage.OutputTokens += e.OutputTokens
			usage.CacheReadInputTokens += e.CacheReadTokens
			usage.CacheCreationInputTokens += e.CacheCreationTokens
			s.publish("usage", e.Payload())
		case agent.TurnComplete:
			s.publish("turn_complete", map[string]any{})
		case agent.ErrorEvent:
			runErr = errors.New(e.Message)
			s.publish("error", map[string]any{"error": e.Message})
		case agent.LoopComplete:
			stopReason = e.StopReason
			s.publish("loop_complete", map[string]any{"stopReason": e.StopReason})
		}
	}
	status := "completed"
	if runCtx.Err() != nil {
		stopReason = "interrupted"
	}
	if stopReason == "interrupted" || stopReason == "retry_aborted" {
		status = "aborted"
	} else if runErr != nil {
		status = "failed"
		stopReason = "error"
	}
	if s.persist && status == "completed" {
		if err := s.saveRuntimeState(); err != nil {
			return nil, err
		}
	}
	messages, err := s.conv.SessionSnapshot()
	if err != nil {
		return nil, err
	}
	answer := output.String()
	first := slices.IndexFunc(messages, func(m conversation.Message) bool { return m.UserInput != nil && m.UserInput.ID == message.UserInput.ID })
	if first >= 0 {
		for i := len(messages) - 1; i >= first; i-- {
			m := &messages[i]
			if m.Role == "assistant" && len(m.ToolUses) == 0 {
				if m.ContentBlocks == nil {
					answer = m.Content
				}
				break
			}
		}
	}
	result := &PromptResult{
		Status: status, Text: answer, StopReason: stopReason, Usage: usage,
		Messages: messages, RunID: runID, SessionID: s.sessionID,
	}
	s.publish("run_settled", map[string]any{
		"status": status, "text": answer, "stopReason": stopReason, "usage": usage,
		"messages": messages, "runId": runID, "sessionId": result.SessionID,
	})
	return result, runErr
}

func (s *AgentSession) handlePermission(ctx context.Context, e agent.PermissionRequestEvent) agent.PermissionReply {
	reply := agent.PermissionReply{Response: agent.PermDeny}
	if ctx.Err() != nil {
		return reply
	}
	if s.interact != nil {
		payload := map[string]any{"toolName": e.ToolName, "args": e.Args, "reason": e.Decision.Reason, "toolCallId": e.ToolID}
		validate := func(v any) (any, error) {
			str, ok := v.(string)
			if !ok || (str != "allow" && str != "deny" && str != "allowAlways") {
				return nil, errors.New("invalid permission response")
			}
			return str, nil
		}
		if resp, err := s.interact(ctx, "permission", payload, validate); err == nil {
			switch resp {
			case "allow":
				reply.Response = agent.PermAllow
			case "allowAlways":
				reply.Response = agent.PermAllowAlways
			}
		}
	}
	return reply
}

func (s *AgentSession) handleAsk(ctx context.Context, e agent.AskUserQuestionEvent) {
	var answers map[string]string
	if s.interact != nil {
		validate := func(v any) (any, error) {
			m, ok := v.(map[string]any)
			if !ok {
				return nil, errors.New("invalid ask response")
			}
			out := map[string]string{}
			for k, val := range m {
				str, ok := val.(string)
				if !ok {
					return nil, errors.New("invalid ask response")
				}
				out[k] = str
			}
			return out, nil
		}
		if resp, err := s.interact(ctx, "ask_user", map[string]any{"questions": e.Questions}, validate); err == nil {
			answers, _ = resp.(map[string]string)
		}
	}
	select {
	case e.ResponseCh <- answers:
	case <-ctx.Done():
	}
}

// BeginShutdown prevents pending RPC handlers from starting work after cancellation.
func (s *AgentSession) BeginShutdown() {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	_ = s.Abort()
}

func (s *AgentSession) Abort() error {
	s.mu.Lock()
	cancel := s.runCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (s *AgentSession) Dispose() error {
	if !s.disposed.CompareAndSwap(false, true) {
		return nil
	}
	code_mode.Shutdown(s.registry)
	s.Abort()
	if s.unsubscribeTasks != nil {
		s.unsubscribeTasks()
	}
	s.mu.Lock()
	s.bindings = nil
	s.mu.Unlock()
	s.transfers.Dispose()
	s.agent().Cache.Dispose()
	var errs []error
	if err := s.taskMgr.StopAll(context.Background()); err != nil {
		errs = append(errs, err)
	}
	if s.teamMgr != nil {
		s.teamMgr.CloseAll()
	}
	if s.registry != nil {
		if err := s.registry.Dispose(); err != nil {
			errs = append(errs, err)
		}
	}
	if s.mcpMgr != nil {
		s.mcpMgr.DisconnectAll()
	}
	s.publish("disposed", map[string]any{})
	return errors.Join(errs...)
}

func (s *AgentSession) Revision() int {
	revision, err := session.CurrentRevision(s.cwd, s.SessionID())
	if err != nil {
		return 0
	}
	return revision
}

func (s *AgentSession) ExportStream(opts rpc.ExportOptions, ctx context.Context) (io.ReadCloser, error) {
	m, err := session.Open(s.cwd, s.SessionID())
	if err != nil {
		return nil, err
	}
	data, err := m.Export(session.ExportOptions{Scope: opts.Scope, Format: opts.Format, Redact: opts.Redact})
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *AgentSession) ImportStream(r io.Reader, cwd string, ctx context.Context) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, end, err := s.beginRun(ctx, 0)
	if err != nil {
		return err
	}
	defer end()
	_, err = s.importSession(cwd, string(data))
	return err
}
