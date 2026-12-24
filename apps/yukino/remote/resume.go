package remote

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func (s *Server) replayMessage(msg conversation.Message) {
	text := msg.Content
	if len(msg.ContentBlocks) > 0 {
		text = utils.ContentToText(msg.ContentBlocks)
	}
	text = utils.DisplayMessage(text)
	if text == "" {
		return
	}
	kind := "replay_assistant"
	if msg.Role == "user" {
		kind = "replay_user"
	}
	s.send(wsMessage{Type: kind, Data: map[string]string{"content": text}})
}

func (s *Server) handleResume(ctx context.Context, args string) {
	wd, _ := os.Getwd()
	if s.ag != nil {
		wd = s.ag.CurrentCwd()
	}
	fail := func(err error) {
		s.send(wsMessage{Type: "error", Data: map[string]string{"message": err.Error()}})
		s.send(wsMessage{Type: "command_done", Data: nil})
	}
	cmd, err := session.ParseResumeCommand(args)
	if err != nil {
		fail(err)
		return
	}
	if cmd.Action == "picker" {
		opts := session.SessionFilterOptions{Cwd: wd, Query: cmd.Query, AllProjects: cmd.AllProjects, IncludeArchived: cmd.IncludeArchived}
		filtered, err := session.FilterProjectSessions(session.PickerSessions(opts), opts)
		if err != nil {
			fail(err)
			return
		}
		if len(filtered) == 0 {
			s.send(wsMessage{Type: "system", Data: map[string]string{"message": "No previous sessions found."}})
			s.send(wsMessage{Type: "command_done", Data: nil})
			return
		}
		list := filtered
		if len(list) > SessionListLimit {
			list = list[:SessionListLimit]
		}
		out := make([]map[string]any, 0, len(list))
		for _, sess := range list {
			var lastUser, name any
			if sess.Name != "" {
				name = sess.Name
			}
			if sess.LastUserMessageTime != nil {
				lastUser = sess.LastUserMessageTime.UTC().Format("2006-01-02T15:04:05.000Z")
			}
			out = append(out, map[string]any{
				"id":           sess.ID,
				"firstMessage": sess.FirstMessage,
				"name":         name, "cwd": sess.Cwd, "projectKey": sess.ProjectKey, "tags": append([]string{}, sess.Tags...), "archived": sess.Archived,
				"messageCount":        sess.MessageCount,
				"lastUserMessageTime": lastUser,
			})
		}
		s.send(wsMessage{Type: "session_list", Data: map[string]any{"sessions": out}})
		s.send(wsMessage{Type: "command_done", Data: nil})
		return
	}

	target := &cmd.Target
	if idx, err := strconv.Atoi(target.ID); err == nil && idx >= 1 && target.ID[0] != '+' {
		cwd := wd
		if target.Cwd != "" {
			cwd = target.Cwd
		}
		if sessions := session.ListSessions(cwd); idx <= len(sessions) {
			target.ID = sessions[idx-1].ID
		}
	}
	if target.Cwd != "" || target.Destination != "" || target.Copy {
		s.resumeCrossProject(ctx, cmd, wd)
		return
	}
	s.resumeSaved(ctx, wd, target.ID)
}

func (s *Server) resumeSaved(ctx context.Context, wd, targetID string) {
	if err := s.loadSession(ctx, wd, targetID); err != nil {
		s.send(wsMessage{Type: "command_done"})
		s.send(wsMessage{Type: "error", Data: map[string]string{"message": err.Error()}})
		return
	}
	s.send(wsMessage{Type: "command_done"})
}

func (s *Server) loadSession(ctx context.Context, wd, targetID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	msgs, err := code_mode.LoadForResume(wd, targetID, true)
	if err != nil {
		return err
	}
	if msgs == nil {
		return session.ErrSessionNotFound
	}
	replay, err := session.RebuildFromSession(msgs, false)
	if err != nil {
		return err
	}
	state := session.LatestRuntimeState(msgs)
	var provider *config.ProviderConfig
	var client llm.Client
	if state != nil && !s.Invocation.ExplicitProvider {
		provider, err = bootstrap.ResolveSessionProvider(state, s.providers, s.activeProvider())
		if err != nil {
			return err
		}
		client, err = s.newProviderClient(provider)
		if err != nil {
			return err
		}
	}
	if s.taskMgr != nil {
		if err := s.taskMgr.StopAll(ctx); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.stopMemoryTasks()

	var dropped []string
	if err := s.replaceSession(wd, func() error {
		var err error
		dropped, err = s.restoreSession(targetID, replay, state, provider, client)
		return err
	}); err != nil {
		return err
	}
	for _, msg := range replay {
		s.replayMessage(msg)
	}

	if len(dropped) > 0 {
		s.send(wsMessage{Type: "system", Data: map[string]string{"message": "Unavailable historical tool declarations: " + strings.Join(dropped, ", ")}})
	}
	restored := fmt.Sprintf("Session %s restored (%d messages).", targetID, len(replay))
	s.send(wsMessage{Type: "system", Data: map[string]string{"message": restored}})
	return nil
}

func (s *Server) resumeCrossProject(ctx context.Context, cmd *session.ResumeCommand, wd string) {
	fail := func(err error) {
		s.send(wsMessage{Type: "error", Data: map[string]string{"message": err.Error()}})
		s.send(wsMessage{Type: "command_done", Data: nil})
	}
	prepared, err := session.PrepareHostResume(wd, cmd.Target)
	if err != nil {
		fail(err)
		return
	}
	if prepared.Copy {
		answer, err := s.askQuestion(ctx, ordinaryQuestion, tools.ChoiceQuestion(prepared.CopyQuestion(), []string{"copy", "cancel"}, false))
		if err != nil {
			fail(err)
			return
		}
		if answer != "copy" {
			s.send(wsMessage{Type: "system", Data: map[string]string{"message": "Session restoration canceled; source preserved."}})
			s.send(wsMessage{Type: "command_done"})
			return
		}
	}
	if ctx.Err() != nil {
		fail(ctx.Err())
		return
	}
	restored, err := session.RestoreCopy(prepared)
	if err != nil {
		fail(err)
		return
	}
	s.resumeSaved(ctx, restored.Cwd, restored.ID)
}

func (s *Server) toolSources() func(tools.Tool) string {
	var authorized *project.AuthorizedProject
	if s.resolvedProject != nil {
		authorized = s.resolvedProject.Project.Authorized()
	}
	return bootstrap.ToolSources(s.mcpConfigs, authorized)
}

func (s *Server) saveRuntimeState() error {
	provider := s.activeProvider()
	if provider == nil || s.ag == nil || s.conv.HasPendingToolResults() {
		return nil
	}
	snapshot := bootstrap.RuntimeSnapshot{Provider: provider, Client: s.client, Registry: s.registry, Sources: s.toolSources()}
	return snapshot.Save(s.ag.CurrentCwd(), s.sessionID, &s.lastState)
}

func (s *Server) restoreSession(targetID string, replay []conversation.Message, state *session.RuntimeState, provider *config.ProviderConfig, client llm.Client) ([]string, error) {
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	if err := s.rotateSessionState(targetID); err != nil {
		return nil, err
	}
	if provider != nil {
		s.provider = provider
		s.bindProviderClient(provider, client)
	}
	var dropped []string
	if state != nil {
		dropped = s.registry.RestoreDeclarations(state, s.toolSources(), s.Invocation.Policy.Explicit())
		s.lastState = state
	}
	s.conv.AppendMessages(replay)
	return dropped, nil
}
