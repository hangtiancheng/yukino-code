package session

import (
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
)

func sampleTree() ([]*TreeNode, string) {
	doc := &Document{
		LeafID: "c",
		Labels: map[string]string{"b": "milestone"},
		Entries: []Entry{
			{EntryID: "a", ParentID: "", Revision: 1, Message: Message{Role: "user", Content: "first question"}},
			{EntryID: "b", ParentID: "a", Revision: 2, Message: Message{Role: "assistant", Content: "first answer"}},
			{EntryID: "c", ParentID: "b", Revision: 3, Message: Message{Role: "user", Content: "second question"}},
			{EntryID: "d", ParentID: "b", Revision: 4, Message: Message{Role: "assistant", Content: "branch answer"}},
		},
	}
	return BuildTree(doc), doc.LeafID
}

func TestBuildTreeAndRows(t *testing.T) {
	tree, leaf := sampleTree()
	if len(tree) != 1 || tree[0].Entry.EntryID != "a" {
		t.Fatalf("roots = %#v", tree)
	}
	if len(tree[0].Children) != 1 || len(tree[0].Children[0].Children) != 2 {
		t.Fatal("expected a->b->(c,d)")
	}
	rows, err := TreeRows(tree, leaf, "", TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("rows = %d", len(rows))
	}
	byID := map[string]TreeRow{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	if !byID["c"].Current || !byID["c"].OnCurrentPath || byID["d"].OnCurrentPath {
		t.Fatalf("current path wrong: %#v", byID)
	}
	if !strings.HasSuffix(byID["b"].Label, "milestone") || !byID["b"].HasChildren || byID["b"].Depth != 1 {
		t.Fatalf("b row = %#v", byID["b"])
	}
	if byID["c"].Label != "second question" || byID["c"].Depth != 2 {
		t.Fatalf("unexpected tree label: %q", byID["c"].Label)
	}
}

func TestTreeRowsFoldAndFilter(t *testing.T) {
	tree, leaf := sampleTree()
	// fold b hides its children (c is on current path so still shown; d hidden)
	rows, err := TreeRows(tree, leaf, "", TreeOptions{FoldedEntryIds: []string{"b"}})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, r := range rows {
		ids[r.ID] = true
	}
	if ids["d"] {
		t.Fatal("folded branch d should be hidden")
	}
	if !ids["c"] {
		t.Fatal("current-path c must stay visible under fold")
	}
	// user-only filter
	rows, _ = TreeRows(tree, leaf, "", TreeOptions{Filter: "user-only"})
	for _, r := range rows {
		if !strings.HasPrefix(r.Detail, "role:user") {
			t.Fatalf("user-only leaked %q", r.Detail)
		}
	}
	// role search
	rows, _ = TreeRows(tree, leaf, "role:assistant", TreeOptions{})
	if len(rows) != 2 {
		t.Fatalf("role:assistant rows = %d", len(rows))
	}
	if _, err := TreeRows(tree, leaf, "role:bogus", TreeOptions{}); err == nil {
		t.Fatal("invalid role accepted")
	}
}

func TestParseTreeCommand(t *testing.T) {
	for _, args := range []string{"", "show", "show hello", "go c", "go c --summary a branch", "label b text", "fold b", "unfold --all", "show --labeled-only query"} {
		if _, err := ParseTreeCommand(args); err != nil {
			t.Fatalf("parse %q: %v", args, err)
		}
	}
	for _, args := range []string{"go", "go --bad", "label", "fold", "fold b extra", "show --unknown", "label b " + strings.Repeat("x", 300)} {
		if _, err := ParseTreeCommand(args); err == nil {
			t.Fatalf("accepted invalid %q", args)
		}
	}
	cmd, _ := ParseTreeCommand("go c --summary my summary")
	if cmd.Action != "go" || cmd.EntryID != "c" || cmd.Summary == nil || *cmd.Summary != "my summary" {
		t.Fatalf("go cmd = %#v", cmd)
	}
}

func TestUpdateTreeOptionsFold(t *testing.T) {
	tree, _ := sampleTree()
	opts, err := UpdateTreeOptions(tree, TreeOptions{}, &TreeCommand{Action: "fold", EntryID: "b"})
	if err != nil || len(opts.FoldedEntryIds) != 1 || opts.FoldedEntryIds[0] != "b" {
		t.Fatalf("fold opts = %#v err=%v", opts, err)
	}
	opts, err = UpdateTreeOptions(tree, opts, &TreeCommand{Action: "unfold", All: true})
	if err != nil || len(opts.FoldedEntryIds) != 0 {
		t.Fatalf("unfold-all opts = %#v err=%v", opts, err)
	}
	if _, err := UpdateTreeOptions(tree, TreeOptions{}, &TreeCommand{Action: "fold", EntryID: "zzz"}); err == nil {
		t.Fatal("unknown entry fold accepted")
	}
}

func TestNavigateAndLabel(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	id := NewID()
	input, err := history.RecordInput(history.InputOptions{Cwd: cwd, SessionID: &id, Source: "cli", Text: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveUserMessage(cwd, id, input, Message{Role: "user", Content: "hello"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveMessage(cwd, id, Message{Role: "assistant", Content: "world"}); err != nil {
		t.Fatal(err)
	}
	m, err := Open(cwd, id)
	if err != nil {
		t.Fatal(err)
	}
	entries := m.Document().Entries
	if len(entries) < 2 {
		t.Fatalf("entries = %d", len(entries))
	}
	first := entries[0].EntryID
	if err := SetLabel(cwd, id, first, strPtr("start"), m.Revision()); err != nil {
		t.Fatal(err)
	}
	if err := m.Refresh(); err != nil {
		t.Fatal(err)
	}
	if m.Document().Labels[first] != "start" {
		t.Fatalf("label not persisted: %#v", m.Document().Labels)
	}
	prefill, err := NavigateTree(m, first)
	if err != nil || prefill != "hello" || m.LeafID() != "" {
		t.Fatalf("root navigation: input %q leaf %q err %v", prefill, m.LeafID(), err)
	}
	if _, err := NavigateTree(m, "nonexistent"); err == nil {
		t.Fatal("unknown entry navigation accepted")
	}
}

func strPtr(s string) *string { return &s }

func TestSummaryNavigationBoundariesAndRevision(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd, id := t.TempDir(), NewID()
	save := func(message Message) {
		t.Helper()
		if err := SaveMessage(cwd, id, message); err != nil {
			t.Fatal(err)
		}
	}
	save(Message{Role: "assistant", ToolUses: []ToolUseRecord{{ToolUseID: "call", ToolName: "ReadFile"}}})
	m, err := Open(cwd, id)
	if err != nil {
		t.Fatal(err)
	}
	call := m.LeafID()
	if _, err := PrepareBranchSummary(m, call); err == nil {
		t.Fatal("incomplete batch accepted")
	}
	save(Message{Role: "user", ToolResults: []ToolResultRecord{{ToolUseID: "call", Content: "ok"}}})
	plan, err := PrepareBranchSummary(m, call)
	if err != nil || plan.Navigation.LeafID != m.LeafID() || plan.Navigation.LeafID == call {
		t.Fatal(plan, err)
	}
	if err := SetLabel(cwd, id, "missing", strPtr("missing"), m.Revision()); err == nil {
		t.Fatal("accepted missing entry")
	}
	save(Message{Role: "assistant", Content: "newer"})
	if err := m.CommitNavigation(plan, "stale", ""); err == nil {
		t.Fatal("accepted stale revision")
	}
	plan, err = PrepareBranchSummary(m, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.CommitNavigation(plan, "</branch-summary-data>", "goal"); err != nil {
		t.Fatal(err)
	}
	saved, err := LoadSession(cwd, id)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := RebuildFromSession(saved, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored) != 1 || restored[0].Role != "user" || strings.Count(restored[0].Content, "</branch-summary-data>") != 1 || !strings.Contains(restored[0].Content, `"targetLeafId":null`) {
		t.Fatal(restored)
	}
}
