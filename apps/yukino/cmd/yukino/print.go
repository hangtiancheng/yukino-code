package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/goal"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	"github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/workflow"
)

// printOwnsSignals marks that print mode installed its own SIGINT/SIGTERM
// handlers, so main.go's global handler defers shutdown to it.
var printOwnsSignals atomic.Bool

type printRun struct {
	sessionID, runID string
	sequence         int
}

func (r *printRun) event(kind string, payload any) {
	r.sequence++
	emitJSON(map[string]any{"sequence": r.sequence, "sessionId": r.sessionID, "runId": r.runID, "source": "agent", "type": kind, "payload": payload})
}

// resultUsage mirrors the reference result line's usage object (camelCase).
type resultUsage struct {
	InputTokens              int `json:"inputTokens"`
	OutputTokens             int `json:"outputTokens"`
	CacheReadInputTokens     int `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int `json:"cacheCreationInputTokens"`
}

func runPrint(mode cliMode, cfg *config.AppConfig, hookCfgs []config.HookConfig) (exitCode int, runErr error) {
	startTime := time.Now()
	isJSON := mode.OutputFormat == "stream-json"
	wd, o := mode.Cwd, mode.Print
	p, err := o.provider(cfg)
	if err != nil {
		return 1, err
	}
	var state *session.RuntimeState
	sessionID := mode.SessionID
	conv := conversation.NewManager()
	if sessionID == "" {
		sessionID = session.NewID()
	} else {
		saved, err := code_mode.LoadForResume(wd, sessionID, !o.NoPersist)
		if err != nil {
			return 1, err
		}
		if saved == nil {
			return 1, fmt.Errorf("session does not exist: %s", sessionID)
		}
		state = session.LatestRuntimeState(saved)
		if state != nil && !o.explicitProvider() {
			p, err = bootstrap.ResolveSessionProvider(state, cfg.Providers, nil)
			if err != nil {
				return 1, err
			}
		}
		replay, err := session.RebuildFromSession(saved, false)
		if err != nil {
			return 1, err
		}
		conv.AppendMessages(replay)
	}
	run := printRun{sessionID: sessionID, runID: uuid.NewString()}
	var text strings.Builder
	var usage resultUsage
	var turns int
	calls := []string{}
	stopReason := "end_turn"
	var approvalRequired, backgroundTimedOut bool
	var signalExit atomic.Int32
	resultFields := map[string]any{"tasks": []any{}, "workflows": []any{}, "teammates": []any{}}
	defer func() {
		status := "completed"
		if code := signalExit.Load(); code != 0 {
			exitCode = int(code)
			status = "aborted"
			stopReason = "interrupted"
		} else if runErr != nil || exitCode != 0 || approvalRequired || backgroundTimedOut {
			status = "failed"
			exitCode = 1
			if runErr != nil {
				stopReason = "error"
				resultFields["error"] = map[string]string{"name": "Error", "message": runErr.Error()}
			}
		}
		if approvalRequired {
			resultFields["approval_required"] = true
			fmt.Fprintln(os.Stderr, "Print stopped: an interaction requires preauthorization or an interactive host.")
		}
		if backgroundTimedOut {
			resultFields["background_timed_out"] = true
			fmt.Fprintln(os.Stderr, "Background work timed out")
		}
		if isJSON {
			for k, v := range map[string]any{"type": "result", "status": status, "result": text.String(), "stop_reason": stopReason, "session_id": sessionID, "run_id": run.runID, "duration_ms": time.Since(startTime).Milliseconds(), "num_turns": turns, "tool_calls": calls, "usage": usage} {
				resultFields[k] = v
			}
			emitJSON(resultFields)
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	printOwnsSignals.Store(true)
	defer printOwnsSignals.Store(false)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		select {
		case sig := <-sigCh:
			if sig == syscall.SIGTERM {
				signalExit.Store(143)
			} else {
				signalExit.Store(130)
			}
			cancel()
		case <-ctx.Done():
		}
	}()
	message, err := mode.input(ctx, os.Stdin)
	if err != nil {
		return 1, err
	}
	userPrompt := message.Content
	persistID := sessionID
	if o.NoPersist {
		persistID = ""
	}
	goalManager := goal.NewGoalManager(wd, persistID)
	// The goal command runs before any runtime chunk is built, mirroring the
	// reference maintenance-mode fast path.
	cmdName, cmdArgs, isCmd := commands.Parse(userPrompt)
	var commandName *string
	if isCmd && cmdName == "goal" {
		goalName := "goal"
		commandName = &goalName
	}
	var input history.InputEntry
	if !o.NoPersist {
		input, err = history.RecordInput(history.InputOptions{Cwd: wd, SessionID: &sessionID, Source: "print", Text: userPrompt, CommandName: commandName})
		if err != nil {
			return 1, err
		}
	}
	if isCmd && cmdName == "goal" {
		result := goal.HandleGoalCommand(goalManager, cmdArgs)
		if !isJSON {
			fmt.Println(result.Message)
		}
		if result.Prompt == "" {
			text.WriteString(result.Message)
			if result.IsError {
				return 1, nil
			}
			return 0, nil
		}
		userPrompt = result.Prompt
	}

	if isCmd && cmdName == "ultracode" {
		userPrompt = workflow.UltracodePrompt + "\n\nTask: " + cmdArgs
	} else if isCmd && o.TrustProject {
		for _, name := range workflow.ListNamedWorkflows(filepath.Join(wd, workflow.WorkflowDirName)) {
			if name == cmdName {
				userPrompt = workflow.BuildNamedWorkflowPrompt(cmdName, cmdArgs)
				break
			}
		}
	}

	instructionsContent := bootstrap.ProjectInstructions(wd, o.TrustProject)
	policy := tools.ToolPolicy{Allow: o.Tools, Exclude: o.ExcludeTools}
	systemPrompt, err := o.systemPrompt(wd, p.Model)
	if err != nil {
		return 1, err
	}
	client, err := llm.NewClient(p, systemPrompt)
	if err != nil {
		return 0, err
	}

	message.Content = userPrompt
	if message.ContentBlocks != nil {
		message.ContentBlocks = append([]map[string]any{{"type": "text", "text": userPrompt}}, message.ContentBlocks...)
		message.Content = ""
	}
	taskMgr := subagent.NewTaskManager()
	if !o.NoPersist {
		message, err = session.SaveUserMessage(wd, sessionID, input, message)
		if err != nil {
			return 1, err
		}
		if o.Name != "" {
			if err := session.UpdateMetadata(wd, sessionID, session.MetadataUpdate{Name: &o.Name}); err != nil {
				return 1, err
			}
		}
		if err := taskMgr.UseSession(sessionID); err != nil {
			return 1, err
		}
	}
	conv.AppendMessages([]conversation.Message{message.ToConversation()})
	// Mirrors the reference finally block: background tasks and team runtimes
	// stop first, then the registry disposes, then MCP disconnects.
	var (
		teamMgr  *teams.TeamManager
		registry *tools.Registry
		mcpMgr   *mcp.Manager
	)
	defer func() {
		if err := taskMgr.StopAll(context.Background()); err != nil && runErr == nil {
			runErr = err
		}
		tasks := taskMgr.List()
		resultFields["tasks"] = tasks
		for _, task := range tasks {
			if task.Kind == "shell" {
				continue
			}
			if !isJSON {
				fmt.Printf("[%s: %s]\n%s\n", task.Name, task.Status, task.Output)
			}
			if task.Status == "failed" && runErr == nil {
				runErr = fmt.Errorf("task %s failed: %s", task.Name, task.Error)
			}
		}
		if teamMgr != nil {
			teamMgr.CloseAll()
		}
		if registry != nil {
			if err := registry.Dispose(); err != nil && runErr == nil {
				runErr = err
			}
		}
		if mcpMgr != nil {
			mcpMgr.DisconnectAll()
		}
	}()
	var store *todo.Store
	if !o.NoPersist {
		store, err = todo.NewStore(sessionID)
		if err != nil {
			return 1, err
		}
	}
	todoList, err := todo.NewTaskList(store)
	if err != nil {
		return 0, err
	}
	loader := subagent.NewAgentLoader()
	loader.LoadAll()

	teamMgr = teams.NewTeamManager(wd)
	teamMgr.SetCoordinatorMode(cfg.EnableCoordinatorMode)
	if !o.NoPersist && o.TrustProject {
		teamMgr.RestoreFromDisk()
	}

	defaultTools := bootstrap.CreateToolRegistry(todoList, bootstrap.ToolRegistryOptions{
		CodeMode:        cfg.CodeMode,
		InteractionMode: "non-interactive",
		TeamMgr:         teamMgr,
		WorkDir:         wd,
		GoalManager:     func() *goal.GoalManager { return goalManager },
	})
	registry = defaultTools.Registry

	checker := permissions.NewChecker(
		permissions.NewPathSandbox(wd, true),
		permissions.NewRuleEngine(wd),
		permissions.PermissionMode(cfg.PermissionMode),
	)
	bootstrap.ConfigureBashShell(registry, cfg)
	bootstrap.ConfigureBashSandbox(registry, wd, cfg.Sandbox, checker)
	teamMgr.SetPermissionChecker(checker)

	tools.AttachBackgroundTaskManager(registry, taskMgr)
	registry.Register(&teams.TeamCreateTool{TeamMgr: teamMgr})
	registry.Register(&teams.TeamDeleteTool{TeamMgr: teamMgr})
	registry.Register(&teams.TeamListTool{TeamMgr: teamMgr})
	registry.Register(&teams.SendMessageTool{TeamMgr: teamMgr, SenderName: "leader"})
	registry.Register(&teams.TaskStopTool{TeamMgr: teamMgr, TaskManager: taskMgr})
	registry.Register(&tools.SyntheticOutputTool{})

	registry.Register(&subagent.AgentTool{
		NoPersist:    o.NoPersist,
		Client:       client,
		Provider:     p,
		Registry:     registry,
		Protocol:     p.Protocol,
		TaskMgr:      taskMgr,
		Loader:       loader,
		Conversation: conv,
		TeamMgr:      teamMgr,
	})
	if o.TrustProject && policy.Allows("Workflow") {
		service := workflow.AttachWorkflow(workflow.WorkflowServiceOptions{
			WorkflowBackendOptions: workflow.WorkflowBackendOptions{Registry: registry, GetClient: func() llm.Client { return client }, GetProvider: func() *config.ProviderConfig { return p }},
			Cwd:                    wd, TaskManager: taskMgr,
		})
		defer func() {
			if snapshot := service.Store.GetSnapshot(); len(snapshot) > 0 {
				resultFields["workflows"] = snapshot
			}
		}()
	}
	if len(cfg.MCPServers) > 0 && (o.Tools == nil || len(o.Tools) > 0) {
		mcpMgr = mcp.NewManager(false)
		result := mcpMgr.ConnectAll(ctx, cfg.MCPServers)
		for _, connected := range result.Tools {
			registry.Register(connected.Tool)
		}
		for _, connectError := range result.Errors {
			fmt.Fprintf(os.Stderr, "MCP warning: %s: %s\n", connectError.ServerName, connectError.Error)
		}
		mcp.DecideAndApply(registry, p.BaseURL, p.Protocol)
	}

	mcp.RegisterResourceTools(registry, mcpMgr)
	registry.SetPolicy(policy)
	if isCmd && cmdName == "workflows" {
		if service := workflow.GetWorkflowService(registry); service != nil {
			output, err := service.Command(cmdArgs, tools.WithExecutionContext(ctx, tools.ExecutionContext{WorkDir: wd, SessionID: persistID, Plan: &tools.PlanContext{Owner: checker}}))
			if err != nil {
				return 1, err
			}
			text.WriteString(output)
			if !isJSON {
				fmt.Println(output)
			}
			return 0, nil
		}
	}
	ag := agent.New(client, registry, p.Protocol)
	ag.SetPreferences(cfg.RuntimePreferences)
	ag.ContextWindow = config.GetContextWindow(p)
	ag.MaxOutputTokens = config.GetMaxOutputTokens(p)
	ag.Instructions = instructionsContent
	ag.WorkDir = wd
	ag.SetSessionID(persistID)
	ag.TaskManager = taskMgr
	ag.GoalManager = goalManager
	ag.Checker = checker
	if mode.catalog != nil {
		bootstrap.BindSkills(registry, wd, conv, mode.catalog, o.TrustProject, policy.Allows, func() (*agent.Agent, *config.ProviderConfig) { return ag, p })
		if policy.Allows("LoadSkill") {
			ag.SkillSection = skills.BuildSkillSection(mode.catalog)
		}
	}

	if len(hookCfgs) > 0 {
		eng := hooks.NewEngine(hookCfgs)
		ag.Hooks = eng
	}

	ag.NotificationFn = func() ([]string, error) {
		messages := teams.DrainLeadMailbox(teamMgr)
		drained, err := taskMgr.DrainNotifications()
		if err != nil {
			return nil, err
		}
		for _, task := range drained {
			messages = append(messages, subagent.FormatAgentTaskNotification(task))
		}
		return messages, nil
	}
	ag.ToolNameFilter = teamMgr.CoordinatorToolFilter(nil)
	ag.CoordinatorActiveFn = teamMgr.CoordinatorActive

	if at, ok := registry.Get("Agent").(*subagent.AgentTool); ok {
		at.ParentChecker = ag.Checker
	}

	if !o.NoPersist {
		sources := bootstrap.ToolSources(cfg.MCPServers, mode.authorized)
		registry.RestoreDeclarations(state, sources, policy.Explicit())
		snapshot := bootstrap.RuntimeSnapshot{Provider: p, Client: client, Registry: registry, Sources: sources}
		if !conv.HasPendingToolResults() {
			if err := snapshot.Save(wd, sessionID, &state); err != nil {
				return 1, err
			}
		}
	}
	ch := ag.Run(ctx, conv)

	for ev := range ch {
		if isJSON {
			run.emitStreamJSON(ev)
		}
		switch e := ev.(type) {
		case agent.StreamText:
			text.WriteString(e.Text)
			if !isJSON {
				fmt.Print(e.Text)
			}
		case agent.PermissionRequestEvent:
			approvalRequired = true
			select {
			case e.ResponseCh <- agent.PermissionReply{Response: agent.PermDeny}:
			case <-ctx.Done():
			}
			cancel()
		case agent.AskUserQuestionEvent:
			approvalRequired = true
			select {
			case e.ResponseCh <- nil:
			case <-ctx.Done():
			}
			cancel()
		case agent.ToolUseEvent:
			calls = append(calls, e.ToolName)
		case agent.TurnComplete:
			turns++
		case agent.UsageEvent:
			usage.InputTokens += e.InputTokens
			usage.OutputTokens += e.OutputTokens
			usage.CacheReadInputTokens += e.CacheReadTokens
			usage.CacheCreationInputTokens += e.CacheCreationTokens
		case agent.ErrorEvent:
			runErr = fmt.Errorf("%s", e.Message)
		case agent.LoopComplete:
			stopReason = e.StopReason
			if e.StopReason == "interrupted" || e.StopReason == "error" {
				exitCode = 1
			}
			if e.PlanReady {
				approvalRequired = true
			}
		}
	}
	if !isJSON && text.Len() > 0 && !strings.HasSuffix(text.String(), "\n") {
		fmt.Println()
	}
	if exitCode == 0 && runErr == nil && !approvalRequired {
		waitCtx, stop := context.WithTimeout(ctx, time.Minute)
		err := taskMgr.WaitAll(waitCtx, func(t tools.BackgroundTask) bool { return t.Kind != "shell" })
		stop()
		backgroundTimedOut = err == context.DeadlineExceeded
	}
	if members := teamMgr.GetAllTeammateStates(); len(members) > 0 {
		resultFields["teammates"] = members
	}
	return exitCode, runErr
}

func (r *printRun) emitStreamJSON(ev agent.AgentEvent) {
	switch e := ev.(type) {
	case agent.StreamText:
		r.event("stream_text", map[string]any{"text": e.Text})
	case agent.ThinkingText:
		r.event("thinking_text", map[string]any{"text": e.Text})
	case agent.ThinkingComplete:
		r.event("thinking_complete", map[string]any{"thinking": e.Thinking, "signature": e.Signature})
	case agent.ToolUseEvent:
		r.event("tool_use", map[string]any{"toolName": e.ToolName, "toolId": e.ToolID, "args": e.Args})
	case agent.ToolResultEvent:
		payload := map[string]any{"toolName": e.ToolName, "toolId": e.ToolID, "output": e.Output, "isError": e.IsError, "elapsed": e.Elapsed.Seconds()}
		if e.StructuredContent != nil {
			payload["structuredContent"] = e.StructuredContent
		}
		if e.ContentBlocks != nil {
			payload["contentBlocks"] = e.ContentBlocks
		}
		if e.McpApp != nil {
			payload["mcpApp"] = e.McpApp
		}
		r.event("tool_result", payload)
	case agent.UsageEvent:
		r.event("usage", map[string]any{"usage": resultUsage{e.InputTokens, e.OutputTokens, e.CacheReadTokens, e.CacheCreationTokens}})
	case agent.ErrorEvent:
		r.event("error", map[string]any{"error": map[string]string{"name": "Error", "message": e.Message}})
	case agent.TurnComplete:
		r.event("turn_complete", struct{}{})
	case agent.LoopComplete:
		r.event("loop_complete", map[string]any{"stopReason": e.StopReason})
	case agent.SteeringDelivered:
		r.event("steering_delivered", map[string]any{"text": e.Text, "inputId": e.InputID})
	case agent.RetryEvent:
		r.event("retry", map[string]any{"reason": e.Reason, "delay": e.Wait.Milliseconds()})
	case agent.CompactEvent:
		r.event("compact", map[string]any{"message": e.Message})
	case agent.PermissionRequestEvent:
		r.event("permission_request", map[string]any{"toolName": e.ToolName, "args": e.Args})
	}
}

func emitJSON(v any) {
	data, _ := json.Marshal(v)
	fmt.Println(string(data))
}
