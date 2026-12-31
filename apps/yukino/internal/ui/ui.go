package ui

import (
	"context"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/file_history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/goal"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory_background"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/sandbox"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	"github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/vscode"
)

type appState int

const (
	stateProviderSelect appState = iota
	stateChat
)

type Model struct {
	lastState     *session.RuntimeState
	Invocation    bootstrap.Invocation
	ProjectSwitch *session.PreparedRestoration
	ProjectResources
	settingOverrides                       map[string]*config.PreferencesPatch
	systemPrompt                           string
	preferences                            config.RuntimePreferences
	settings                               *settingsDialog
	settingSources                         map[string]string
	detectedTheme                          ThemeMode
	interactionStats                       bootstrap.InteractionSummary
	agentStartedAt, toolBatchStartedAt     time.Time
	activeToolIDs                          map[string]bool
	StartupResume                          any
	userBash                               *userBashRun
	userBashTool                           *toolBlockInfo
	userBashOutputCh                       chan userBashOutputMsg
	memoryLoopCh                           chan memoryLoopMsg
	memorySystemCh                         chan memorySystemMsg
	pendingBashRecords                     []session.Message
	lifeCtx                                context.Context
	lifeCancel                             context.CancelFunc
	hostPermissionCh                       chan agent.PermissionRequestEvent
	permissionQueue                        []agent.PermissionRequestEvent
	permissionCurrent                      *agent.PermissionRequestEvent
	askQueue                               []tools.AskUserRequest
	thinkingDialog                         bool
	thinkingFocus                          string
	agentsDialog                           bool
	agentsCursor                           int
	agentDetailID                          string
	workflowsDialog                        bool
	workflowRunCursor, workflowAgentCursor int
	workflowConfirm                        *workflowConfirm
	workflowError                          string
	workflowResuming                       bool
	workflowClients                        *workflowClients
	latestVersion                          string
	updateDismissed                        bool
	todoTeams                              []*teams.Team
	todoBoardGeneration                    int
	todoCompletionKey                      string
	todoCompletionAt                       time.Time
	providers                              []config.ProviderConfig
	selectedProvider                       *config.ProviderConfig
	defaultProvider                        int
	client                                 llm.Client
	registry                               *tools.Registry
	ag                                     *agent.Agent
	steeringAgent                          *agent.Agent
	subagentCommand                        bool
	exitPlanSucceeded                      bool
	commandBusy                            bool
	mcpCommandCtx                          context.Context
	cancelMCPCommand                       context.CancelFunc

	state         appState
	streaming     bool
	startingAgent bool
	settlingCh    <-chan agent.AgentEvent
	settleWaiting bool

	editor inputEditor
	width  int
	height int
	ready  bool

	providerCursor int

	conversation *conversation.Manager

	chatMessages []chatMessage
	toolBlocks   []toolBlockInfo
	// turnSummaryOrder/turnSummary mirror the reference turnToolCalls: tool ids
	// in tool_use arrival order (orphan tool_results append on arrival), with
	// the finalized summary entry per id once the result lands. The live
	// viewport (toolBlocks) never shows orphans, but committed turn_summary
	// cards include them, exactly like the reference.
	turnSummaryOrder                   []string
	turnSummary                        map[string]toolBlockInfo
	streamBuf                          streamText
	thinkingBuf                        streamText
	thinkingTextStart                  time.Time
	thinkingDuration                   float64
	outputGeneration                   int
	flushScheduled                     bool
	totalCacheRead, totalCacheCreation int
	subagents                          map[string]*subagentProgress
	agentCh                            <-chan agent.AgentEvent
	cancelStream                       context.CancelFunc

	totalInput  int
	totalOutput int

	permDialog   bool
	permToolName string
	permRespCh   chan<- agent.PermissionReply
	permCursor   int

	cmdRegistry   *commands.Registry
	slashMenuOpen bool
	slashMatches  []*commands.Command
	slashCursor   int

	committedUpTo int

	atMenuOpen           bool
	atMatches            []string
	atCursor             int
	atPrefix             string
	dropdownDismissed    bool
	recentCommandCount   int
	fileCache            []string
	fileCacheCwd         string
	fileCacheTime        time.Time
	fileFactsVersion     int
	fileCacheVersion     int
	pasteError           string
	pastingImage         bool
	pasteGeneration      int
	ctrlCDeadline        time.Time
	ctrlCGeneration      int
	toolsExpanded        bool
	pendingMessages      []queuedMessage
	steeringPending      []history.InputEntry
	queuePaused          bool
	retryStatus          string
	activityError        string
	initializationFailed bool
	compacting           bool
	providerSwitching    bool

	spinner spinner.Model

	instructionsContent string
	memoryContent       string

	mcpConfigs         []config.MCPServerConfig
	mcpMgr             *mcp.Manager
	mcpConnecting      bool
	mcpAnnounced       map[string]bool
	mcpServerInfo      string
	pendingMCPCommands []string
	hookConfigs        []config.HookConfig

	historyEntries []string
	historyIndex   int
	historyDraft   *inputSnapshot

	sessionID  string
	goalBinder *goalBinder

	ideMentionCh chan vscode.IdeAtMention
	ideConn      *vscode.IdeConnection
	ideCancel    context.CancelFunc
	fileHistory  *file_history.History
	defaultTools tools.DefaultTools

	planApprovalDialog  bool
	planApprovalCursor  int
	planEditingFeedback bool
	planApprovalEditor  inputEditor
	// selectorScrolls holds the per-dialog ContentViewport scroll position
	// (reference: ContentViewport useState, remounted with each dialog).
	selectorScrolls map[string]int
	// streamMarkdownCache mirrors the StreamingText useRef cache: the rendered
	// prefix of the streaming tail is reused across frames.
	streamMarkdownCache  *streamingPanel
	planFeedbackRequired bool

	rewindDialog       bool
	rewindSnapshots    []file_history.Snapshot
	rewindCursor       int
	rewindPhase        int
	rewindOptionCursor int

	askUserCh             chan tools.AskUserRequest
	subAgentProgressCh    chan subagent.SubAgentProgress
	askUserDialog         bool
	askUserQuestions      []tools.Question
	askUserCursors        []int
	askUserSelected       []map[int]bool
	askUserOther          []string
	askUserOtherMode      []bool
	askUserSelectionOrder [][]int
	askUserTextEditor     inputEditor
	askUserQIdx           int
	askUserRespCh         chan tools.QuestionResponse
	askUserAnswered       map[int]string
	askInvalid            map[int]bool
	askUserOnSubmit       bool
	askUserSubmitIdx      int
	skillCatalog          *skills.Catalog
	announcedSkills       map[string]bool
	taskMgr               *subagent.TaskManager
	todoList              *todo.TaskList
	memoryMgr             *memory.Manager
	memoryTasks           *memory_background.Tasks
	memoryGeneration      int
	teamMgr               *teams.TeamManager

	// sandboxEnabled/sandboxAutoAllow are the mutable sandbox mode, initialized
	// from sandboxCfg and changed by /sandbox; configureBashSandbox applies them
	// at each run start (the reference's sandboxEnabled/sandboxAutoAllow state).
	sandboxEnabled        bool
	sandboxAutoAllow      bool
	sandboxCfg            *config.SandboxYamlConfig
	sandboxRuntime        *sandbox.Runtime
	EnableCoordinatorMode bool
	// permissionMode is the startup mode from config.yaml (`permission_mode:`);
	// plan is not a valid startup mode and falls back to default.
	permissionMode permissions.PermissionMode
	// memoryEnabled mirrors config.yaml `enable_memory:`; it gates the whole
	// auto-memory pipeline (injection, recall, extraction, consolidation).
	memoryEnabled bool

	modelDialog              bool
	modelDiscoveryCancel     context.CancelFunc
	modelDiscoveryGeneration int
	modelState               modelPickerState
	modelQuery               string
	// modelFocusedID tracks focus by model id (the entry identity), matching
	// the reference focusedId; modelFocusOther marks the free-text row.
	modelFocusedID  string
	modelFocusOther bool

	modelCustomMode bool
	modelEditor     inputEditor

	loginDialog      bool
	loginInitial     *config.ProviderConfig
	loginForm        providerLoginForm
	loginCursor      int
	loginFieldCursor int
	loginFieldErrors map[string]string
	loginFormError   string
	loginSubmitting  bool
	// loginModelEdited blocks the discovery auto-fill once the user typed in
	// the model field.
	loginModelEdited     bool
	loginDiscovery       loginDiscoveryState
	loginDiscoveryGen    int
	loginDiscoveryCancel context.CancelFunc
	loginCompletedConn   *loginConnection

	providerDialog   bool
	providerQuery    string
	providerFocusURL string
	providerFocusSet bool

	resume *sessionPicker

	treeDialog     bool
	treeNavigating bool
	treeQuery      string
	treeSummary    *string
	treeFocusedID  string
	treeOptions    session.TreeOptions
	treeSessionID  string
	treeNodes      []*session.TreeNode
	treeVisible    []session.TreeRow
	treeTotal      int
	treeLeafID     string
}

