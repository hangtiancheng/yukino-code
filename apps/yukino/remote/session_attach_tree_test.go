package remote

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func readType(t *testing.T, client *websocket.Conn, want string) map[string]any {
	t.Helper()
	// Integration reads can lag behind heavy parallel packages (image codecs); allow headroom.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		_ = client.SetReadDeadline(time.Now().Add(10 * time.Second))
		var msg map[string]any
		if err := client.ReadJSON(&msg); err != nil {
			t.Fatalf("read %s: %v", want, err)
		}
		if msg["type"] == want {
			return msg
		}
	}
	t.Fatalf("did not receive %s", want)
	return nil
}

func seedSession(t *testing.T, cwd, id string) {
	t.Helper()
	input, err := history.RecordInput(history.InputOptions{Cwd: cwd, SessionID: &id, Source: "cli", Text: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.SaveUserMessage(cwd, id, input, session.Message{Role: "user", Content: "hello"}); err != nil {
		t.Fatal(err)
	}
	if err := session.SaveMessage(cwd, id, session.Message{Role: "assistant", Content: "world"}); err != nil {
		t.Fatal(err)
	}
}

func TestResumeCrossProjectDestinationRejected(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	_, client := dialPair(t, s)
	wd := mustGetwd()
	cmd := &session.ResumeCommand{Action: "resume", Target: session.ResumeTargetPayload{ID: session.NewID(), Cwd: wd, Destination: t.TempDir()}}
	s.resumeCrossProject(context.Background(), cmd, wd)
	msg := readType(t, client, "error")
	if !strings.Contains(msg["data"].(map[string]any)["message"].(string), "destination project") {
		t.Fatalf("error = %#v", msg)
	}
	readType(t, client, "command_done")
}

func TestResumeCrossProjectCopy(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	_, client := dialPair(t, s)
	wd := mustGetwd()
	s.defaultTools = tools.CreateDefaultToolsWithWorkDir(wd)
	sourceCwd := t.TempDir()
	srcID := session.NewID()
	seedSession(t, sourceCwd, srcID)
	cmd := &session.ResumeCommand{Action: "resume", Target: session.ResumeTargetPayload{ID: srcID, Cwd: sourceCwd}}
	done := make(chan struct{})
	go func() {
		s.resumeCrossProject(context.Background(), cmd, wd)
		close(done)
	}()
	ask := readType(t, client, "ask_user")
	payload := ask["data"].(map[string]any)
	if payload["purpose"] != "question" {
		t.Fatal(payload)
	}
	id := payload["id"].(string)
	questions := payload["questions"].([]any)
	question := questions[0].(map[string]any)["question"].(string)
	s.handleAskUserResponse(askUserResponseData{ID: id, Answers: map[string]string{question: "copy"}})
	connected := readType(t, client, "connected")
	newID := connected["data"].(map[string]any)["session"].(string)
	if newID == srcID {
		t.Fatal("copy should create a fresh session identity")
	}
	readType(t, client, "system")
	readType(t, client, "command_done")
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("resumeCrossProject did not finish")
	}
	if s.sessionID != newID {
		t.Fatalf("server session = %q want %q", s.sessionID, newID)
	}
	if _, err := session.LoadSession(wd, newID); err != nil {
		t.Fatalf("copied session not persisted in destination: %v", err)
	}
	if _, err := session.LoadSession(sourceCwd, srcID); err != nil {
		t.Fatalf("source session should be preserved: %v", err)
	}
}

func TestResumeCrossProjectCancel(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	_, client := dialPair(t, s)
	wd := mustGetwd()
	s.defaultTools = tools.CreateDefaultToolsWithWorkDir(wd)
	sourceCwd := t.TempDir()
	srcID := session.NewID()
	seedSession(t, sourceCwd, srcID)
	cmd := &session.ResumeCommand{Action: "resume", Target: session.ResumeTargetPayload{ID: srcID, Cwd: sourceCwd}}
	go s.resumeCrossProject(context.Background(), cmd, wd)
	ask := readType(t, client, "ask_user")
	payload := ask["data"].(map[string]any)
	question := payload["questions"].([]any)[0].(map[string]any)["question"].(string)
	s.handleAskUserResponse(askUserResponseData{ID: payload["id"].(string), Answers: map[string]string{question: "cancel"}})
	msg := readType(t, client, "system")
	if msg["data"].(map[string]any)["message"] != "Session restoration canceled; source preserved." {
		t.Fatalf("error = %#v", msg)
	}
	readType(t, client, "command_done")
}

func TestTreeCommandShowAndLabel(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	_, client := dialPair(t, s)
	wd := mustGetwd()
	seedSession(t, wd, s.sessionID)
	s.handleTreeCommand(context.Background(), "")
	tree := readType(t, client, "session_tree")
	data := tree["data"].(map[string]any)
	rows := data["rows"].([]any)
	if len(rows) < 2 {
		t.Fatalf("rows = %#v", rows)
	}
	readType(t, client, "command_done")
	entries, err := session.Open(wd, s.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	first := entries.Document().Entries[0].EntryID
	s.handleTreeCommand(context.Background(), "label "+first+" milestone")
	readType(t, client, "session_tree")
	readType(t, client, "command_done")
	reopened, err := session.Open(wd, s.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Document().Labels[first] != "milestone" {
		t.Fatalf("label not persisted: %#v", reopened.Document().Labels)
	}
}

func TestTreeCommandFoldAndInvalid(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	_, client := dialPair(t, s)
	wd := mustGetwd()
	seedSession(t, wd, s.sessionID)
	s.handleTreeCommand(context.Background(), "go")
	msg := readType(t, client, "error")
	if !strings.Contains(msg["data"].(map[string]any)["message"].(string), "Usage") {
		t.Fatalf("expected go usage error, got %#v", msg)
	}
	readType(t, client, "command_done")
}

type deferredSessionTool struct{ tools.ReadFileTool }

func (*deferredSessionTool) Name() string      { return "mcp__repo__read" }
func (*deferredSessionTool) ShouldDefer() bool { return true }

func TestResumeAfterPlanAndDiscovery(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	wd := mustGetwd()
	s.defaultTools = tools.CreateDefaultToolsWithWorkDir(wd)
	s.registry = s.defaultTools.Registry
	s.ag.Registry = s.registry
	s.providers[0].BaseURL = "https://local.invalid/v1"
	s.providers[0].APIKey = "fixture"
	id := s.sessionID
	seedSession(t, wd, id)
	deferred := &deferredSessionTool{}
	s.registry.Register(deferred)
	s.registry.SetLoadingMode(tools.McpLoadingNative)
	s.registry.SetPolicy(tools.ToolPolicy{Exclude: map[string]bool{"WriteFile": true}})
	initial, err := s.registry.SnapshotDeclarations(s.toolSources())
	if err != nil {
		t.Fatal(err)
	}
	plan := subagent.FilterToolsForAgent(s.registry, []string{deferred.Name()}, nil, false, "plan")
	if plan.Get("Bash") != nil || plan.Dispose() != nil {
		t.Fatal("invalid plan registry")
	}
	s.registry.MarkDiscovered(deferred.Name())
	s.SetToolFilter(func(name string) bool { return name != "Bash" })
	if err := s.saveRuntimeState(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(initial, s.lastState.Tools) {
		t.Fatal("the turn changed the saved tool declarations")
	}
	if s.ag.ToolNameFilter("Bash") {
		t.Fatal("capture changed the live filter")
	}
	s.registry.SetPolicy(tools.ToolPolicy{})
	if err := s.loadSession(t.Context(), wd, id); err != nil {
		t.Fatal(err)
	}
	if s.registry.Get("Bash") == nil || !s.registry.IsDiscovered(deferred.Name()) || s.registry.Get("WriteFile") != nil {
		t.Fatalf("Bash available=%t, MCP discovered=%t, WriteFile available=%t", s.registry.Get("Bash") != nil, s.registry.IsDiscovered(deferred.Name()), s.registry.Get("WriteFile") != nil)
	}
}

func TestResumeRuntimeState(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	wd := mustGetwd()
	s.defaultTools = tools.CreateDefaultToolsWithWorkDir(wd)
	s.registry = s.defaultTools.Registry
	s.ag.Registry = s.registry
	s.providers[0].BaseURL = "https://local.invalid/v1"
	s.providers[0].APIKey = "fixture"
	s.providers[0].Model = "saved"
	seedSession(t, wd, s.sessionID)
	s.registry.SetPolicy(tools.ToolPolicy{Allow: map[string]bool{"ReadFile": true}})
	if err := s.saveRuntimeState(); err != nil {
		t.Fatal(err)
	}
	id := s.sessionID
	if err := s.clearConversation(); err != nil {
		t.Fatal(err)
	}
	s.registry.SetPolicy(tools.ToolPolicy{})
	s.providers[0].Model = "current"
	s.providers[0].BaseURL = "https://changed.invalid/v1"
	previous := s.sessionID
	if err := s.loadSession(t.Context(), wd, id); err == nil || s.sessionID != previous || s.registry.Get("Bash") == nil {
		t.Fatal("unavailable provider changed active session", err)
	}
	s.providers[0].BaseURL = "https://local.invalid/v1"
	if err := s.loadSession(t.Context(), wd, id); err != nil {
		t.Fatal(err)
	}
	if s.provider.Model != "saved" || s.registry.Get("Bash") != nil || s.registry.Get("ReadFile") == nil || s.sessionID != id {
		t.Fatal(s.provider.Model, s.registry.ListTools())
	}
	if err := s.clearConversation(); err != nil || s.registry.Get("Bash") == nil {
		t.Fatal("new session inherited restored restrictions", err)
	}
	s.Invocation.ExplicitProvider = true
	s.provider.Model = "override"
	if err := s.loadSession(t.Context(), wd, id); err != nil {
		t.Fatal(err)
	}
	if s.provider.Model != "override" || s.registry.Get("Bash") != nil || s.registry.Get("ReadFile") == nil {
		t.Fatal("provider override changed the restored tool scope")
	}
}

func TestResumeReportsSchemaChange(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	_, client := dialPair(t, s)
	wd := mustGetwd()
	s.defaultTools = tools.CreateDefaultToolsWithWorkDir(wd)
	s.registry = s.defaultTools.Registry
	s.ag.Registry = s.registry
	s.Invocation.ExplicitProvider = true
	seedSession(t, wd, s.sessionID)
	if err := s.saveRuntimeState(); err != nil {
		t.Fatal(err)
	}
	tools.AttachBackgroundTaskManager(s.registry, subagent.NewTaskManager())
	if err := s.loadSession(t.Context(), wd, s.sessionID); err != nil {
		t.Fatal(err)
	}
	message := readType(t, client, "system")["data"].(map[string]any)["message"]
	if message != "Unavailable historical tool declarations: Bash, PowerShell" || s.registry.Get("Bash") != nil || s.registry.Get("ReadFile") == nil {
		t.Fatal(message)
	}
}

func TestRemoteContextAndReload(t *testing.T) {
	s := newTestServer(t, &stubClient{})
	_, client := dialPair(t, s)
	s.conv.AddUserMessage("older")
	s.conv.AddAssistantMessage("last")
	if got := (skillForkHost{Server: s}).SnapshotParentMessages(1); got != "[assistant] last" || s.SnapshotParentMessages(1) != "[assistant] last" {
		t.Fatal(got)
	}
	s.runSkillFork(t.Context(), "missing", "")
	if msg := readType(t, client, "system"); msg["data"].(map[string]any)["message"] != "Skill not found: missing" {
		t.Fatal(msg)
	}
	readType(t, client, "command_done")
	s.configPath = "test.yaml"
	if err := os.WriteFile(s.configPath, []byte("providers: []\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s.reloadMcpServers(t.Context())
	if msg := readType(t, client, "system"); msg["data"].(map[string]any)["message"] != "MCP config reloaded: no MCP servers are configured." {
		t.Fatal(msg)
	}
}
func TestLogPreviewUTF16(t *testing.T) {
	prefix := strings.Repeat("雪", TextPreviewChars-2) + "🧊"
	if got := preview(prefix, utils.UTF16Len(prefix)); got != prefix {
		t.Fatal(got)
	}
	if got := preview(prefix+"🧊a", utils.UTF16Len(prefix+"🧊a")); got != prefix+"… (+3 chars)" {
		t.Fatal(got)
	}
}
