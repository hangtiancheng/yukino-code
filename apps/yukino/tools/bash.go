package tools

import (
	"context"
	"fmt"
	"maps"
	"os"
	"strings"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/sandbox"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

// backgroundRequest is the Ctrl+B handshake between backgroundForeground and
// the command's select loop: the loop acknowledges whether the command was
// actually moved to the background.
type backgroundRequest struct {
	reason string
	ack    chan bool
}

type shellState struct {
	mu         sync.Mutex
	next       uint64
	foreground map[uint64]chan backgroundRequest
}

func (s *shellState) hasForeground() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.foreground) > 0
}

// backgroundForeground moves every running foreground command to the
// background, mirroring the reference's synchronous backgroundForegroundTasks:
// each request waits for the command loop's acknowledgement, successfully
// backgrounded entries are dropped before returning, and the count reflects
// commands actually backgrounded (a command that finished in the meantime is
// acknowledged false by the loop's exit path instead of being counted).
func (s *shellState) backgroundForeground() int {
	s.mu.Lock()
	type pendingRequest struct {
		id  uint64
		ack chan bool
	}
	var requests []pendingRequest
	for id, request := range s.foreground {
		ack := make(chan bool, 1)
		select {
		case request <- backgroundRequest{reason: "user", ack: ack}:
			requests = append(requests, pendingRequest{id: id, ack: ack})
		default:
		}
	}
	s.mu.Unlock()
	count := 0
	for _, entry := range requests {
		if <-entry.ack {
			count++
			s.mu.Lock()
			delete(s.foreground, entry.id)
			s.mu.Unlock()
		}
	}
	return count
}

type BashTool struct {
	ShellPath          string
	ShellCommandPrefix string
	WorkDir            string
	Sandbox            sandbox.Sandbox
	SandboxRequired    bool
	SandboxConfig      sandbox.Config
	TaskManager        BackgroundTaskManager
	state              shellState
}

func (t *BashTool) Name() string           { return "Bash" }
func (t *BashTool) Description() string    { return BashDescription }
func (t *BashTool) Category() ToolCategory { return CategoryCommand }
func (t *BashTool) PermissionArguments(args map[string]any) map[string]any {
	command, _ := args["command"].(string)
	if command == "" || strings.TrimSpace(t.ShellCommandPrefix) == "" {
		return args
	}
	input := maps.Clone(args)
	input["command"] = t.ShellCommandPrefix + "\n" + command
	return input
}

func (t *BashTool) IsConcurrencySafe(args map[string]any) bool {
	command, ok := t.PermissionArguments(args)["command"].(string)
	return ok && IsSafeCommand(command)
}
func (t *BashTool) HasForegroundTasks() bool       { return t.state.hasForeground() }
func (t *BashTool) BackgroundForegroundTasks() int { return t.state.backgroundForeground() }
func (t *BashTool) Schema() map[string]any {
	return shellSchema(t.Name(), t.Description(), "Shell command to execute", BashBackgroundDescription, t.TaskManager != nil)
}
func shellSchema(name, description, commandDescription, backgroundDescription string, background bool) map[string]any {
	properties := map[string]any{
		"command":     map[string]any{"type": "string", "minLength": 1, "description": commandDescription},
		"description": map[string]any{"type": "string", "description": "Short description of what this command does"},
		"timeout":     map[string]any{"type": "integer", "exclusiveMinimum": 0, "maximum": 600, "description": "Timeout in seconds (max 600)", "default": 120},
	}
	if background {
		properties["run_in_background"] = map[string]any{"type": "boolean", "default": false, "description": "Run the command in the background. Returns a task ID immediately; the result arrives later as a task notification."}
		description += "\n" + backgroundDescription
	}
	return map[string]any{"name": name, "description": description, "input_schema": map[string]any{"type": "object", "additionalProperties": false, "properties": properties, "required": []string{"command"}}}
}
func (t *BashTool) Execute(ctx context.Context, args map[string]any) ToolResult {
	return executeShell(ctx, t.Name(), "$ ", t.PermissionArguments(args), t.TaskManager, &t.state, t.WorkDir, func(command, cwd, outputDirectory string) (sandbox.PreparedCommand, error) {
		shell := t.ShellPath
		if shell == "" {
			shell = utils.DefaultShell()
		} else if strings.ContainsAny(shell, `/\`) || shell == "~" {
			shell = utils.ResolveToolPath(cwd, shell)
		}
		prepared := sandbox.PreparedCommand{Executable: shell, Args: []string{"-c", command}}
		if !t.SandboxRequired && t.Sandbox == nil {
			return prepared, nil
		}
		if t.Sandbox == nil {
			return prepared, fmt.Errorf("sandbox is enabled but unavailable; command was not executed")
		}
		if !t.Sandbox.Available() {
			return prepared, fmt.Errorf("%s sandbox is unavailable; command was not executed", t.Sandbox.Implementation())
		}
		cfg := t.SandboxConfig
		cfg.ShellPath = shell
		runtime, _ := RuntimeContext(ctx)
		if runtime.Worktrees != nil {
			cfg.AllowWrite = runtime.Worktrees.SandboxWriteRoots(cfg.AllowWrite)
		}
		cfg.AllowWrite = append(append([]string(nil), cfg.AllowWrite...), outputDirectory)
		prepared, err := t.Sandbox.Prepare(ctx, command, cfg, cwd)
		if err != nil {
			return prepared, err
		}
		if runtime.Worktrees != nil {
			if dir := runtime.Worktrees.SandboxTempDirectory(); dir != "" {
				prepared.Env = append(append(os.Environ(), prepared.Env...), "TMPDIR="+dir, "TMP="+dir, "TEMP="+dir)
			}
		}
		return prepared, nil
	})
}

func parseShellArgs(args map[string]any, background bool) (string, int, bool) {
	command, _ := args["command"].(string)
	timeout := 120
	for name, value := range args {
		switch name {
		case "command":
			continue
		case "description":
			if _, ok := value.(string); !ok {
				return "", 0, false
			}
		case "timeout":
			timeout = safeInteger(value, 0)
			if timeout < 1 || timeout > 600 {
				return "", 0, false
			}
		case "run_in_background":
			if _, ok := value.(bool); !ok || !background {
				return "", 0, false
			}
		default:
			return "", 0, false
		}
	}
	return command, timeout, command != ""
}

func (t *BashTool) Dispose() error {
	var err error
	if disposable, ok := t.Sandbox.(interface{ Dispose() error }); ok {
		err = disposable.Dispose()
	}
	t.Sandbox = nil
	return err
}