func (m Model) dialogAvailableRows() int {
	_, _, rows := m.terminalBudgets()
	return rows
}

func initialPermissionMode(mode string) permissions.PermissionMode {
	switch permissions.PermissionMode(mode) {
	case permissions.ModeDefault, permissions.ModeAcceptEdits, permissions.ModeBypass, permissions.ModePlan:
		return permissions.PermissionMode(mode)
	}
	return permissions.ModeDefault
}

func New(providers []config.ProviderConfig, mcpConfigs []config.MCPServerConfig, hookConfigs []config.HookConfig, sandboxCfg *config.SandboxYamlConfig, defaultProvider int, permissionMode string, memoryEnabled bool) Model {
	ta := newInputEditor()

	sp := spinner.New()
	sp.Spinner = spinner.Spinner{
		Frames: SpinnerFrames,
		FPS:    80 * time.Millisecond,
	}
	sp.Style = lipgloss.NewStyle().Foreground(accentColor)

	askCh := make(chan tools.AskUserRequest, 1)
	subProgressCh := make(chan subagent.SubAgentProgress, 32)
	// The core tool set comes from the shared bootstrap constructor, exactly
	// like the reference app's mount-time createToolRegistry; the TeamManager
	// exists from mount so TeamTodoWrite can be part of that set.
	binder := &goalBinder{}
	initialTodos, _ := todo.NewTaskList(nil)
	wd, _ := os.Getwd()
	teamMgr := teams.NewTeamManager(wd)
	dt := bootstrap.CreateToolRegistry(initialTodos, bootstrap.ToolRegistryOptions{
		InteractionMode: "interactive",
		TeamMgr:         teamMgr,
		GoalManager:     func() *goal.GoalManager { return binder.get() },
	})
	reg := dt.Registry

	sCfg := sandboxCfg

	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	m := Model{
		preferences:      config.DefaultRuntimePreferences(),
		interactionStats: bootstrap.InteractionSummary{StartedAt: float64(time.Now().UnixMilli())},
		sessionID:        session.NewID(),
		loginForm:        newProviderLoginForm(nil),
		lifeCtx:          lifeCtx, lifeCancel: lifeCancel, hostPermissionCh: make(chan agent.PermissionRequestEvent, 32), userBashOutputCh: make(chan userBashOutputMsg, 16),
		memoryLoopCh:       make(chan memoryLoopMsg, 4),
		memorySystemCh:     make(chan memorySystemMsg, 64),
		providers:          providers,
		todoList:           initialTodos,
		teamMgr:            teamMgr,
		mcpConfigs:         mcpConfigs,
		mcpAnnounced:       map[string]bool{},
		announcedSkills:    map[string]bool{},
		sandboxRuntime:     &sandbox.Runtime{},
		hookConfigs:        hookConfigs,
		sandboxCfg:         sCfg,
		sandboxEnabled:     sCfg.SandboxEnabled(),
		sandboxAutoAllow:   sCfg.SandboxAutoAllow(),
		state:              stateProviderSelect,
		defaultProvider:    defaultProvider,
		providerCursor:     defaultProvider,
		permissionMode:     initialPermissionMode(permissionMode),
		memoryEnabled:      memoryEnabled,
		editor:             ta,
		conversation:       conversation.NewManager(),
		registry:           reg,
		defaultTools:       dt,
		cmdRegistry:        newUICommandRegistry(),
		spinner:            sp,
		askUserCh:          askCh,
		subAgentProgressCh: subProgressCh,
		goalBinder:         binder,
		ideMentionCh:       make(chan vscode.IdeAtMention, 16),
		selectorScrolls:    map[string]int{},
	}
	if m.providerCursor < 0 || m.providerCursor >= len(providers) {
		m.providerCursor = 0
	}

	if len(providers) > 0 {
		m.state = stateChat
		// The transcript header renders on the first WindowSizeMsg, before the
		// init command lands, so the remembered provider must be resolved here
		// (the reference initializes selectedProvider in useState).
		m.selectedProvider = config.ResolveDefaultProvider(providers, defaultProvider)
	}

	return m
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.connectIde(), m.listenForAskUser(), m.listenForSubAgentProgress(), m.listenForHostPermission(), m.pollUIStatus(), m.checkUpdate(), m.listenUserBashOutput(), m.listenMemoryLoop(), m.listenMemorySystem()}
	if len(m.providers) > 0 {
		cmds = append(cmds, func() tea.Msg { return initSingleProviderMsg{} })
	}
	return tea.Batch(cmds...)
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BatchMsg:
		// A BatchMsg carries commands, not messages; bubbletea's Program runs
		// them concurrently itself. Executing them here keeps direct Update
		// calls (tests, embedded drivers) equivalent.
		current := m
		var cmds []tea.Cmd
		for _, batched := range msg {
			if batched == nil {
				continue
			}
			result := batched()
			if result == nil {
				continue
			}
			updated, cmd := current.Update(result)
			if next, ok := updated.(Model); ok {
				current = next
			}
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return current, tea.Batch(cmds...)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.editor.SetWidth(max(1, msg.Width-m.editorPadding()*2))

		if !m.ready {
			m.ready = true
			return m, tea.Println(m.renderTranscriptHeader())
		}
		return m, nil

	case ideConnectedMsg:
		m.ideConn = msg.connection
		m.ideCancel = msg.cancel
		return m, m.listenForIdeMentions()

	case ideAtMentionMsg:
		wd, _ := os.Getwd()
		text := ideMentionText(wd, msg.mention)
		before := []rune(m.editor.lines[m.editor.line])[:m.editor.col]
		if len(before) > 0 && !unicode.IsSpace(before[len(before)-1]) {
			text = " " + text
		}
		m.editor.InsertString(text)
		m.resizeInput()
		m.updateSlashMenu()
		m.updateAtMenu()
		return m, m.listenForIdeMentions()

	case subAgentProgressMsg:
		m.applySubagentProgress(msg.progress)
		return m, m.listenForSubAgentProgress()

	case restorationMsg:
		return m.finishRestoration(msg)
	case askUserMsg:
		m.enqueueAsk(msg.req)
		return m, m.listenForAskUser()

	case hostPermissionMsg:
		m.enqueuePermission(msg.request)
		return m, m.listenForHostPermission()

	case userBashOutputMsg:
		if m.userBash == msg.run && m.userBashTool != nil {
			m.userBashTool.output = plainTerminalText(msg.output)
		}
		return m, m.listenUserBashOutput()

	case memoryLoopMsg:
		return m.handleMemoryLoop(msg)

	case memorySystemMsg:
		return m.handleMemorySystem(msg)
	case userBashDoneMsg:
		if m.userBash != msg.run {
			return m, nil
		}
		msg.run.mu.Lock()
		result := *msg.run.result
		msg.run.handled = true
		msg.run.mu.Unlock()
		m.chatMessages = append(m.chatMessages, userBashCard(result))
		m.pendingBashRecords = append(m.pendingBashRecords, userBashRecord(result))
		m.userBash = nil
		m.userBashTool = nil
		m.fileFactsVersion++
		m.flushUserBashRecords(true)
		return m, m.commitStaticOutput()

	case updateNoticeMsg:
		m.latestVersion = msg.version
		return m, nil

	case uiStatusTickMsg:
		m.pruneInteractions()
		m.updateTodoCompletion()
		if m.taskMgr != nil {
			for id, p := range m.subagents {
				if p.taskID != "" {
					task := m.taskMgr.Get(p.taskID)
					if task == nil || task.Status != "running" {
						delete(m.subagents, id)
					}
				}
			}
		}
		if m.agentsDialog && len(m.agentEntries()) == 0 {
			m.agentsDialog = false
		}
		wake := m.wakeNotifications()
		return m, tea.Batch(m.pollUIStatus(), wake)

	case backgroundActionDoneMsg:
		if msg.err != nil {
			m.activityError = msg.err.Error()
		}
		return m, nil

	case workflowActionDoneMsg:
		m.workflowResuming = false
		if msg.err != nil {
			m.workflowError = msg.err.Error()
		} else if msg.output != "" {
			m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: msg.output})
		}
		return m, nil

	case tea.KeyMsg:

		switch m.state {
		case stateProviderSelect:
			return m.handleProviderSelect(msg)
		case stateChat:
			return m.handleChat(msg)
		}

	case loginDiscoveryTickMsg:
		return m.handleLoginDiscoveryTick(msg)

	case loginDiscoveryDoneMsg:
		return m.handleLoginDiscoveryDone(msg)

	case initSingleProviderMsg:
		if m.ag != nil {
			return m, nil
		}
		p := config.ResolveDefaultProvider(m.providers, m.defaultProvider)
		m.selectedProvider = p
		return m, m.activateInitialProvider(p)

	case forkSkillDoneMsg:
		if msg.err != nil {
			m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: "Skill fork error: " + msg.err.Error()})
		} else {
			m.chatMessages = append(m.chatMessages, chatMessage{role: "assistant", content: msg.result})
		}
		m.finishStreaming()
		return m, m.commitStaticOutput()

	case compactDoneMsg:
		m.compacting = false
		if m.cancelStream != nil {
			m.cancelStream()
			m.cancelStream = nil
		}
		switch {
		case msg.err != nil:
			m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: "Compact failed: " + msg.err.Error()})
		case msg.message == "":
			m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: "Compact: no changes."})
		default:
			m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: "Compact: " + msg.message})
		}
		return m, nil

	case treeNavigateDoneMsg:
		return m.finishTreeNavigate(msg)

	case modelDiscoveryDoneMsg:
		if msg.generation != m.modelDiscoveryGeneration || !m.modelDialog {
			return m, nil
		}
		if msg.err != nil {
			m.modelState = modelPickerState{status: ModelPickerError}
		} else if len(msg.models) == 0 {
			m.modelState = modelPickerState{status: ModelPickerEmpty}
		} else {
			m.modelState = modelPickerState{status: ModelPickerReady, models: msg.models}
		}
		return m, nil

	case providerChangeDoneMsg:
		return m.finishProviderChange(msg)

	case resourcesLoaded:
		return m.applyResources(msg)
	case sessionFileDone:
		m.commandBusy = false
		m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: string(msg)})
		return m, m.commitStaticOutput()
	case mcpCommandDone:
		if p := m.selectedProvider; p != nil {
			mcp.DecideAndApply(m.registry, p.BaseURL, p.Protocol)
		}
		if m.mcpMgr != nil {
			mcp.SyncMcpInstructions(m.conversation, m.mcpAnnounced, m.mcpMgr)
		}
		m.mcpServerInfo = m.mcpStatus()
		m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: string(msg)})
		return m.finishMCPCommand()
	case mcpReadyMsg:
		return m.applyMCPResult(msg)

	case outputFlushMsg:
		if msg.generation != m.outputGeneration {
			return m, nil
		}
		m.flushScheduled = false
		if len(m.turnSummaryOrder) == 0 {
			prefix := stableStreamingPrefix(m.streamBuf.value)
			if prefix != "" {
				if m.thinkingBuf.value != "" || m.thinkingDuration >= 1 {
					m.chatMessages = append(m.chatMessages, chatMessage{role: "turn_summary", content: m.thinkingBuf.value, thinkingDuration: m.thinkingDuration})
					m.thinkingBuf = streamText{}
					m.thinkingTextStart = time.Time{}
					m.thinkingDuration = 0
				}
				m.chatMessages = append(m.chatMessages, chatMessage{role: "assistant", content: prefix})
				m.streamBuf = streamText{value: strings.TrimPrefix(m.streamBuf.value, prefix)}
			}
		}
		cmd := m.commitStaticOutput()
		return m, cmd

	case spinner.TickMsg:
		// The reference animates the spinner on an 80ms interval whenever a
		// status label is shown and the state is not an error: streaming,
		// compacting and user Bash all keep the tick chain alive.
		if m.activityError == "" && (m.streaming || m.compacting || m.providerSwitching || m.treeNavigating || m.userBash != nil) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}

	case agentReadyMsg:
		m.startingAgent = false
		m.agentCh = msg.ch
		return m, m.listenForAgentEvents()

	case agentDoneMsg:
		if msg.ch != m.agentCh {
			return m, nil
		}
		m.drainSteeringLeftovers()
		m.finishStreaming()
		return m, nil

	case agentErrMsg:
		m.chatMessages = append(m.chatMessages, chatMessage{
			role:    "error",
			content: msg.err.Error(),
		})
		m.finishStreaming()
		return m, nil

	}

	return m, nil
}

