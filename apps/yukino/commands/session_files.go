package commands

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type SessionFiles struct {
	Context    context.Context
	Agent      *agent.Agent
	Permission tools.PermissionHandler
	Ask        func(context.Context, string, []string, bool) (string, error)
}

func (f *SessionFiles) confirm(question, action string) bool {
	if f == nil || f.Context == nil || f.Ask == nil || f.Context.Err() != nil {
		return false
	}
	answer, err := f.Ask(f.Context, question, []string{action, "cancel"}, false)
	return err == nil && answer == action && f.Context.Err() == nil
}

func (f *SessionFiles) execute(name string, args map[string]any) error {
	if f == nil || f.Context == nil || f.Agent == nil || f.Agent.Registry == nil || f.Agent.Checker == nil {
		return fmt.Errorf("%s unavailable", name)
	}
	a := f.Agent
	ctx := f.Context
	if err := ctx.Err(); err != nil {
		return err
	}
	tool := a.Registry.Get(name)
	if !a.CanInvokeDirect(tool) {
		return fmt.Errorf("%s unavailable", name)
	}
	callID := uuid.NewString()
	check := a.Checker.Check(tool, args)
	switch check.Effect {
	case permissions.Allow:
	case permissions.Ask:
		if f.Permission == nil {
			return errors.New("Permission denied")
		}
		reply := f.Permission(ctx, tools.PermissionRequest{ToolName: name, ToolCallID: callID, Args: args, Desc: check.Reason, RememberPatterns: check.RememberPatterns, Cwd: a.CurrentCwd()})
		if err := ctx.Err(); err != nil {
			return err
		}
		if !a.CanInvokeDirect(tool) {
			return errors.New("Tool authorization revoked")
		}
		switch agent.PermissionResponse(reply) {
		case agent.PermAllow:
		case agent.PermAllowAlways:
			if err := a.Checker.AllowAlways(name, args, check.RememberPatterns); err != nil {
				return err
			}
		default:
			return errors.New("Permission denied")
		}
	default:
		return fmt.Errorf("Permission denied: %s", check.Reason)
	}
	validate := func(string, map[string]any) *tools.ToolResult {
		if !a.CanInvokeDirect(tool) || a.Checker.Check(tool, args).Effect == permissions.Deny {
			return &tools.ToolResult{IsError: true, Output: "Tool authorization revoked"}
		}
		return nil
	}
	if blocked := validate(name, args); blocked != nil {
		return errors.New(blocked.Output)
	}
	execution := tools.ExecutionContext{WorkDir: a.CurrentCwd(), SessionID: a.SessionID, ToolCallID: callID, FileStateCache: a.FileStateCache, FileHistory: a.FileHistory, RequestPermission: f.Permission, CheckPermission: validate}
	result := tool.Execute(tools.WithExecutionContext(ctx, execution), args)
	if result.IsError {
		return errors.New(result.Output)
	}
	return ctx.Err()
}

func (f *SessionFiles) read(path string) error {
	return f.execute("ReadFile", map[string]any{"file_path": path})
}

func (f *SessionFiles) write(path, content string) error {
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("Destination must be a regular file")
		}
		if !f.confirm("Overwrite "+path+"?", "overwrite") {
			return errors.New("Overwrite canceled")
		}
		if err := f.read(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return f.execute("WriteFile", map[string]any{"file_path": path, "content": content})
}
