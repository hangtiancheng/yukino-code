package workflow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

var serviceLog = logger.CreateChildLogger("workflow")

type serviceLogger struct{}

func (serviceLogger) Warn(message string) { serviceLog.Warn(nil, message) }

// WorkflowServiceOptions wires the service into a host registry.
type WorkflowServiceOptions struct {
	WorkflowBackendOptions
	Cwd         string
	TaskManager *subagent.TaskManager
}

type activeRun struct {
	release    func() error
	controller context.CancelFunc
	runCtx     context.Context
	mu         sync.Mutex
	agents     map[int]context.CancelFunc
	taskID     string
}

func (r *activeRun) trackAgent(id int, cancel context.CancelFunc) func() {
	r.mu.Lock()
	r.agents[id] = cancel
	r.mu.Unlock()
	return func() { r.mu.Lock(); delete(r.agents, id); r.mu.Unlock() }
}

// WorkflowService launches and manages workflow runs, mirroring
// WorkflowService.
type WorkflowService struct {
	Store       *WorkflowProgressStore
	Persistence *WorkflowPersistence
	options     WorkflowServiceOptions

	mu     sync.Mutex
	closed bool
	active map[string]*activeRun
}

func NewWorkflowService(options WorkflowServiceOptions) *WorkflowService {
	return &WorkflowService{
		Store:       NewWorkflowProgressStore(),
		Persistence: NewWorkflowPersistence(options.Cwd),
		options:     options,
		active:      map[string]*activeRun{},
	}
}

// Launch starts a workflow run in the background and returns its handle.
func (s *WorkflowService) Launch(raw map[string]any, toolCtx context.Context) (*WorkflowLaunch, error) {
	input, err := ParseWorkflowInput(raw)
	if err != nil {
		return nil, err
	}
	if err := toolCtx.Err(); err != nil {
		return nil, err
	}
	runID := input.ResumeFromRunID
	if runID == "" {
		runID = uuid.NewString()
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errors.New("Workflow service is closed")
	}
	if _, exists := s.active[runID]; exists {
		s.mu.Unlock()
		return nil, errors.New(WorkflowRunningError)
	}
	runCtx, controller := context.WithCancel(context.Background())
	active := &activeRun{controller: controller, runCtx: runCtx, agents: map[int]context.CancelFunc{}}
	s.active[runID] = active
	s.mu.Unlock()

	launch := func() (*WorkflowLaunch, error) {
		if s.options.TaskManager.HasStorage() {
			release, err := storage.TryAcquireFileSyncLock(filepath.Join(s.Persistence.Directory, ".workflow-"+runID))
			if err != nil {
				return nil, err
			}
			if release == nil {
				return nil, errors.New("Workflow is already executing in another process")
			}
			active.release = release
		} else if input.ResumeFromRunID != "" {
			return nil, errors.New("Workflow resume requires a persistent session")
		}
		var previous *SavedWorkflow
		if input.ResumeFromRunID != "" {
			previous, err = s.Persistence.ReadRequest(runID)
			if err != nil {
				return nil, err
			}
		}
		source, err := s.resolveSource(input, previous)
		if err != nil {
			return nil, err
		}
		parsed, err := ParseScript(source)
		if err != nil {
			return nil, err
		}
		workflowName := input.Name
		if workflowName == "" {
			workflowName = input.Title
		}
		if workflowName == "" && parsed.Meta != nil && parsed.Meta.Name != "" {
			workflowName = parsed.Meta.Name
		}
		if workflowName == "" && previous != nil {
			workflowName = previous.WorkflowName
		}
		if workflowName == "" {
			workflowName = "workflow"
		}
		var args any
		if input.HasArgs {
			args = input.Args
		} else if previous != nil {
			args = previous.Args
		}
		maxConcurrency := input.MaxConcurrency
		if maxConcurrency == nil && previous != nil {
			maxConcurrency = previous.MaxConcurrency
		}
		clock := nowMillis()
		if previous != nil {
			clock = previous.StartedAt
		}
		scriptPath := input.ScriptPath
		if active.release != nil {
			scriptPath, err = s.Persistence.SaveRequest(runID, source, &SavedWorkflow{
				StartedAt:      clock,
				WorkflowName:   workflowName,
				Args:           args,
				MaxConcurrency: maxConcurrency,
			})
			if err != nil {
				return nil, err
			}
		}
		if err := toolCtx.Err(); err != nil {
			return nil, err
		}
		if err := runCtx.Err(); err != nil {
			return nil, err
		}

		description := input.Description
		if description == "" {
			description = workflowName
		}
		ready := make(chan struct{})
		execution, _ := tools.RuntimeContext(toolCtx)
		taskID, err := s.options.TaskManager.Create(description, func(string) (string, error) {
			<-ready
			return s.runTask(runID, source, args, workflowName, maxConcurrency, active, toolCtx, previous != nil, clock)
		}, func() {
			controller()
		}, tools.TaskOptions{IDPrefix: "workflow", Kind: "workflow", OriginToolCallID: execution.ToolCallID})
		if err != nil {
			return nil, err
		}
		active.mu.Lock()
		active.taskID = taskID
		active.mu.Unlock()
		startedAt := time.Now().UnixMilli()
		s.Store.Set(&WorkflowRun{
			RunID:        runID,
			TaskID:       taskID,
			WorkflowName: workflowName,
			ScriptPath:   scriptPath,
			Status:       "running",
			StartedAt:    startedAt,
			UpdatedAt:    startedAt,
			Phases:       []WorkflowRunPhase{},
			Agents:       []WorkflowRunAgent{},
			Logs:         []string{},
		})
		close(ready)
		return &WorkflowLaunch{RunID: runID, TaskID: taskID, WorkflowName: workflowName, ScriptPath: scriptPath}, nil
	}
	result, err := launch()
	if err != nil {
		active.unlock()
		s.mu.Lock()
		delete(s.active, runID)
		s.mu.Unlock()
		controller()
		return nil, err
	}
	return result, nil
}