func (m Model) handleChat(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Dialog key dispatch follows the InteractionDock priority in
	// src/ui/interaction-dock.tsx (the permission dialog is handled above).
	if m.loginDialog {
		return m.handleLoginDialog(msg)
	}

	if m.providerDialog {
		return m.handleProviderDialog(msg)
	}

	if m.settings != nil {
		return m.handleSettings(msg)
	}
	if m.modelDialog {
		return m.handleModelDialog(msg)
	}

	if m.planApprovalDialog {
		return m.handlePlanApproval(msg)
	}

	if m.rewindDialog {
		return m.handleRewindKeys(msg)
	}

	if m.resume != nil {
		return m.handleResumeDialog(msg)
	}

	if m.treeDialog {
		return m.handleTreeDialog(msg)
	}

	if m.permDialog {
		return m.handlePermDialog(msg)
	}
	if m.askUserDialog {
		return m.handleAskUserDialog(msg)
	}

	if m.agentsDialog {
		return m.handleAgentsDialog(msg)
	}
	if m.workflowsDialog {
		return m.handleWorkflowsDialog(msg)
	}
	if m.thinkingDialog {
		return m.handleThinkingDialog(msg)
	}
	return m.handleComposerKey(msg)
}

func (m *Model) ConfigureRuntime(cfg *config.AppConfig, resources ProjectResources) {
	bootstrap.ConfigureBashShell(m.registry, cfg)
	prefs := cfg.RuntimePreferences
	m.ProjectResources = resources
	m.settingSources = map[string]string{}
	for _, source := range resources.sources {
		m.settingSources[source.Field] = source.Scope
	}
	m.detectedTheme = GetThemeMode()
	m.toolsExpanded = prefs.Display.ExpandedTools
	m.preferences = prefs
	if prefs.Theme != "auto" {
		SetThemeMode(ThemeMode(prefs.Theme))
	}
	code_mode.Configure(m.registry, prefs.CodeMode)
}
