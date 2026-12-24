package tests_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/file_history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
	"github.com/hangtiancheng/yukino-code/apps/yukino/todo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestStorageInterop(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check-storage with workspace dependencies installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TSX_TSCONFIG_PATH", "../../../packages/yukino/tsconfig.json")
	defer storage.CloseDatabase()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cwd, err := os.Getwd()
	check(err)
	id := "bridge"
	command := "a<\"&"
	input, err := history.RecordInput(history.InputOptions{Cwd: cwd, SessionID: &id, Text: "from Go", CommandName: &command, Source: "sdk"})
	check(err)
	_, err = session.SaveUserMessage(cwd, id, input, session.Message{Content: input.Text})
	check(err)
	label := "跨平台"
	check(session.UpdateMetadata(cwd, id, session.MetadataUpdate{Name: &label, Tags: []string{"go"}}))
	leaf, err := session.ActiveLeaf(session.SessionFilePath(cwd, id))
	check(err)
	path := filepath.Join(home, "sample.txt")
	check(os.WriteFile(path, []byte("v1"), 0600))
	files := file_history.New(id)
	files.TrackEdit(path)
	check(files.MakeSnapshot(leaf, input.Text))
	check(os.WriteFile(path, []byte("v2"), 0600))
	check(session.SaveMessage(cwd, id, session.Message{Role: "assistant", Timestamp: 123, ToolUses: []session.ToolUseRecord{{ToolUseID: "call1", ToolName: "ReadFile"}}}))
	check(session.SaveMessage(cwd, id, session.Message{Role: "user", Timestamp: 124, ToolResults: []session.ToolResultRecord{{ToolUseID: "call1", Content: "result"}}}))
	store, err := todo.NewStore(id)
	check(err)
	list, err := todo.NewTaskList(store)
	check(err)
	_, err = list.Write(map[string]any{"todos": []any{map[string]any{"subject": "bridge test"}}})
	check(err)
	mailbox := teams.NewFileMailBox(home)
	check(mailbox.Send("bob", teams.NewFileMailMessage("alice", "from Go")))
	grant, err := project.NewTrust(cwd, strings.Repeat("a", 64))
	check(err)
	check(grant.Grant())
	tokens, err := mcp.NewTokenStore(home, "interop<&>")
	check(err)
	check(tokens.Write(mcp.StoredCredentials{Binding: "interop<&>", Tokens: &mcp.OAuthTokens{AccessToken: "synthetic", TokenType: "Bearer"}}))
	codePath := session.SessionFilePath(cwd, "code")
	check(session.SaveMessage(cwd, "code", session.Message{Role: "assistant", Timestamp: 1, ToolUses: []session.ToolUseRecord{{ToolUseID: "go-call", ToolName: "CodeMode"}}}))
	invoke := func(callID, code string) tools.ToolResult {
		ctx := tools.WithExecutionContext(t.Context(), tools.ExecutionContext{ToolCallID: callID, SessionID: "code"})
		ctx = code_mode.WithHost(ctx, code_mode.Host{Path: codePath, Tools: []code_mode.Declaration{{Name: "Echo", Description: "echo", Schema: map[string]any{"name": "Echo", "input_schema": map[string]any{"type": "object"}}}}, Execute: func(_ context.Context, calls []code_mode.Call) []code_mode.Delivery {
			return []code_mode.Delivery{{ID: calls[0].ID, Result: tools.ToolResult{Output: "go-value"}}}
		}})
		return (&code_mode.Tool{}).Execute(ctx, map[string]any{"code": code})
	}
	goResult := invoke("go-call", `store("value",(await tools.Echo()).output);return load("value")`)
	if goResult.IsError {
		t.Fatal(goResult)
	}
	check(session.SaveMessage(cwd, "code", session.Message{Role: "user", Timestamp: 2, ToolResults: []session.ToolResultRecord{{ToolUseID: "go-call", Content: goResult.Output}}}))
	patch, err := config.ParsePreferencesPatch([]byte(`{"display":{"editor_padding":2},"code_mode":{"mode":"only"}}`))
	check(err)
	_, err = config.SavePreferences("", patch)
	check(err)
	ops := &conversation.FileOperations{ReadFiles: []string{"[workspace]/read.go", "[workspace]/edited.ts"}, ModifiedFiles: []string{"[workspace]/edited.ts"}}
	check(session.SaveMessage(cwd, "branch", session.Message{Role: "assistant", Content: "old branch", Timestamp: 1, FileOperations: ops}))
	check(session.SaveCompactBoundary(cwd, "compacted", session.CompactBoundary{Summary: "saved", Details: ops}))
	manager, err := session.Open(cwd, "branch")
	check(err)
	plan, err := session.PrepareBranchSummary(manager, "")
	check(err)
	check(manager.CommitNavigation(plan, "reference <data>", "decisions"))
	registry := tools.NewRegistry()
	registry.Register(&tools.ReadFileTool{})
	declarations, err := registry.SnapshotDeclarations(func(tools.Tool) string { return strings.Repeat("b", 64) })
	check(err)
	state := &session.RuntimeState{Provider: session.ProviderTarget{Name: "test", Protocol: "anthropic", Model: "go-model", EndpointFingerprint: strings.Repeat("a", 64)}, Thinking: "low", Tools: declarations, Discovered: []string{}}
	check(session.SaveMessage(cwd, "runtime", session.Message{Role: "system", Type: session.TypeRuntimeState, State: state, Timestamp: session.Now()}))
	cmd := exec.CommandContext(t.Context(), "node", "--import", "tsx", "check-storage.ts", leaf, path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	prefs := config.LoadPreferences()
	if prefs.Display.EditorPadding != 2 || prefs.Display.ShowThinking || prefs.CodeMode.Mode != "only" || prefs.CodeMode.InlineBudget != 73 {
		t.Fatalf("shared preferences: %+v", prefs)
	}
	listed := session.ListSessions(cwd)
	var found bool
	for _, info := range listed {
		if info.ID == id {
			found = info.Name == label && len(info.Tags) == 1 && info.Tags[0] == "ts"
		}
	}
	if !found {
		t.Fatal("missing TS metadata update")
	}
	granted, err := grant.Granted()
	check(err)
	if granted {
		t.Fatal("stale trust grant")
	}
	creds, err := tokens.Read()
	check(err)
	if creds == nil || creds.Tokens == nil || creds.Tokens.AccessToken != "from-ts" {
		t.Fatal("missing TS credentials")
	}
	check(tokens.Clear())
	check(grant.Remove())
	runtimeMessages, err := session.LoadSession(cwd, "runtime")
	check(err)
	stateReplay, err := session.RebuildFromSession(runtimeMessages, false)
	check(err)
	current := session.LatestRuntimeState(runtimeMessages)
	if len(runtimeMessages) != 2 || current == nil || current.Thinking != "high" || current.Provider.Model != "ts-model" || len(current.Tools) != 1 || current.Tools[0] != declarations[0] || len(stateReplay) != 0 {
		t.Fatal(runtimeMessages)
	}
	restoredCode, err := code_mode.LoadForResume(cwd, "code", true)
	check(err)
	conv, err := session.RebuildFromSession(restoredCode, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(conv) != 4 || len(conv[3].ToolResults) != 1 || conv[3].ToolResults[0].Content != "done" {
		t.Fatal(conv)
	}
	check(session.SaveMessage(cwd, "code", session.Message{Role: "assistant", Timestamp: 3, ToolUses: []session.ToolUseRecord{{ToolUseID: "read-store", ToolName: "CodeMode"}}}))
	if got := invoke("read-store", "return load('value')"); got.IsError || got.Output != "Script completed\nts-value" {
		t.Fatal(got)
	}
	messages, err := session.LoadSession(cwd, id)
	check(err)
	if len(messages) != 6 || messages[3].Content != "from TS" || messages[3].Timestamp != 1000.125 || len(messages[5].ToolResults) != 1 || messages[5].ToolResults[0].Content != "artifact output" {
		t.Fatal(messages)
	}
	if ops := messages[3].FileOperations; ops == nil || len(ops.ReadFiles) != 1 || ops.ReadFiles[0] != "[workspace]/来自.ts" || ops.ModifiedFiles == nil {
		t.Fatal(ops)
	}
	check(session.SaveMessage(cwd, id, session.Message{Role: "assistant", Content: "after TS", Timestamp: session.Now()}))
	messages, err = session.LoadSession(cwd, id)
	check(err)
	if len(messages) != 7 || messages[5].ToolResults[0].Content != "artifact output" {
		t.Fatal(messages)
	}
	snapshots := files.GetSnapshots()
	if len(snapshots) != 2 {
		t.Fatal(snapshots)
	}
	_, err = files.Rewind(snapshots[1].ID)
	check(err)
	restored, err := os.ReadFile(path)
	check(err)
	if string(restored) != "v2" {
		t.Fatal(string(restored))
	}
	inputs, err := history.LoadInputTexts()
	check(err)
	if len(inputs) != 2 || inputs[1] != "from TS" {
		t.Fatal(inputs)
	}
	mail, err := mailbox.ReadUnread("alice")
	check(err)
	if len(mail) != 1 || mail[0].Text != "from TS" {
		t.Fatal(mail)
	}
}
