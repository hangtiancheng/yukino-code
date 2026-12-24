package subagent

import (
	"context"
	"fmt"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/prompt"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

const (
	SubagentInterruptedMarker = "[Interrupted]"
	NoOutputMarker            = "[No output]"
	TranscriptFilename        = "transcript"
	SubagentErrorRecordType   = "subagent_error"
)

// SubagentProgressEvent mirrors the spawn.ts progress union.
type SubagentProgressEvent struct {
	Type     string // tool_use | tool_result | usage | turn_complete
	ToolID   string
	ToolName string
	Args     map[string]any
	Usage    *SubagentUsage
}

type SubagentUsage struct {
	InputTokens  int
	OutputTokens int
}

// AgentEventSink receives subagent progress events.
type AgentEventSink func(event SubagentProgressEvent)

// SubagentRunOptions mirrors SubagentRunOptions.
type SubagentRunOptions struct {
	NoPersist       bool
	onAgentEvent    func(agent.AgentEvent)
	MaxOutputTokens int
	SessionID       string
	MemoryContent   string
	AgentName       string
	Background      bool
	PermissionMode  string
	// Conversation is the persistent teammate history; the caller supplies its
	// scoped registry.
	Conversation *conversation.Manager
	// ContextSnapshot is inherited context for a definition run; definition
	// tool restrictions still apply.
	ContextSnapshot *conversation.Manager
	// BackgroundTasks false disables the per-run background task manager.
	BackgroundTasks *bool
}

// SpawnSubagent runs one subagent to completion, mirroring spawn.ts. The
// abort signal is the context; permission requests route through the
// tools.ExecutionContext carried by ctx.
func SpawnSubagent(ctx context.Context, definition *AgentDefinition, userPrompt string, parentClient llm.Client, parentRegistry *tools.Registry, parentProvider *config.ProviderConfig, cwd string, onProgress func(turn int, lastTool string), onEvent AgentEventSink, modelOverride string, checkerOverride *permissions.Checker, options SubagentRunOptions) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	spec := definition.ToSpec()

	// Determine the model: call-level override > definition-level model > parent provider.
	effectiveModel := modelOverride
	if effectiveModel == "" {
		effectiveModel = definition.Model
	}
	resolvedModel := effectiveModel
	if resolvedModel == "" && parentProvider != nil {
		resolvedModel = parentProvider.Model
	}
	provider := config.ProviderConfig{}
	if parentProvider != nil {
		provider = *parentProvider
	}
	if options.MaxOutputTokens > 0 {
		provider.MaxOutputTokens = float64(options.MaxOutputTokens)
	}
	provider.Model = resolvedModel
	if control, ok := parentClient.(llm.ThinkingLevelControl); ok {
		provider.Thinking = control.GetThinkingLevel()
	}
	client := parentClient
	if effectiveModel != "" || definition.SystemPrompt != "" {
		if parentProvider == nil {
			return "", fmt.Errorf("Agent provider configuration is unavailable.")
		}
		systemPrompt := definition.SystemPrompt
		if systemPrompt == "" {
			env := prompt.EnvironmentWithoutGit(cwd)
			env.Model = resolvedModel
			systemPrompt = prompt.BuildSystemPrompt(env)
		}
		created, err := llm.NewClient(&provider, systemPrompt)
		if err != nil {
			return "", err
		}
		client = created
	}

	// Persistent teammates reuse their prepared registry. One-shot runs apply
	// role restrictions equally to inherited and fresh conversations.
	registry := parentRegistry

	if options.Conversation == nil {
		permissionMode := definition.PermissionMode
		if checkerOverride != nil && checkerOverride.Teammate {
			permissionMode = string(checkerOverride.Mode())
		}
		registry = FilterToolsForAgent(parentRegistry, definition.Tools, definition.DisallowedTools, options.Background, permissionMode)
		defer registry.Dispose()
	}
	sessionID, transcriptPath := "", ""
	if !options.NoPersist {
		sessionID = options.SessionID
		if sessionID == "" {
			sessionID = session.NewID()
		}
		var err error
		transcriptPath, err = storage.SessionPath(sessionID, TranscriptFilename)
		if err != nil {
			return "", err
		}
	}
	var taskManager *TaskManager
	if options.BackgroundTasks == nil || *options.BackgroundTasks {
		taskManager = NewTaskManager()
		defer taskManager.StopAll(context.Background())
		if sessionID != "" {
			if err := taskManager.UseSession(sessionID); err != nil {
				return "", err
			}
		}
	}
	inherited := checkerOverride
	if inherited == nil {
		inherited = permissions.NewChecker(permissions.NewPathSandbox(cwd, true), permissions.NewRuleEngine(cwd), permissions.PermissionMode(options.PermissionMode))
	}
	var checker *permissions.Checker
	if inherited.Teammate {
		checker = inherited.ForCwd(cwd)
	} else {
		checker = inherited.ForSubagent(cwd, permissions.PermissionMode(definition.PermissionMode))
	}
	if definition.ReadOnly {
		checker.ReadOnly = true
	}
	conv := options.Conversation
	if conv == nil {
		conv = options.ContextSnapshot
	}
	if conv == nil {
		conv = conversation.NewManager()
	}
	initialize := conv.Len() == 0
	if initialize && options.Conversation != nil && options.ContextSnapshot != nil {
		options.Conversation.AppendMessages(options.ContextSnapshot.GetMessages())
	}
	if options.Conversation == nil || initialize {
		conv.AddSystemReminder(buildSubagentInstructions(spec))
	}
	conv.AddUserMessage(userPrompt)
	if transcriptPath != "" {
		initial := conv.GetMessages()
		if id, _ := session.ActiveLeaf(transcriptPath); id != "" {
			initial = initial[len(initial)-1:]
		}
		records := make([]session.Message, len(initial))
		for i, message := range initial {
			records[i] = session.FromConversation(message)
		}
		if err := session.SaveTranscriptMessage(transcriptPath, records...); err != nil {
			return "", err
		}
	}
	child := agent.New(client, registry, provider.Protocol)
	child.AgentName = options.AgentName
	if child.AgentName == "" {
		child.AgentName = definition.AgentType
	}
	child.SessionID = sessionID
	child.TranscriptPath = transcriptPath
	child.WorkDir = cwd
	child.MaxIterations = definition.MaxTurns
	child.Checker = checker
	child.FileStateCache = tools.NewFileStateCache()
	child.Instructions = memory.LoadInstructions(cwd)
	child.MemoryContent = options.MemoryContent
	child.ContextWindow = config.GetContextWindow(&provider)
	child.MaxOutputTokens = config.GetMaxOutputTokens(&provider)
	// The reference passes a null task manager when backgroundTasks is
	// false; the Go agent gates background execution on this flag so the
	// parent registry's manager is never inherited.
	child.DisableBackground = taskManager == nil
	if taskManager != nil {
		child.TaskManager = taskManager
		child.NotificationFn = func() ([]string, error) {
			var messages []string
			drained, err := taskManager.DrainNotifications()
			if err != nil {
				return nil, err
			}
			for _, n := range drained {
				messages = append(messages, FormatAgentTaskNotification(n))
			}
			return messages, nil
		}
	}

	var output strings.Builder
	submittedPlan := ""
	turn := 0
	var failure string
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var interrupted bool
	completed := false
	for event := range child.Run(runCtx, conv) {
		if options.onAgentEvent != nil {
			options.onAgentEvent(event)
		}
		switch e := event.(type) {
		case agent.StreamText:
			output.WriteString(e.Text)
		case agent.ToolUseEvent:
			if onProgress != nil {
				onProgress(turn, e.ToolName)
			}
			if onEvent != nil {
				onEvent(SubagentProgressEvent{Type: "tool_use", ToolID: e.ToolID, ToolName: e.ToolName, Args: e.Args})
			}
		case agent.ToolResultEvent:
			if e.ToolName == "ExitPlanMode" && !e.IsError {
				submittedPlan = e.Output
			}
			if onEvent != nil {
				onEvent(SubagentProgressEvent{Type: "tool_result", ToolID: e.ToolID})
			}
		case agent.UsageEvent:
			if onEvent != nil {
				onEvent(SubagentProgressEvent{Type: "usage", Usage: &SubagentUsage{InputTokens: e.InputTokens, OutputTokens: e.OutputTokens}})
			}
		case agent.TurnComplete:
			turn++
			if onProgress != nil {
				onProgress(turn, "")
			}
			if onEvent != nil {
				onEvent(SubagentProgressEvent{Type: "turn_complete"})
			}
		case agent.PermissionRequestEvent:
			// The reference routes permission prompts through the
			// onPermissionRequest callback; the Go agent surfaces them as
			// events answered through the ctx runtime (deny when absent).
			reply := agent.PermissionReply{Response: agent.PermDeny}
			if runtime, ok := tools.RuntimeContext(ctx); ok && runtime.RequestPermission != nil {
				response := runtime.RequestPermission(ctx, tools.PermissionRequest{ToolName: e.ToolName, Desc: e.Desc, AgentName: e.AgentName, Cwd: e.Cwd, ToolCallID: e.ToolID, Args: e.Args, RememberPatterns: e.Decision.RememberPatterns})
				reply = agent.PermissionReply{Response: agent.PermissionResponse(response)}
			}
			e.ResponseCh <- reply
		case agent.LoopComplete:
			completed = true
			if e.StopReason == "interrupted" {
				interrupted = true
			}
		case agent.ErrorEvent:
			failure = e.Message
			cancel()
		}
	}
	text := output.String()
	if failure != "" {
		if transcriptPath != "" {
			if err := session.SaveTranscriptMessage(transcriptPath, session.Message{Role: "system", Type: SubagentErrorRecordType, Content: failure, Timestamp: session.Now()}); err != nil {
				return "", fmt.Errorf("%s: %w", failure, err)
			}
		}
		if text != "" {
			failure += "\n\nPartial output:\n" + text
		}
		if transcriptPath != "" {
			failure += "\n\nTranscript session ID: " + sessionID
		}
		return "", fmt.Errorf("%s", failure)
	}
	suffix := ""
	if interrupted || ctx.Err() != nil {
		suffix = SubagentInterruptedMarker
	} else if completed {
		suffix = submittedPlan
	}
	if suffix != "" {
		if text != "" {
			text += "\n\n"
		}
		text += suffix
	}
	if text == "" {
		text = NoOutputMarker
	}
	return text, nil
}