func (r *activeRun) unlock() {
	if r.release != nil {
		if err := r.release(); err != nil {
			serviceLog.Warn(map[string]any{"err": err}, "workflow lock release failed")
		}
	}
}

// runTask is the background task body: it executes the workflow script and
// reports the terminal state through the task result.
func (s *WorkflowService) runTask(runID, source string, args any, workflowName string, maxConcurrency *int, active *activeRun, toolCtx context.Context, resume bool, clock int64) (string, error) {
	var final *WorkflowRun
	defer func() {
		active.controller()
		active.unlock()
		// Once a terminal snapshot is visible, subscribers can immediately resume the run.
		s.Store.mu.Lock()
		s.mu.Lock()
		delete(s.active, runID)
		s.mu.Unlock()
		if final == nil {
			s.Store.mu.Unlock()
			return
		}
		s.Store.publishLocked(final)
	}()
	var journal JournalStore
	if active.release != nil {
		journal = NewJournalStore(s.Persistence.Directory)
		run, err := s.requireRun(runID)
		if err != nil {
			return "", &tools.TaskFailure{Output: err.Error()}
		}
		if err := s.Persistence.WriteState(run); err != nil {
			final = run.withProgress(ProgressEvent{Type: "run_done", RunID: runID, Status: "failed", Error: err.Error()})
			return "", &tools.TaskFailure{Output: err.Error()}
		}
	}
	var completion ProgressEvent
	ports := WorkflowPorts{
		AgentAdapterRegistry: NewAgentAdapterRegistry().Register(CreateYukinoBackend(s.options.WorkflowBackendOptions)).Default("yukino"),
		ProgressEmitter: EmitterFunc(func(event ProgressEvent) {
			if event.Type == "run_done" {
				completion = event
				return
			}
			s.Store.Apply(event)
		}),
		JournalStore: journal,
		Logger:       serviceLogger{},
		TrackAgent:   active.trackAgent,
	}
	RunWorkflow(RunWorkflowOptions{
		Script:         source,
		Args:           args,
		RunID:          runID,
		WorkflowName:   workflowName,
		Ports:          ports,
		Host:           CreateHostHandle(&YukinoWorkflowHost{Context: toolCtx}),
		Signal:         active.runCtx,
		Cwd:            s.options.Cwd,
		BudgetTotal:    nil,
		MaxConcurrency: maxConcurrency,
		Resume:         resume,
		StartedAt:      clock,
	})

	run, err := s.requireRun(runID)
	if err != nil {
		return "", &tools.TaskFailure{Output: err.Error()}
	}
	final = run.withProgress(completion)
	if active.release != nil {
		if err := s.Persistence.WriteState(final); err != nil {
			final.Status, final.ReturnValue, final.Error = "failed", nil, err.Error()
			return "", &tools.TaskFailure{Output: err.Error()}
		}
	}
	output := FormatWorkflowResult(final)
	if final.Status == "failed" {
		return "", &tools.TaskFailure{Output: output}
	}
	return output, nil
}

func (s *WorkflowService) requireRun(runID string) (*WorkflowRun, error) {
	run := s.Store.Get(runID)
	if run == nil {
		return nil, fmt.Errorf("Workflow run %s not found", runID)
	}
	return run, nil
}

func (s *WorkflowService) resolveSource(input *WorkflowInput, previous *SavedWorkflow) (string, error) {
	if input.Script != "" {
		return input.Script, nil
	}
	if input.Name != "" {
		_, content, ok := ResolveNamedWorkflow(filepath.Join(s.options.Cwd, WorkflowDirName), input.Name)
		if !ok {
			return "", fmt.Errorf("Named workflow %q not found in %s", input.Name, WorkflowDirName)
		}
		return content, nil
	}
	if input.ScriptPath != "" {
		return resolveScript(s.options.Cwd, input.ScriptPath, s.Persistence.Directory)
	}
	if previous == nil {
		return "", errors.New("Workflow source is required")
	}
	return previous.Source, nil
}

