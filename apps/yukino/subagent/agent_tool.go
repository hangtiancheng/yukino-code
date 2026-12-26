package subagent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/worktree"
)

var whitespaceRun = regexp.MustCompile(`\s+`)

type SubAgentProgress struct {
	ToolCallID string
	Role       string
	Background bool
	Event      agent.AgentEvent
	Status     string
	Output     string
}

const GeneralPurposeAgentType = "general-purpose"

type AgentTool struct {
	NoPersist     bool
	clientMu      sync.RWMutex
	Client        llm.Client
	Provider      *config.ProviderConfig
	MemoryContent string
	Registry      *tools.Registry
	Protocol      string
	TaskMgr       *TaskManager
	OnProgress    func(SubAgentProgress)
	Loader        *AgentLoader
	Conversation  *conversation.Manager
	TeamMgr       *teams.TeamManager
	ParentChecker *permissions.Checker
}

func (t *AgentTool) SetClient(client llm.Client, provider *config.ProviderConfig) {
	t.clientMu.Lock()
	defer t.clientMu.Unlock()
	t.Client, t.Provider, t.Protocol = client, provider, provider.Protocol
}

func (t *AgentTool) clientSnapshot() (llm.Client, *config.ProviderConfig, string) {
	t.clientMu.RLock()
	defer t.clientMu.RUnlock()
	var provider *config.ProviderConfig
	if t.Provider != nil {
		copy := *t.Provider
		provider = &copy
	}
	return t.Client, provider, t.Protocol
}

