package yukino

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/google/uuid"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/workflow"
)

// Handlers implements rpc.Host: the command surface the RPC transport drives.
// Commands without a handler are reported as unsupported_command by the server.
func (s *AgentSession) Handlers() map[string]rpc.Handler {
	s.handlersOnce.Do(func() { s.handlers = s.buildHandlers() })
	return s.handlers
}

func (s *AgentSession) buildHandlers() map[string]rpc.Handler {
	handlers := map[string]rpc.Handler{
		"get_state": func(args map[string]any) (any, error) {
			return map[string]any{
				"initialized": true,
				"sessionId":   s.SessionID(),
				"cwd":         s.cwd,
				"busy":        s.IsBusy(),
				"status":      s.GetStatus(),
			}, nil
		},
		"prompt": func(args map[string]any) (any, error) {
			text := str(args, "text")
			if s.IsBusy() && args["delivery"] != nil {
				return s.enqueue(args, args["delivery"] == "follow_up")
			}
			attachments, err := inputAttachments(args)
			if err != nil {
				return nil, err
			}
			return s.prompt(s.signal, text, attachments)
		},
		"steer": func(args map[string]any) (any, error) {
			return s.enqueue(args, false)
		},
		"follow_up": func(args map[string]any) (any, error) {
			return s.enqueue(args, true)
		},
		"abort": func(args map[string]any) (any, error) {
			scope := str(args, "scope")
			if scope == "task" {
				_, err := s.taskMgr.Stop(str(args, "taskId"))
				return nil, err
			}
			s.transfers.Invalidate()
			err := s.Abort()
			if scope == "session" {
				s.queue(true)
				s.queueChanged()
				err = errors.Join(err, s.taskMgr.StopAll(context.Background()))
			}
			return nil, err
		},
		"get_messages": func(args map[string]any) (any, error) {
			return s.conv.SessionSnapshot()
		},
		"get_tasks": func(args map[string]any) (any, error) {
			return map[string]any{"list": s.taskMgr.List()}, nil
		},
		"stop_task": func(args map[string]any) (any, error) {
			_, err := s.taskMgr.Stop(str(args, "taskId"))
			return nil, err
		},
		"get_workflows": func(args map[string]any) (any, error) {
			service := workflow.GetWorkflowService(s.registry)
			if service == nil {
				return map[string]any{"list": []any{}}, nil
			}
			return map[string]any{"list": service.Store.GetSnapshot()}, nil
		},
		"stop_workflow": func(args map[string]any) (any, error) {
			service := workflow.GetWorkflowService(s.registry)
			if service == nil {
				return nil, errors.New("workflow is not enabled")
			}
			_, err := service.Kill(str(args, "runId"))
			return nil, err
		},
		"name_session": func(args map[string]any) (any, error) {
			name := str(args, "name")
			if !s.persist {
				return nil, errors.New("session is not persistent")
			}
			return nil, session.UpdateMetadata(s.cwd, s.SessionID(), session.MetadataUpdate{Name: &name})
		},
		"set_metadata": func(args map[string]any) (any, error) {
			if !s.persist {
				return nil, errors.New("session is not persistent")
			}
			var update session.MetadataUpdate
			if name, ok := args["name"].(string); ok {
				update.Name = &name
			}
			if tags, ok := args["tags"].([]any); ok {
				update.Tags = make([]string, len(tags))
				for i, tag := range tags {
					update.Tags[i], _ = tag.(string)
				}
			}
			if archived, ok := args["archived"].(bool); ok {
				update.Archived = &archived
			}
			return nil, session.UpdateMetadata(s.cwd, s.SessionID(), update)
		},
		"diagnostics": func(args map[string]any) (any, error) {
			m, err := session.Open(s.cwd, s.SessionID())
			if err != nil {
				return nil, err
			}
			includeTranscript, _ := args["includeTranscript"].(bool)
			content, err := session.BuildLocalDiagnostics(m.Document(), session.DiagnosticsOptions{IncludeTranscript: includeTranscript})
			if err != nil {
				return nil, err
			}
			return map[string]any{"diagnostics": content}, nil
		},
		"export_session_begin": s.transfers.BeginExport,
		"import_session_begin": s.transfers.BeginImport,
		"read_transfer_chunk":  s.transfers.Read,
		"write_transfer_chunk": s.transfers.WriteChunk,
		"finish_transfer":      s.transfers.Finish,
		"cancel_transfer":      s.transfers.Cancel,
	}
	maps.Copy(handlers, s.runtimeHandlers())
	maps.Copy(handlers, s.sessionHandlers())
	for command, name := range mcpCommands {
		handlers[command] = func(args map[string]any) (any, error) {
			return s.manageMCP(command, name, args)
		}
	}
	handlers["get_mcp"] = func(map[string]any) (any, error) {
		connected := append([]string{}, s.mcpMgr.ConnectedServers()...)
		return map[string]any{"connectedServers": connected, "servers": s.mcpMgr.States()}, nil
	}
	exclusive := []string{"reload", "new_session", "switch_session", "resume_session", "fork", "clone", "navigate", "import_session", "compact", "bash"}
	for name := range mcpCommands {
		exclusive = append(exclusive, name)
	}
	for _, name := range exclusive {
		handler := handlers[name]
		handlers[name] = func(args map[string]any) (any, error) {
			ctx, end, err := s.beginRun(s.signal, 0)
			if err != nil {
				return nil, err
			}
			defer end()
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return handler(args)
		}
	}
	return handlers
}

