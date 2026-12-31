package ui

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

type treeTestEntries struct {
	id         string
	a, b, c, d string
}

// newTreeTestModel builds a branched session a->b->(c,d) with leaf c and a
// chat model bound to it, mirroring the session tree_test fixture.
func newTreeTestModel(t *testing.T) (Model, treeTestEntries) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	m := newChatModel(t)
	wd, _ := os.Getwd()
	id := session.NewID()
	m.sessionID = id

	input, err := history.RecordInput(history.InputOptions{Cwd: wd, SessionID: &id, Source: "cli", Text: "first question"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.SaveUserMessage(wd, id, input, session.Message{Role: "user", Content: "first question"}); err != nil {
		t.Fatal(err)
	}
	if err := session.SaveMessage(wd, id, session.Message{Role: "assistant", Content: "first answer"}); err != nil {
		t.Fatal(err)
	}
	if err := session.SaveMessage(wd, id, session.Message{Role: "user", Content: "second question"}); err != nil {
		t.Fatal(err)
	}
	mgr, err := session.Open(wd, id)
	if err != nil {
		t.Fatal(err)
	}
	entries := mgr.Document().Entries
	ids := treeTestEntries{id: id, a: entries[0].EntryID, b: entries[1].EntryID, c: entries[2].EntryID}
	path := session.SessionFilePath(wd, id)
	if err := session.SelectLeaf(path, ids.b); err != nil {
		t.Fatal(err)
	}
	if err := session.SaveMessage(wd, id, session.Message{Role: "assistant", Content: "branch answer"}); err != nil {
		t.Fatal(err)
	}
	if err := session.SelectLeaf(path, ids.c); err != nil {
		t.Fatal(err)
	}
	mgr, err = session.Open(wd, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range mgr.Document().Entries {
		if e.Message.ToConversation().ContentText() == "branch answer" {
			ids.d = e.EntryID
		}
	}
	return m, ids
}

func lastSystemMessage(m Model) string {
	for i := len(m.chatMessages) - 1; i >= 0; i-- {
		if m.chatMessages[i].role == "system" {
			return m.chatMessages[i].content
		}
	}
	return ""
}

func TestTreeShowRendersRows(t *testing.T) {
	m, _ := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree", nil)
	m = asModel(t, updated)
	if !m.treeDialog {
		t.Fatal("/tree should open the tree dialog")
	}
	view := stripANSI(m.renderTreeDialog())
	for _, want := range []string{"Session tree", "first question", "first answer", "second question", "branch answer", "current"} {
		if !strings.Contains(view, want) {
			t.Fatalf("tree view missing %q:\n%s", want, view)
		}
	}
	if len(m.treeVisible) != 4 {
		t.Fatalf("rows = %d, want 4", len(m.treeVisible))
	}
}

func TestTreeShowQueryFilter(t *testing.T) {
	m, _ := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree show role:assistant", nil)
	m = asModel(t, updated)
	rows := m.treeVisible
	if len(rows) != 2 {
		t.Fatalf("role:assistant rows = %d, want 2", len(rows))
	}
	for _, r := range rows {
		if !strings.HasPrefix(r.Detail, "role:assistant") {
			t.Fatalf("leaked non-assistant row %q", r.Detail)
		}
	}
}

func TestTreeLabeledOnlyAndFilterCycle(t *testing.T) {
	m, ids := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree show --labeled-only", nil)
	m = asModel(t, updated)
	if !m.treeOptions.LabeledOnly {
		t.Fatal("--labeled-only should set the option")
	}
	for _, r := range m.treeVisible {
		if r.ID == ids.d {
			t.Fatal("unlabeled off-path branch d should be hidden by --labeled-only")
		}
	}
	updated, _ = m.executeCommand("/tree show --all-labels", nil)
	m = asModel(t, updated)
	if m.treeOptions.LabeledOnly || len(m.treeVisible) != 4 {
		t.Fatalf("--all-labels should restore all rows: %#v", m.treeOptions)
	}
	updated, _ = m.handleTreeDialog(tea.KeyMsg{Type: tea.KeyCtrlF})
	m = asModel(t, updated)
	if m.treeOptions.Filter != "no-tools" {
		t.Fatalf("ctrl+f should cycle all -> no-tools, got %q", m.treeOptions.Filter)
	}
	updated, _ = m.handleTreeDialog(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = asModel(t, updated)
	if !m.treeOptions.LabeledOnly {
		t.Fatal("ctrl+l should toggle labeled-only on")
	}
	if !strings.Contains(stripANSI(m.renderTreeDialog()), "labels + active branch") {
		t.Fatal("title should advertise the labeled-only mode")
	}
}

func TestTreeLabelCommand(t *testing.T) {
	m, ids := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree label "+ids.b+" milestone", nil)
	m = asModel(t, updated)
	if !strings.Contains(lastSystemMessage(m), "Labeled") {
		t.Fatalf("expected label confirmation, got %q", lastSystemMessage(m))
	}
	mgr, err := session.Open(m.getWorkDir(), ids.id)
	if err != nil {
		t.Fatal(err)
	}
	if mgr.Document().Labels[ids.b] != "milestone" {
		t.Fatalf("label not persisted: %#v", mgr.Document().Labels)
	}
}

func TestTreeFoldHidesChildren(t *testing.T) {
	m, ids := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree fold "+ids.b, nil)
	m = asModel(t, updated)
	if !m.treeDialog {
		t.Fatal("fold should keep the tree dialog open")
	}
	rows := m.treeVisible
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.ID] = true
	}
	if seen[ids.d] {
		t.Fatal("folded branch d should be hidden")
	}
	if !seen[ids.c] {
		t.Fatal("current-path c must stay visible under fold")
	}
	updated, _ = m.executeCommand("/tree unfold --all", nil)
	m = asModel(t, updated)
	if len(m.treeOptions.FoldedEntryIds) != 0 {
		t.Fatalf("unfold --all left folds: %#v", m.treeOptions.FoldedEntryIds)
	}
	if len(m.treeVisible) != 4 {
		t.Fatalf("rows after unfold = %d, want 4", len(m.treeVisible))
	}
}

func TestTreeGoRebuildsConversation(t *testing.T) {
	m, ids := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree go "+ids.b, nil)
	m = asModel(t, updated)
	if m.treeDialog {
		t.Fatal("navigation should close the tree dialog")
	}
	var texts []string
	for _, msg := range m.conversation.GetMessages() {
		texts = append(texts, msg.ContentText())
	}
	joined := strings.Join(texts, "\n")
	if !strings.Contains(joined, "first question") {
		t.Fatalf("rebuilt conversation missing head: %q", joined)
	}
	if strings.Contains(joined, "second question") || strings.Contains(joined, "branch answer") {
		t.Fatalf("rebuilt conversation leaked divergent branch: %q", joined)
	}
	if !strings.Contains(lastSystemMessage(m), "Navigated to") {
		t.Fatalf("expected navigation notice, got %q", lastSystemMessage(m))
	}
}

func TestTreeGoPrefillsComposer(t *testing.T) {
	m, ids := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree go "+ids.c, nil)
	m = asModel(t, updated)
	if got := m.editor.Value(); got != "second question" {
		t.Fatalf("composer prefill = %q, want the selected user turn", got)
	}
}

func TestTreeDialogEnterNavigates(t *testing.T) {
	m, ids := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree", nil)
	m = asModel(t, updated)
	m.treeFocusedID = ids.c
	updated, _ = m.handleTreeDialog(tea.KeyMsg{Type: tea.KeyEnter})
	m = asModel(t, updated)
	if m.treeDialog {
		t.Fatal("enter should navigate and close the dialog")
	}
	if got := m.editor.Value(); got != "second question" {
		t.Fatalf("enter navigation prefill = %q", got)
	}
}

func TestTreeDialogFoldKeys(t *testing.T) {
	m, ids := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree", nil)
	m = asModel(t, updated)
	m.treeFocusedID = ids.b
	updated, _ = m.handleTreeDialog(tea.KeyMsg{Type: tea.KeyLeft})
	m = asModel(t, updated)
	if len(m.treeOptions.FoldedEntryIds) != 1 || m.treeOptions.FoldedEntryIds[0] != ids.b {
		t.Fatalf("left arrow should fold focused branch: %#v", m.treeOptions.FoldedEntryIds)
	}
	updated, _ = m.handleTreeDialog(tea.KeyMsg{Type: tea.KeyRight})
	m = asModel(t, updated)
	if len(m.treeOptions.FoldedEntryIds) != 0 {
		t.Fatalf("right arrow should unfold: %#v", m.treeOptions.FoldedEntryIds)
	}
	updated, _ = m.handleTreeDialog(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = asModel(t, updated)
	if len(m.treeOptions.FoldedEntryIds) == 0 {
		t.Fatal("ctrl+e should fold all branches")
	}
	updated, _ = m.handleTreeDialog(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = asModel(t, updated)
	if len(m.treeOptions.FoldedEntryIds) != 0 {
		t.Fatalf("ctrl+o should unfold all: %#v", m.treeOptions.FoldedEntryIds)
	}
}

func TestTreeParseErrorsSurface(t *testing.T) {
	m, _ := newTreeTestModel(t)
	for _, args := range []string{"/tree go", "/tree show --unknown", "/tree label"} {
		updated, _ := m.executeCommand(args, nil)
		next := asModel(t, updated)
		if next.treeDialog {
			t.Fatalf("%q should not open the dialog on parse error", args)
		}
		if lastSystemMessage(next) == "" {
			t.Fatalf("%q should surface a system error message", args)
		}
	}
}

func TestTreeOptionsResetOnSessionChange(t *testing.T) {
	m, ids := newTreeTestModel(t)
	updated, _ := m.executeCommand("/tree fold "+ids.b, nil)
	m = asModel(t, updated)
	if len(m.treeOptions.FoldedEntryIds) == 0 || !m.treeDialog {
		t.Fatal("fixture should have an open, folded tree")
	}
	m.sessionID = session.NewID()
	m.resetSessionContext()
	if m.treeDialog || len(m.treeOptions.FoldedEntryIds) != 0 || m.treeQuery != "" {
		t.Fatalf("tree state should reset on session change: %#v", m.treeOptions)
	}
}

type fakeTreeClient struct {
	events []llm.StreamEvent
	err    error
}

func (c *fakeTreeClient) Stream(_ context.Context, _ *conversation.Manager, _ []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	ch := make(chan llm.StreamEvent, len(c.events))
	errs := make(chan error, 1)
	for _, event := range c.events {
		ch <- event
	}
	if c.err != nil {
		errs <- c.err
	}
	close(ch)
	close(errs)
	return ch, errs
}

func (c *fakeTreeClient) SetSystemPrompt(string) {}

func TestTreeGoSummaryNavigates(t *testing.T) {
	m, ids := newTreeTestModel(t)
	m.client = &fakeTreeClient{events: []llm.StreamEvent{
		llm.TextDelta{Text: "  abandoned branch summary  "},
		llm.StreamEnd{StopReason: "end_turn"},
	}}
	updated, cmd := m.executeCommand("/tree go "+ids.d+" --summary focus on failures", nil)
	m = asModel(t, updated)
	if !m.treeNavigating || m.treeDialog {
		t.Fatal("summary navigation should close the dialog and mark navigating")
	}
	if cmd == nil {
		t.Fatal("summary navigation should return a generation command")
	}
	updated, _ = m.Update(cmd())
	m = asModel(t, updated)
	if m.treeNavigating {
		t.Fatal("navigation should finish after the generation command")
	}
	var texts []string
	for _, msg := range m.conversation.GetMessages() {
		texts = append(texts, msg.ContentText())
	}
	joined := strings.Join(texts, "\n")
	if !strings.Contains(joined, "branch answer") || strings.Contains(joined, "second question") {
		t.Fatalf("summary navigation rebuilt the wrong branch: %q", joined)
	}
	mgr, err := session.Open(m.getWorkDir(), ids.id)
	if err != nil {
		t.Fatal(err)
	}
	entries := mgr.Document().Entries
	last := entries[len(entries)-1]
	if last.Message.Type != session.TypeBranchSummary || !strings.Contains(last.Message.Content, "abandoned branch summary") {
		t.Fatalf("branch summary not appended: %#v", last.Message)
	}
	if last.ParentID != ids.d || mgr.LeafID() != last.EntryID {
		t.Fatalf("branch summary should attach to %q and become the leaf: parent=%q leaf=%q", ids.d, last.ParentID, mgr.LeafID())
	}
}

func TestTreeGoSummaryErrorKeepsLeaf(t *testing.T) {
	m, ids := newTreeTestModel(t)
	m.client = &fakeTreeClient{err: errors.New("provider exploded")}
	updated, cmd := m.executeCommand("/tree go "+ids.d+" --summary focus", nil)
	m = asModel(t, updated)
	updated, _ = m.Update(cmd())
	m = asModel(t, updated)
	if m.treeNavigating {
		t.Fatal("navigation should clear on error")
	}
	if !strings.Contains(lastSystemMessage(m), "provider exploded") {
		t.Fatalf("expected generation error surfaced, got %q", lastSystemMessage(m))
	}
	mgr, err := session.Open(m.getWorkDir(), ids.id)
	if err != nil {
		t.Fatal(err)
	}
	if mgr.LeafID() != ids.c {
		t.Fatalf("failed summary navigation must keep leaf %q, got %q", ids.c, mgr.LeafID())
	}
}

func TestTreeGoSummaryRequiresClient(t *testing.T) {
	m, ids := newTreeTestModel(t)
	m.client = nil
	updated, _ := m.executeCommand("/tree go "+ids.d+" --summary focus", nil)
	m = asModel(t, updated)
	if m.treeNavigating {
		t.Fatal("no generation should start without a client")
	}
	if !strings.Contains(lastSystemMessage(m), ClientNotReady) {
		t.Fatalf("expected client-not-ready error, got %q", lastSystemMessage(m))
	}
}

func TestTreeLabelDepthLimit(t *testing.T) {
	row := session.TreeRow{Depth: 3000, HasChildren: true, Folded: true, Label: "新分支"}
	if got := treeLabel(row, 18); got != "      …▸ 新分支" {
		t.Fatal(got)
	}
	row.Depth, row.Folded = 0, false
	if got := treeLabel(row, 80); got != "▾ 新分支" {
		t.Fatal(got)
	}
	row.Depth, row.HasChildren = 1, false
	if got := treeLabel(row, 80); got != "  · 新分支" {
		t.Fatal(got)
	}
}
