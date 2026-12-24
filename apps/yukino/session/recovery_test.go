package session

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

func TestRebuildLateRecovery(t *testing.T) {
	use := func(id string) ToolUseRecord { return ToolUseRecord{ToolUseID: id, ToolName: "CodeMode"} }
	recovery := func(id string) Message {
		return Message{Role: "system", Type: CodeModeRecovery, Content: `{"id":"` + id + `","result":{"output":"recovered","isError":false,"structuredContent":{"foo":42}}}`}
	}
	saved := []Message{
		{Role: "assistant", ToolUses: []ToolUseRecord{use("a"), use("b")}},
		{Role: "user", ToolResults: []ToolResultRecord{{ToolUseID: "a", Content: "recorded"}}},
		{Role: "assistant", ToolUses: []ToolUseRecord{use("c"), use("d")}},
		{Role: "user", Content: "later"},
		recovery("c"), recovery("a"), recovery("b"), recovery("d"), recovery("b"),
	}
	original, _ := json.Marshal(saved)
	replay, err := RebuildFromSession(saved, false)
	if err != nil || len(replay) != 5 || len(replay[1].ToolResults) != 2 || replay[1].ToolResults[0].Content != "recorded" || len(replay[3].ToolResults) != 2 || replay[3].ToolResults[1].ToolUseID != "d" || replay[3].ToolResults[1].StructuredContent["foo"] != float64(42) {
		t.Fatal(replay, err)
	}
	after, _ := json.Marshal(saved)
	if string(after) != string(original) {
		t.Fatal("mutated history")
	}
	if _, err := RebuildFromSession(append(saved, recovery("missing")), false); err == nil || !strings.Contains(err.Error(), "orphaned") {
		t.Fatal(err)
	}
}
func TestSummaryRestoresFileOperations(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	wd := t.TempDir()
	id := NewID()
	details := &conversation.FileOperations{ReadFiles: []string{"/a"}, ModifiedFiles: []string{"/b"}}
	if err := SaveCompactBoundary(wd, id, CompactBoundary{Summary: "summary" + details.Summary(), Details: details}); err != nil {
		t.Fatal(err)
	}
	manager, err := Open(wd, id)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PrepareBranchSummary(manager, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.CommitNavigation(plan, "branch", ""); err != nil {
		t.Fatal(err)
	}
	saved, err := LoadSession(wd, id)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := RebuildFromSession(saved, false)
	if err != nil || conversation.CollectFileOperations(replay).Summary() != details.Summary() {
		t.Fatal(replay, err)
	}
}
