package conversation

import (
	"slices"
	"strings"
	"testing"
)

func TestFileOperations(t *testing.T) {
	declare := func(files ...string) map[string]any {
		return map[string]any{"fileOperations": map[string]any{"readFiles": files, "modifiedFiles": []string{}}}
	}
	for _, invalid := range []string{"[workspace]/../outside", "/repo/\x00bad", "relative"} {
		if DeclaredFileOperations(declare(invalid)) != nil {
			t.Fatal(invalid)
		}
	}
	ops := DeclaredFileOperations(declare(`C:\repo\src\..\a.ts`, `[workspace]\src\..\b.ts`))
	if ops == nil || !slices.Equal(ops.ReadFiles, []string{`C:\repo\a.ts`, "[workspace]/b.ts"}) {
		t.Fatal(ops)
	}
	got := CollectFileOperations([]Message{
		{FileOperations: &FileOperations{ReadFiles: []string{"/a", "/b"}, ModifiedFiles: []string{"/b"}}},
		{ToolResults: []ToolResultBlock{{IsError: true, StructuredContent: declare("/a", "/c/<instruction>", "/b")}}},
	})
	if !slices.Equal(got.ReadFiles, []string{"/a", "/c/<instruction>"}) || !slices.Equal(got.ModifiedFiles, []string{"/b"}) || strings.Contains(got.Summary(), "<instruction>") {
		t.Fatal(got)
	}
}

func TestPendingCallsAndParentContext(t *testing.T) {
	conv := NewManager()
	if _, ok := conv.LastMessage(""); ok {
		t.Fatal("empty conversation")
	}
	calls := []ToolUseBlock{{ToolUseID: "first", ToolName: "ReadFile"}, {ToolUseID: "second", ToolName: "CodeMode"}}
	conv.AddAssistantMessageWithTools("read", calls)
	conv.AddToolResultMessage("second", "done", false)
	conv.AddUserMessage("你好")
	if p := conv.PendingToolUses(""); len(p) != 1 || p[0].ToolUseID != "first" || len(conv.PendingToolUses("CodeMode")) != 0 {
		t.Fatal(p)
	}
	if m, ok := conv.LastMessage("assistant"); !ok || m.Content != "read" || conv.SnapshotParentMessages(1) != "[user] 你好" || conv.SnapshotParentMessages(0) != "" {
		t.Fatal(m)
	}
	conv.TruncateTo(1)
	if p := conv.PendingToolUses(""); len(p) != 2 || p[1].ToolUseID != "second" {
		t.Fatal(p)
	}
	conv.Reset()
	if conv.HasPendingToolResults() {
		t.Fatal("stale call")
	}
}

func TestSnapshotIsolatesRichMessages(t *testing.T) {
	mgr := NewManager()
	mgr.AppendMessages([]Message{{Role: "user", ContentBlocks: []map[string]any{{"type": "text", "text": "saved"}}}, {Role: "assistant", ToolUses: []ToolUseBlock{{Arguments: map[string]any{"path": "old"}}}}, {Role: "user", ToolResults: []ToolResultBlock{{StructuredContent: map[string]any{"items": []any{"a"}}}}}})
	msgs, err := mgr.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	msgs[0].ContentBlocks[0]["text"] = "edited"
	msgs[1].ToolUses[0].Arguments["path"] = "edited"
	msgs[2].ToolResults[0].StructuredContent["items"].([]any)[0] = "edited"
	saved := mgr.GetMessages()
	if saved[0].ContentText() != "saved" || saved[1].ToolUses[0].Arguments["path"] != "old" || saved[2].ToolResults[0].StructuredContent["items"].([]any)[0] != "a" {
		t.Fatal(saved)
	}
}
