package remote

import (
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/compact"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/file_history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	"github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestRestoreSessionResetsPerSessionState(t *testing.T) {
	wd := t.TempDir()
	s := newPendingServer()
	s.conv = conversation.NewManager()
	s.conv.AddUserMessage("stale transcript")
	s.defaultTools = tools.CreateDefaultToolsWithWorkDir(wd)
	s.fileHistory = file_history.New("old-session")
	s.defaultTools.EditFile.FileHistory = s.fileHistory
	s.defaultTools.WriteFile.FileHistory = s.fileHistory

	oldStore, err := todo.NewStore("old-session")
	if err != nil {
		t.Fatal(err)
	}
	s.todoList, err = todo.NewTaskList(oldStore)
	if err != nil {
		t.Fatal(err)
	}

	ag := &agent.Agent{
		Checker:        permissions.NewChecker(permissions.NewPathSandbox(wd, true), permissions.NewRuleEngine(wd), permissions.ModeDefault),
		FileHistory:    s.fileHistory,
		FileStateCache: tools.NewFileStateCache(),
		RecoveryState:  compact.NewRecoveryState(),
	}
	ag.SetSessionID("old-session")
	ag.ActivateSkill("demo", "body")
	ag.Checker.SetPlanFilePath(wd + "/plan.md")
	ag.SetToolFilter(func(string) bool { return false })
	s.ag = ag

	oldHistory := s.fileHistory
	oldCache := ag.FileStateCache
	oldRecovery := ag.RecoveryState

	if _, err := s.restoreSession("new-session", []conversation.Message{{Role: "user", Content: "restored transcript"}}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}

	if s.sessionID != "new-session" || ag.SessionID != "new-session" {
		t.Fatalf("session id not rotated: server=%q agent=%q", s.sessionID, ag.SessionID)
	}
	if messages := s.conv.GetMessages(); len(messages) != 1 || messages[0].Content != "restored transcript" {
		t.Fatalf("conversation was not replaced with replay: %#v", messages)
	}
	if s.fileHistory == oldHistory {
		t.Fatal("file history was not recreated")
	}
	if ag.FileHistory != s.fileHistory || s.defaultTools.EditFile.FileHistory != s.fileHistory || s.defaultTools.WriteFile.FileHistory != s.fileHistory {
		t.Fatal("file history was not rebound to the agent and edit/write tools")
	}
	if ag.FileStateCache == nil || ag.FileStateCache == oldCache {
		t.Fatal("file state cache was not reset")
	}
	if ag.RecoveryState == nil || ag.RecoveryState == oldRecovery {
		t.Fatal("recovery state was not reset")
	}
	if len(ag.GetActiveSkills()) != 0 {
		t.Fatalf("active skills were not cleared: %v", ag.GetActiveSkills())
	}
	if ag.Checker.CurrentPlanPath() != "" {
		t.Fatalf("plan file path was not cleared: %q", ag.Checker.CurrentPlanPath())
	}
	if ag.ToolNameFilter != nil {
		t.Fatal("tool filter was not reset to the coordinator base (nil when coordinator mode is off)")
	}
	if got := s.todoList.BoardID(); got != "private:new-session" {
		t.Fatalf("task list store not switched: %q", got)
	}
}

func TestReplaceSessionRefreshesActivityAfterClear(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	defer s.Stop()
	s.defaultTools = tools.CreateDefaultToolsWithWorkDir(mustGetwd())
	s.taskMgr = subagent.NewTaskManager()
	s.teamMgr = teams.NewTeamManager(mustGetwd())
	var err error
	s.todoList, err = todo.NewTaskList(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.attachActivityBridge()
	client := dialClient(t, s)
	for range 2 {
		if err := s.replaceSession(mustGetwd(), s.clearConversation); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"connected", "clear", "subagents", "background_tasks", "todo_update"} {
			if got := readJSON(t, client); got["type"] != want {
				t.Fatalf("want %s, got %v", want, got)
			}
		}
	}
	s.stopActivityBridge()
	if err := s.clearConversation(); err != nil {
		t.Fatal(err)
	}
	s.send(wsMessage{Type: "done"})
	if got := readJSON(t, client); got["type"] != "done" {
		t.Fatal(got)
	}
}

func TestMcpAppUsesSessionFilterAcrossCoordinatorTransitions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	s := newPendingServer()
	s.teamMgr = teams.NewTeamManager(t.TempDir())
	s.teamMgr.SetCoordinatorMode(true)
	s.ag = &agent.Agent{}
	s.SetToolFilter(func(name string) bool { return name != "blocked" })
	check := func(active bool) {
		t.Helper()
		filter := s.mcpAppHandle().ToolFilter
		if filter == nil || !filter("mcp__demo__read") || filter("blocked") {
			t.Fatal("MCP App must retain session permissions")
		}
		if s.ag.ToolNameFilter("mcp__demo__read") == active || s.ag.ToolNameFilter("blocked") {
			t.Fatal("leader must follow both coordinator and session restrictions")
		}
	}
	check(false)
	if _, err := s.teamMgr.CreateTeam("demo", "", ""); err != nil {
		t.Fatal(err)
	}
	check(true)
	s.teamMgr.DeleteTeam("demo")
	check(false)
}