func str(args map[string]any, key string) string { v, _ := args[key].(string); return v }

func inputAttachments(args map[string]any) ([]map[string]any, error) {
	if args["attachments"] == nil {
		return nil, nil
	}
	raw, ok := args["attachments"].([]any)
	if !ok {
		return nil, errors.New("invalid prompt attachments")
	}
	return normalizeAttachments(raw)
}

func normalizeAttachments[T any](raw []T) ([]map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	attachments := make([]map[string]any, len(raw))
	for i, item := range raw {
		block := conversation.NormalizeToolResultContentBlock(item)
		switch block["type"] {
		case "text", "image", "document":
			attachments[i] = block
		default:
			return nil, errors.New("invalid prompt attachment")
		}
	}
	return attachments, nil
}
func (s *AgentSession) enqueue(args map[string]any, followUp bool) (any, error) {
	attachments, err := inputAttachments(args)
	if err != nil {
		return nil, err
	}
	text := str(args, "text")
	size, err := inputSize(text, attachments)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	ag := s.activeAgent
	if !s.prompting || s.runContext == nil || s.runContext.Err() != nil || !s.IsBusy() {
		s.mu.Unlock()
		return nil, errors.New("no active run to steer")
	}
	if len(s.inputSizes) >= maxQueueEntries || s.inputBytes+size > maxQueueBytes {
		s.mu.Unlock()
		return nil, errors.New("session input queue full")
	}
	var input history.InputEntry
	if s.persist {
		input, err = history.RecordInput(history.InputOptions{Cwd: s.cwd, SessionID: &s.sessionID, Source: s.inputSource, Text: text})
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}
	} else {
		input = history.InputEntry{ID: uuid.NewString(), Text: text, Timestamp: time.Now().UnixMilli()}
	}
	entry, err := ag.QueueInput(text, &input, attachments, followUp)
	if err == nil && entry != nil {
		s.inputSizes[entry.ID] = size
		s.inputBytes += size
	}
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	id := ""
	if entry != nil {
		id = entry.ID
	}
	s.queueChanged()
	return map[string]any{"inputId": id}, nil
}

func (s *AgentSession) replaceSession(id string, messages []conversation.Message, restore runtimeRestore) (any, error) {
	s.mu.Lock()
	if s.IsDisposed() {
		s.mu.Unlock()
		return nil, ErrSessionDisposed
	}
	if s.taskMgr.HasRunning() {
		s.mu.Unlock()
		return nil, ErrSessionBusy
	}
	previous := s.sessionID
	taskSession := ""
	bindTodos := s.todos.Reset
	if s.persist {
		taskSession = id
		store, err := todo.NewStore(id)
		if err == nil {
			bindTodos, err = s.todos.PrepareStore(store)
		}
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}
	}
	notifyTasks, err := s.taskMgr.BindSession(taskSession)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	bindTodos()
	s.sessionID = id
	s.applyRuntime(restore)
	s.goalManager = s.newGoalManager(id)
	s.conv.Reset()
	s.conv.AppendMessages(messages)
	s.resetAgent()
	err = s.saveRuntimeState()
	s.mu.Unlock()
	notifyTasks()
	if err != nil {
		return nil, err
	}
	s.publish("session_changed", map[string]any{"previousSessionId": previous, "cwd": s.cwd})
	return map[string]any{"sessionId": id, "cwd": s.cwd}, nil
}

// GetStatus returns the runtime cache/status surface for get_state and remote.
func (s *AgentSession) GetStatus() llm.RuntimeStatus {
	return s.agent().GetCacheStatus()
}