func (t *AgentTool) Name() string                          { return "Agent" }
func (t *AgentTool) Category() tools.ToolCategory          { return tools.CategoryCommand }
func (t *AgentTool) IsConcurrencySafe(map[string]any) bool { return true }
func (t *AgentTool) Description() string                   { return AgentToolDescription }
func (t *AgentTool) definitions() []SubAgentSpec {
	var result []SubAgentSpec
	if t.Loader != nil {
		for _, name := range t.Loader.ListNames() {
			result = append(result, t.Loader.Get(name).ToSpec())
		}
		return result
	}
	for _, name := range []string{"general-purpose", "plan", "explore", "review"} {
		result = append(result, BuiltinSpecs[name])
	}
	return result
}
func (t *AgentTool) Schema() map[string]any {
	var names []string
	definitions := t.definitions()
	for _, def := range definitions {
		names = append(names, def.Name)
	}
	return map[string]any{"name": t.Name(), "description": buildAgentToolDescription(definitions), "input_schema": map[string]any{
		"type": "object", "additionalProperties": false, "properties": map[string]any{
			"description":       map[string]any{"minLength": 1, "type": "string", "description": DescriptionParameterDescription},
			"prompt":            map[string]any{"minLength": 1, "type": "string", "description": PromptParameterDescription},
			"kind":              map[string]any{"type": "string", "enum": []string{"subagent", "teammate"}, "default": "teammate", "description": AgentKindDescription},
			"team_name":         map[string]any{"type": "string", "description": "Target team name returned by TeamCreate or TeamList. Required when multiple teams match; omitted when only one team matches. Teammates are restricted to their own team."},
			"subagent_type":     map[string]any{"type": "string", "enum": names, "default": GeneralPurposeAgentType, "description": SubagentTypeDescription},
			"fork":              map[string]any{"type": "boolean", "default": true, "description": ForkParameterDescription},
			"model":             map[string]any{"type": "string", "description": AgentModelDescription},
			"run_in_background": map[string]any{"type": "boolean", "description": AgentBackgroundDescription},
			"worktree":          map[string]any{"type": "boolean", "description": AgentWorktreeDescription},
		}, "required": []string{"description", "prompt"},
	}}
}
func (t *AgentTool) Execute(ctx context.Context, args map[string]any) tools.ToolResult {
	fail := func(s string) tools.ToolResult { return tools.ToolResult{Output: s, IsError: true} }
	if ctx.Err() != nil {
		return fail(tools.OperationInterruptedError)
	}
	description, _ := args["description"].(string)
	prompt, _ := args["prompt"].(string)
	if description == "" || prompt == "" {
		return fail("Error: description and prompt are required")
	}
	kind := "teammate"
	if value, exists := args["kind"]; exists {
		k, ok := value.(string)
		if !ok || (k != "teammate" && k != "subagent") {
			return fail("Error: kind must be subagent or teammate")
		}
		kind = k
	}
	for _, key := range []string{"worktree", "fork", "run_in_background"} {
		if value, exists := args[key]; exists {
			if _, ok := value.(bool); !ok {
				return fail("Error: " + key + " must be a boolean")
			}
		}
	}
	role, _ := args["subagent_type"].(string)
	if role == "" {
		role = GeneralPurposeAgentType
	}
	var spec *SubAgentSpec
	for _, def := range t.definitions() {
		if def.Name == role {
			copy := def
			spec = &copy
			break
		}
	}
	if spec == nil {
		var names []string
		for _, def := range t.definitions() {
			names = append(names, def.Name)
		}
		return fail(fmt.Sprintf("Error: unknown agent type '%s'. Available: %s", role, strings.Join(names, ", ")))
	}
	fork := true
	if value, exists := args["fork"]; exists {
		fork = value.(bool)
	}
	worktreeIsolation := spec.Worktree
	if value, exists := args["worktree"]; exists {
		worktreeIsolation = value.(bool)
	}
	background := spec.Background
	if value, exists := args["run_in_background"]; exists {
		background = value.(bool)
	}
	model, _ := args["model"].(string)
	if kind == "teammate" {
		name, _ := args["team_name"].(string)
		return t.runAsTeammate(ctx, name, description, prompt, model, *spec, fork, worktreeIsolation)
	}
	return t.runDefinition(ctx, *spec, description, prompt, model, fork, background, worktreeIsolation)
}
func forkConversation(parent *conversation.Manager) (*conversation.Manager, error) {
	if parent == nil {
		return nil, fmt.Errorf("%s", ForkContextRequiredError)
	}
	forked := parent.Fork()
	var results []conversation.ToolResultBlock
	for _, use := range forked.PendingToolUses("") {
		results = append(results, conversation.ToolResultBlock{ToolUseID: use.ToolUseID, Content: InheritedToolResult})
	}
	if len(results) > 0 {
		forked.AddToolResultsMessage(results)
	}
	return forked, nil
}
func (t *AgentTool) RunBuiltin(ctx context.Context, name, prompt string) tools.ToolResult {
	spec, ok := BuiltinSpecs[name]
	if !ok {
		return tools.ToolResult{Output: "Unknown built-in agent: " + name, IsError: true}
	}
	return t.runDefinition(ctx, spec, name, prompt, "", true, false, false)
}
func (t *AgentTool) runDefinition(ctx context.Context, spec SubAgentSpec, description, prompt, model string, fork, background, isolate bool) tools.ToolResult {
	var snapshot *conversation.Manager
	var err error
	if fork {
		snapshot, err = forkConversation(t.Conversation)
		if err != nil {
			return tools.ToolResult{Output: err.Error(), IsError: true}
		}
	}
	checker := t.ParentChecker
	if runtime, ok := tools.RuntimeContext(ctx); ok && runtime.Plan != nil {
		if scoped, ok := runtime.Plan.Owner.(*permissions.Checker); ok {
			checker = scoped
		}
	}
	cwd := ""
	if runtime, ok := tools.RuntimeContext(ctx); ok {
		cwd = runtime.WorkDir
	}
	if cwd == "" && checker != nil {
		cwd = checker.Cwd()
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if checker == nil {
		checker = permissions.NewChecker(permissions.NewPathSandbox(cwd, true), permissions.NewRuleEngine(cwd), permissions.ModeDefault)
	}
	if isolate {
		wt, err := worktree.CreateAgentWorktree(ctx, generateAgentSlug(description), "", cwd)
		if err != nil {
			return tools.ToolResult{Output: "Error creating agent worktree: " + err.Error(), IsError: true}
		}
		checker, err = checker.ForWorktree(ctx, *wt)
		if err != nil {
			return tools.ToolResult{Output: "Error creating agent worktree: " + err.Error(), IsError: true}
		}
		prompt = worktree.BuildWorktreeNotice(cwd, wt.WorktreePath) + "\n\n" + prompt
		cwd = wt.WorktreePath
	}
	sessionID := session.NewID()
	transcriptID := sessionID
	if t.NoPersist {
		transcriptID = ""
	}
	run := func(runCtx context.Context) tools.ToolResult {
		result := t.runChild(runCtx, spec, prompt, model, cwd, snapshot, background, sessionID, checker)
		if isolate {
			result.Output += "\n\nWorktree retained at: " + cwd
		}
		return result
	}
	if !background {
		return run(ctx)
	}
	manager := t.TaskMgr
	if runtime, ok := tools.RuntimeContext(ctx); ok && runtime.TaskManager != nil {
		if scoped, ok := runtime.TaskManager.(*TaskManager); ok {
			manager = scoped
		}
	}
	if manager == nil {
		return tools.ToolResult{Output: "Background task manager is unavailable.", IsError: true}
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	id, err := manager.Create(description, func(string) (string, error) {
		result := run(runCtx)
		if result.IsError {
			return "", &tools.TaskFailure{Output: result.Output}
		}
		return result.Output, nil
	}, cancel, tools.TaskOptions{OriginToolCallID: originToolCallID(ctx), TranscriptID: transcriptID})
	if err != nil {
		cancel()
		return tools.ToolResult{Output: err.Error(), IsError: true}
	}
	return tools.ToolResult{Output: fmt.Sprintf("Background agent '%s' started (task_id: %s). Its result will arrive as a task notification.", description, id)}
}
func (t *AgentTool) runChild(ctx context.Context, spec SubAgentSpec, task, model, cwd string, snapshot *conversation.Manager, background bool, sessionID string, checker *permissions.Checker) tools.ToolResult {
	client, provider, protocol := t.clientSnapshot()
	if provider == nil && protocol != "" {
		provider = &config.ProviderConfig{Protocol: protocol}
	}
	progress := SubAgentProgress{ToolCallID: originToolCallID(ctx), Role: spec.Name, Background: background, Status: "running"}
	t.reportProgress(progress)
	opts := SubagentRunOptions{SessionID: sessionID, NoPersist: t.NoPersist, ContextSnapshot: snapshot, MemoryContent: t.MemoryContent, Background: background,
		onAgentEvent: func(event agent.AgentEvent) {
			t.reportProgress(SubAgentProgress{ToolCallID: progress.ToolCallID, Role: spec.Name, Background: background, Event: event})
		},
	}
	output, err := SpawnSubagent(ctx, spec.Definition(), task, client, t.Registry, provider, cwd, nil, nil, model, checker, opts)
	progress.Status = "completed"
	if err != nil {
		progress.Status = "failed"
		output = "Agent error: " + err.Error()
	}
	if ctx.Err() != nil {
		progress.Status = "stopped"
	}
	progress.Output = output
	t.reportProgress(progress)
	return tools.ToolResult{Output: output, IsError: err != nil || ctx.Err() != nil}
}
func deriveSubAgentChecker(parent *permissions.Checker, mode string) *permissions.Checker {
	if parent == nil {
		return nil
	}
	return parent.ForSubagent(parent.Cwd(), permissions.PermissionMode(mode))
}

func (t *AgentTool) reportProgress(p SubAgentProgress) {
	if t.OnProgress != nil {
		t.OnProgress(p)
	}
}

func (t *AgentTool) runAsTeammate(ctx context.Context, targetTeam, description, prompt, model string, spec SubAgentSpec, fork, isolate bool) tools.ToolResult {
	if t.TeamMgr == nil {
		return tools.ToolResult{Output: "Error: teammate execution is unavailable; no team was created.", IsError: true}
	}
	var snapshot *conversation.Manager
	if fork {
		var err error
		snapshot, err = forkConversation(t.Conversation)
		if err != nil {
			return tools.ToolResult{Output: err.Error(), IsError: true}
		}
	}
	team, err := t.TeamMgr.ResolveTeam(targetTeam)
	if err != nil {
		return tools.ToolResult{Output: err.Error(), IsError: true}
	}
	if team == nil {
		team, err = t.TeamMgr.CreateTeam("", teams.LeadName, description)
		if err != nil {
			return tools.ToolResult{Output: err.Error(), IsError: true}
		}
	}
	base := logger.SanitizeNameSegment(strings.ToLower(whitespaceRun.ReplaceAllString(description, "-")))
	if len(base) > MaxTeammateNameChars {
		base = base[:MaxTeammateNameChars]
	}
	memberName := base
	for suffix := 2; memberName == teams.LeadName || team.HasMember(memberName); suffix++ {
		memberName = fmt.Sprintf("%s-%d", base, suffix)
	}
	if _, err := team.AddMember(memberName); err != nil {
		return tools.ToolResult{Output: err.Error(), IsError: true}
	}
	if spec.Name == PlanAgentName && (t.Loader == nil || t.Loader.Get(spec.Name).Source == "built-in") {
		spec = SubAgentSpec{Name: PlanAgentName, Description: PlanTeammateDescription, PermissionMode: "plan"}
	}
	teammatePermissionMode := spec.PermissionMode
	if spec.Name == PlanAgentName {
		teammatePermissionMode = "plan"
	}
	registry := FilterToolsForAgent(CloneRegistryForTeammate(t.Registry, teammatePermissionMode), spec.Tools, spec.DisallowedTools, false, teammatePermissionMode)
	requiresApproval := t.TeamMgr.CoordinatorEnabled()
	if registry.Get("ExitPlanMode") != nil {
		registry.Register(&tools.ExitPlanModeTool{SubmitTeammatePlan: func(plan string) (string, error) { return team.SubmitPlan(memberName, plan) }, RequiresLeaderApproval: requiresApproval})
	}
	registry.Register(&teams.SendMessageTool{TeamMgr: t.TeamMgr, SenderName: memberName, TeamName: team.Name})
	registry.Register(&teams.TeamTodoWriteTool{TeamMgr: t.TeamMgr, TeamName: team.Name, AgentName: memberName})
	cwd := team.Cwd
	parent := t.ParentChecker
	if runtime, ok := tools.RuntimeContext(ctx); ok {
		if runtime.WorkDir != "" {
			cwd = runtime.WorkDir
		}
		if runtime.Plan != nil {
			if scoped, ok := runtime.Plan.Owner.(*permissions.Checker); ok {
				parent = scoped
			}
		}
	}
	if parent == nil {
		parent = permissions.NewChecker(permissions.NewPathSandbox(cwd, true), permissions.NewRuleEngine(cwd), permissions.ModeDefault)
	}
	inherited := parent
	if isolate {
		wt, err := worktree.CreateAgentWorktree(ctx, generateAgentSlug(description), "", cwd)
		if err == nil {
			inherited, err = parent.ForWorktree(ctx, *wt)
		}
		if err != nil {
			_ = team.RemoveMember(memberName)
			registry.Dispose()
			return tools.ToolResult{Output: "Error creating teammate worktree: " + err.Error(), IsError: true}
		}
		prompt = worktree.BuildWorktreeNotice(cwd, wt.WorktreePath) + "\n\n" + prompt
		cwd = wt.WorktreePath
	}
	t.TeamMgr.SetPermissionChecker(parent)
	checker := inherited.ForSubagent(cwd, permissions.PermissionMode(teammatePermissionMode))
	checker.Teammate = true
	checker.ReadOnly = spec.ReadOnly
	checker.RequiresLeaderPlanApproval = requiresApproval
	metaModel := model
	if metaModel == "" {
		metaModel = spec.Model
	}
	spawnErr := func() error {
		definition := spec.Definition()
		// One conversation per spawn shared by every task turn, mirroring the
		// reference factory; SpawnSubagent appends the context snapshot and
		// the definition system reminder on the first turn only.
		teammateConversation := conversation.NewManager()
		teammateID := session.NewID()
		backgroundTasks := false
		runAgent := func(runCtx context.Context, task string, onEvent func(teams.TeammateProgressEvent)) (string, error) {
			client, provider, _ := t.clientSnapshot()
			return SpawnSubagent(runCtx, definition, task, client, registry, provider, cwd, nil, func(event SubagentProgressEvent) {
				teammateEvent := teams.TeammateProgressEvent{Type: event.Type, ToolID: event.ToolID, ToolName: event.ToolName, Args: event.Args}
				if event.Usage != nil {
					teammateEvent.InputTokens = event.Usage.InputTokens
					teammateEvent.OutputTokens = event.Usage.OutputTokens
				}
				onEvent(teammateEvent)
			}, model, checker, SubagentRunOptions{SessionID: teammateID, NoPersist: t.NoPersist, Conversation: teammateConversation, ContextSnapshot: snapshot, BackgroundTasks: &backgroundTasks, AgentName: memberName})
		}
		return teams.SpawnTeammate(context.WithoutCancel(ctx), teams.TeammateSpawnConfig{Team: team, MemberName: memberName, Task: prompt, RunAgent: runAgent, Checker: checker, Workdir: cwd, PlanApprovalRequired: spec.Name == PlanAgentName, AgentType: spec.Name, Model: metaModel, OriginToolCallID: originToolCallID(ctx), Cleanup: func() { _ = registry.Dispose() }})
	}()
	if spawnErr != nil {
		if team.MemberActive(memberName) {
			team.StopMember(memberName)
		}
		_ = team.RemoveMember(memberName)
		registry.Dispose()
		output := "Error spawning teammate: " + spawnErr.Error()
		if cwd != team.Cwd {
			output += "\nWorktree retained at: " + cwd
		}
		return tools.ToolResult{Output: output, IsError: true}
	}
	output := fmt.Sprintf("Teammate '%s' spawned in team '%s' (in-process)", memberName, team.Name)
	if checker.Mode() == permissions.ModePlan {
		output += ", starting in plan mode"
	}
	return tools.ToolResult{Output: output}
}

func generateAgentSlug(description string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "agent-a" + hex.EncodeToString(b)[:7]
}

func originToolCallID(ctx context.Context) string {
	runtime, _ := tools.RuntimeContext(ctx)
	return runtime.ToolCallID
}
