package sdk

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/compact"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation/user_bash"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func (s *Session) compact(args map[string]any) (any, error) {
	ag := s.agent()
	ag.Cache.Invalidate("compaction")
	schemas := s.registry.FilteredSchemas(ag.Protocol, ag.ToolNameFilter)
	names := make([]string, 0, len(schemas))
	for _, schema := range schemas {
		if name := tools.SchemaName(schema); name != "" {
			names = append(names, name)
		}
	}
	result, err := compact.ForceCompact(s.runContext, s.conv, s.client, ag.RecoveryState, names, schemas, str(args, "instructions"))
	if err != nil {
		return nil, err
	}
	if b := result.Boundary; s.persist && b != nil {
		if err = session.SaveCompactBoundary(s.cwd, s.sessionID, *b); err != nil {
			return nil, err
		}
	}
	return map[string]any{"compacted": result.Compacted, "message": result.Message}, nil
}

func (s *Session) bash(args map[string]any) (any, error) {
	tool, ok := s.registry.Get("Bash").(*tools.BashTool)
	if !ok {
		return nil, errors.New("Bash is excluded from this session")
	}
	command, excluded := str(args, "command"), args["excludeFromContext"] == true
	ctx := s.runContext
	toolID := uuid.NewString()
	input := map[string]any{"command": command}
	if err := s.authorize("Bash", toolID, input, s.checker.Check(tool, input)); err != nil {
		return nil, err
	}
	execution := tools.ExecutionContext{ToolCallID: toolID, WorkDir: s.cwd, TaskManager: s.taskMgr, Worktrees: s.checker}
	if s.persist {
		execution.SessionID = s.sessionID
	}
	started := time.Now()
	s.publish("tool_use", map[string]any{"toolId": toolID, "toolName": "Bash", "args": input})
	result := user_bash.Execute(tools.WithExecutionContext(ctx, execution), tool, command, excluded)
	status := "completed"
	if result.IsError {
		status = "failed"
	}
	if ctx.Err() != nil {
		status = "stopped"
	}
	recorded := conversation.UserBashResult{Command: command, Output: result.Output, IsError: result.IsError, Elapsed: time.Since(started).Seconds(), Status: status, ExcludeFromContext: excluded}
	s.publish("tool_result", map[string]any{"toolId": toolID, "toolName": "Bash", "output": result.Output, "isError": result.IsError})
	msg := session.Message{Role: "user", Content: conversation.UserBashContext(recorded), UserBash: &recorded}
	if s.persist {
		prefix := conversation.UserBashPrefix
		if excluded {
			prefix = conversation.UserBashExcludedPrefix
		}
		entry, err := history.RecordInput(history.InputOptions{Cwd: s.cwd, SessionID: &s.sessionID, Source: "rpc", Text: prefix + command})
		if err != nil {
			return nil, err
		}
		msg, err = session.SaveUserMessage(s.cwd, s.sessionID, entry, msg)
		if err != nil {
			return nil, err
		}
	}
	if !excluded {
		s.conv.AppendMessages([]conversation.Message{msg.ToConversation()})
	}
	return recorded, nil
}

func (s *Session) authorize(name, toolID string, input map[string]any, decision permissions.Decision) error {
	if !s.toolAllowed(name) {
		return errors.New("tool excluded")
	}
	ctx := s.runContext
	if s.engine != nil {
		if rejected, reason := s.engine.FirePreToolHooks(name, input, hooks.HookRuntimeOptions{Cwd: s.cwd, Abort: ctx}); rejected {
			return errors.New("Rejected by hook: " + reason)
		}
	}
	switch decision.Effect {
	case permissions.Allow:
		return ctx.Err()
	case permissions.Ask:
		response := make(chan agent.PermissionReply, 1)
		s.handlePermission(ctx, agent.PermissionRequestEvent{ToolID: toolID, ToolName: name, Args: input, Decision: decision, ResponseCh: response})
		select {
		case reply := <-response:
			if reply.Response == agent.PermAllowAlways {
				return s.checker.AllowAlways(name, input, decision.RememberPatterns)
			}
			if reply.Response == agent.PermAllow {
				return ctx.Err()
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return errors.New("permission denied")
}