// Kill stops the run's background task. Like the reference kill(), a task
// persistence failure propagates to the caller.
func (s *WorkflowService) Kill(runID string) (bool, error) {
	s.mu.Lock()
	active := s.active[runID]
	s.mu.Unlock()
	if active == nil {
		return false, nil
	}
	active.mu.Lock()
	taskID := active.taskID
	active.mu.Unlock()
	if taskID == "" {
		return false, nil
	}
	return s.options.TaskManager.Stop(taskID)
}

// KillAgent aborts one agent within a run.
func (s *WorkflowService) KillAgent(runID string, agentID int) bool {
	s.mu.Lock()
	active := s.active[runID]
	s.mu.Unlock()
	if active == nil {
		return false
	}
	active.mu.Lock()
	cancel, ok := active.agents[agentID]
	active.mu.Unlock()
	if !ok {
		return false
	}
	cancel()
	return true
}

// Shutdown stops the service and every active run.
func (s *WorkflowService) Shutdown() error {
	s.mu.Lock()
	s.closed = true
	active := make([]*activeRun, 0, len(s.active))
	for _, run := range s.active {
		active = append(active, run)
	}
	s.mu.Unlock()
	for _, run := range active {
		run.mu.Lock()
		taskID := run.taskID
		run.mu.Unlock()
		if taskID != "" {
			_, _ = s.options.TaskManager.StopAndWait(context.Background(), taskID)
		} else {
			run.controller()
		}
	}
	return nil
}

// LoadPersistedRuns loads saved run states into the store, marking
// interrupted runs as killed.
func (s *WorkflowService) LoadPersistedRuns() error {
	if !s.options.TaskManager.HasStorage() {
		return nil
	}
	runs, err := s.Persistence.List()
	if err != nil {
		return err
	}
	for _, run := range runs {
		if s.Store.Get(run.RunID) != nil {
			continue
		}
		if run.Status == "running" {
			s.Store.Set(run.withProgress(ProgressEvent{Type: "run_done", RunID: run.RunID, Status: "killed", Error: "Workflow interrupted before shutdown"}))
			continue
		}
		s.Store.Set(run)
	}
	return nil
}

// CommandRegistrar is the command-registry surface the service needs; the
// commands package implements it (workflow must not import commands: the
// default command registry imports workflow constants).
type CommandRegistrar interface {
	Has(name string) bool
	RegisterPromptCommand(name, description string, handler func(args string) string)
}

// RegisterNamedCommands registers named workflows as slash commands.
func (s *WorkflowService) RegisterNamedCommands(registry CommandRegistrar) error {
	names := ListNamedWorkflows(filepath.Join(s.options.Cwd, WorkflowDirName))
	for _, name := range names {
		if registry.Has(name) {
			continue
		}
		commandName := name
		registry.RegisterPromptCommand(commandName, "Run workflow: "+commandName, func(args string) string {
			return BuildNamedWorkflowPrompt(commandName, args)
		})
	}
	return nil
}

// Command implements the /workflows command actions.
func (s *WorkflowService) Command(args string, toolCtx context.Context) (string, error) {
	fields := strings.Fields(strings.TrimSpace(args))
	action := ""
	runID := ""
	if len(fields) > 0 {
		action = fields[0]
	}
	if len(fields) > 1 {
		runID = fields[1]
	}
	if action == "stop" && runID != "" {
		stopped, err := s.Kill(runID)
		if err != nil {
			return "", err
		}
		if stopped {
			return fmt.Sprintf("Workflow %s stopped", runID), nil
		}
		return fmt.Sprintf("Workflow %s is not running", runID), nil
	}
	if action == "resume" && runID != "" {
		launch, err := s.Launch(map[string]any{"resumeFromRunId": runID}, toolCtx)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Workflow resumed: run_id=%s task_id=%s", launch.RunID, launch.TaskID), nil
	}
	if err := s.LoadPersistedRuns(); err != nil {
		return "", err
	}
	runs := s.Store.GetSnapshot()
	if action != "" && action != "list" {
		run := s.Store.Get(action)
		if run == nil {
			return "", fmt.Errorf("Workflow run %s not found", action)
		}
		return FormatWorkflowResult(run), nil
	}
	if len(runs) == 0 {
		return "No workflow runs", nil
	}
	var lines []string
	for _, run := range runs {
		lines = append(lines, fmt.Sprintf("%s | %s | %s | %d agents | task_id=%s",
			run.RunID, run.WorkflowName, run.Status, len(run.Agents), run.TaskID))
	}
	return strings.Join(lines, "\n"), nil
}
