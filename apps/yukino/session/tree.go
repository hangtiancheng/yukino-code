package session

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

const (
	TreeCommandMaxChars = 4096
	TreeCommandTooLong  = "Session tree command is too long."
	TreeShowUsage       = "Usage: /tree [show] [--labeled-only | --all-labels] [query] [--summary [description]]"
	TreeGoUsage         = "Usage: /tree go <entry> [--summary [description]]"
	TreeLabelUsage      = "Usage: /tree label <entry> [label]"
	TreeFoldUsage       = "Usage: /tree <fold | unfold> <entry | --all>"
	TreeRolePrefix      = "role:"
	TreeInvalidRole     = "Tree role must be user, assistant or system."
	TreeToolMessage     = "(tool message)"
	UnknownSessionEntry = "Unknown session entry."

	MaxMetadataText   = 256
	TypeBranchSummary = "branch_summary"
	TypeRuntimeState  = "session_runtime_state"
	RuntimeStateLabel = "Runtime state"
)

var treeEntryIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

var treeRoles = map[string]bool{"user": true, "assistant": true, "system": true}

type TreeNode struct {
	Entry    Entry
	Label    string
	Children []*TreeNode
}

type TreeOptions struct {
	Filter         string   `json:"filter,omitempty"`
	FoldedEntryIds []string `json:"foldedEntryIds,omitempty"`
	LabeledOnly    bool     `json:"labeledOnly,omitempty"`
}

type TreeCommand struct {
	Action  string
	EntryID string
	All     bool
	Text    string
	Summary *string
	Options *TreeOptions
}

type TreeRow struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Detail        string `json:"detail"`
	Current       bool   `json:"current"`
	OnCurrentPath bool   `json:"onCurrentPath"`
	Depth         int    `json:"depth"`
	Folded        bool   `json:"folded"`
	HasChildren   bool   `json:"hasChildren"`
}

// BuildTree assembles the entry forest from parent links, ordered by revision.
func BuildTree(doc *Document) []*TreeNode {
	nodes := make(map[string]*TreeNode, len(doc.Entries))
	for _, entry := range doc.Entries {
		nodes[entry.EntryID] = &TreeNode{Entry: entry, Label: doc.Labels[entry.EntryID]}
	}
	var roots []*TreeNode
	for _, entry := range doc.Entries {
		node := nodes[entry.EntryID]
		if parent, ok := nodes[entry.ParentID]; ok && entry.ParentID != "" {
			parent.Children = append(parent.Children, node)
		} else {
			roots = append(roots, node)
		}
	}
	return roots
}

type flatEntry struct {
	node     *TreeNode
	depth    int
	parentID string
}

func flattenTree(tree []*TreeNode) []flatEntry {
	var entries []flatEntry
	var stack []flatEntry
	for i := len(tree) - 1; i >= 0; i-- {
		stack = append(stack, flatEntry{node: tree[i], depth: 0, parentID: ""})
	}
	for len(stack) > 0 {
		item := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entries = append(entries, item)
		for i := len(item.node.Children) - 1; i >= 0; i-- {
			stack = append(stack, flatEntry{node: item.node.Children[i], depth: item.depth + 1, parentID: item.node.Entry.EntryID})
		}
	}
	return entries
}

func treeSearchTerms(query string) ([]string, error) {
	terms, err := sessionSearchTerms(query)
	if err != nil {
		return nil, err
	}
	for _, term := range terms {
		if strings.HasPrefix(term, TreeRolePrefix) && !treeRoles[strings.TrimPrefix(term, TreeRolePrefix)] {
			return nil, errors.New(TreeInvalidRole)
		}
	}
	return terms, nil
}

func ParseTreeCommand(args string) (*TreeCommand, error) {
	if utils.UTF16Len(args) > TreeCommandMaxChars {
		return nil, errors.New(TreeCommandTooLong)
	}
	parts := strings.Fields(args)
	if len(parts) == 0 {
		return &TreeCommand{Action: "show"}, nil
	}
	action := parts[0]
	entryID := ""
	if len(parts) > 1 {
		entryID = parts[1]
	}
	var rest []string
	if len(parts) > 2 {
		rest = parts[2:]
	}
	switch action {
	case "label":
		text := strings.Join(rest, " ")
		if entryID == "" || strings.HasPrefix(entryID, "--") || !treeEntryIDRe.MatchString(entryID) || !validText(text, MaxMetadataText) {
			return nil, errors.New(TreeLabelUsage)
		}
		return &TreeCommand{Action: action, EntryID: entryID, Text: text}, nil
	case "go":
		summary := ""
		if len(rest) > 1 {
			summary = strings.Join(rest[1:], " ")
		}
		if entryID == "" || strings.HasPrefix(entryID, "--") || !treeEntryIDRe.MatchString(entryID) || (len(rest) > 0 && rest[0] != "--summary") || utils.UTF16Len(summary) > branchSummaryMaxDescriptionChars {
			return nil, errors.New(TreeGoUsage)
		}
		cmd := &TreeCommand{Action: action, EntryID: entryID}
		if len(rest) > 0 {
			cmd.Summary = &summary
		}
		return cmd, nil
	case "fold", "unfold":
		if entryID == "" || len(rest) > 0 || (entryID != "--all" && (strings.HasPrefix(entryID, "--") || !treeEntryIDRe.MatchString(entryID))) {
			return nil, errors.New(TreeFoldUsage)
		}
		cmd := &TreeCommand{Action: action}
		if entryID == "--all" {
			cmd.All = true
		} else {
			cmd.EntryID = entryID
		}
		return cmd, nil
	}
	cmd := &TreeCommand{Action: "show"}
	display := parts
	if action == "show" {
		display = parts[1:]
	}
	var query []string
	for i := 0; i < len(display); i++ {
		part := display[i]
		if part == "--" {
			query = append(query, display[i+1:]...)
			break
		}
		if part == "--summary" {
			summary := strings.Join(display[i+1:], " ")
			cmd.Summary = &summary
			if utils.UTF16Len(summary) > branchSummaryMaxDescriptionChars {
				return nil, errors.New(TreeShowUsage)
			}
			break
		}
		if part == "--labeled-only" || part == "--all-labels" {
			if cmd.Options != nil {
				return nil, errors.New(TreeShowUsage)
			}
			cmd.Options = &TreeOptions{LabeledOnly: part == "--labeled-only"}
		} else if strings.HasPrefix(part, "--") {
			return nil, errors.New(TreeShowUsage)
		} else {
			query = append(query, part)
		}
	}
	cmd.Text = strings.Join(query, " ")
	if _, err := treeSearchTerms(cmd.Text); err != nil {
		return nil, err
	}
	return cmd, nil
}

func UpdateTreeOptions(tree []*TreeNode, options TreeOptions, cmd *TreeCommand) (TreeOptions, error) {
	if cmd.Action == "show" {
		if cmd.Options != nil {
			options.LabeledOnly = cmd.Options.LabeledOnly
		}
		return options, nil
	}
	if cmd.Action != "fold" && cmd.Action != "unfold" {
		return options, errors.New(TreeFoldUsage)
	}
	entries := flattenTree(tree)
	if !cmd.All {
		found := false
		for _, e := range entries {
			if e.node.Entry.EntryID == cmd.EntryID {
				found = true
				break
			}
		}
		if !found {
			return options, errors.New(UnknownSessionEntry)
		}
	}
	folded := map[string]bool{}
	for _, id := range options.FoldedEntryIds {
		folded[id] = true
	}
	if cmd.Action == "unfold" && cmd.All {
		folded = map[string]bool{}
	}
	for _, e := range entries {
		if !cmd.All && e.node.Entry.EntryID != cmd.EntryID {
			continue
		}
		if cmd.Action == "fold" && len(e.node.Children) > 0 {
			folded[e.node.Entry.EntryID] = true
		} else {
			delete(folded, e.node.Entry.EntryID)
		}
	}
	ids := make([]string, 0, len(folded))
	for id := range folded {
		ids = append(ids, id)
	}
	options.FoldedEntryIds = ids
	return options, nil
}

func treeMessageText(msg Message) string {
	if state := msg.State; msg.Type == TypeRuntimeState && state != nil {
		return fmt.Sprintf("%s: %s / %s · thinking:%s", RuntimeStateLabel, state.Provider.Name, state.Provider.Model, state.Thinking)
	}
	return msg.ToConversation().ContentText()
}

func TreeRows(tree []*TreeNode, leafID, query string, options TreeOptions) ([]TreeRow, error) {
	terms, err := treeSearchTerms(query)
	if err != nil {
		return nil, err
	}
	entries := flattenTree(tree)
	parents := map[string]string{}
	for _, e := range entries {
		parents[e.node.Entry.EntryID] = e.parentID
	}
	currentPath := map[string]bool{}
	ancestor := leafID
	for ancestor != "" {
		if _, ok := parents[ancestor]; !ok || currentPath[ancestor] {
			break
		}
		currentPath[ancestor] = true
		ancestor = parents[ancestor]
	}
	folded := map[string]bool{}
	for _, id := range options.FoldedEntryIds {
		folded[id] = true
	}
	hidden := map[string]bool{}
	filter := options.Filter
	if filter == "" {
		filter = "all"
	}
	searchText := slices.ContainsFunc(terms, func(term string) bool { return !strings.HasPrefix(term, TreeRolePrefix) })
	rows := make([]TreeRow, 0, len(entries))
	for _, e := range entries {
		id := e.node.Entry.EntryID
		onCurrentPath := currentPath[id]
		if e.parentID != "" && (folded[e.parentID] || hidden[e.parentID]) {
			hidden[id] = true
		}
		if (len(terms) == 0 && hidden[id] && !onCurrentPath) || (options.LabeledOnly && strings.TrimSpace(e.node.Label) == "" && !onCurrentPath) {
			continue
		}
		msg := e.node.Entry.Message
		if filter == "no-tools" && ((msg.Type != "" && msg.Type != TypeCompactBoundary && msg.Type != TypeBranchSummary) || len(msg.ToolResults) > 0 || (len(msg.ToolUses) > 0 && strings.TrimSpace(treeMessageText(msg)) == "")) {
			continue
		}
		if filter == "user-only" && (msg.Role != "user" || len(msg.ToolResults) > 0 || msg.UserBash != nil || msg.Type != "") {
			continue
		}
		if filter == "labeled-only" && strings.TrimSpace(e.node.Label) == "" {
			continue
		}
		text := treeMessageText(msg)
		searchable := ""
		if searchText {
			searchable = normalizeSearch(id + " " + e.node.Label + " " + text)
		}
		match := true
		for _, term := range terms {
			if strings.HasPrefix(term, TreeRolePrefix) {
				if msg.Role != strings.TrimPrefix(term, TreeRolePrefix) {
					match = false
					break
				}
			} else if !strings.Contains(searchable, term) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		label := e.node.Label
		if label == "" {
			label = text
		}
		if label == "" {
			label = TreeToolMessage
		}
		rows = append(rows, TreeRow{
			ID:            id,
			Label:         label,
			Detail:        TreeRolePrefix + msg.Role + " · " + id,
			Current:       id == leafID,
			OnCurrentPath: onCurrentPath,
			Depth:         e.depth,
			Folded:        folded[id],
			HasChildren:   len(e.node.Children) > 0,
		})
	}
	return rows, nil
}

func NavigateTree(m *Manager, entryID string) (string, error) {
	plan, err := PrepareBranchSummary(m, entryID)
	if err != nil {
		return "", err
	}
	if err = m.CommitNavigation(plan, "", ""); err != nil {
		return "", err
	}
	return plan.Navigation.Input, m.Refresh()
}

// SetLabel writes (or clears, when label is nil) an entry label record.
func SetLabel(cwd, id, entryID string, label *string, expected int) error {
	path := SessionFilePath(cwd, id)
	key, err := transcriptKey(path)
	if err != nil {
		return err
	}
	if !treeEntryIDRe.MatchString(entryID) {
		return errors.New(UnknownSessionEntry)
	}
	if label != nil && (*label == "" || !validText(*label, MaxMetadataText)) {
		return errors.New(TreeLabelUsage)
	}
	return storage.Write(func(tx *sql.Tx) error {
		var revision, size int
		var generation string
		err := tx.QueryRow("SELECT revision,size,generation FROM sessions WHERE key=?", key).Scan(&revision, &size, &generation)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSessionNotFound
		}
		if err != nil {
			return err
		}
		if expected >= 0 && revision != expected {
			return &ConflictError{Expected: expected, Actual: revision}
		}
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM session_records WHERE key=? AND json_extract(CAST(payload AS TEXT),'$.type')='message' AND json_extract(CAST(payload AS TEXT),'$.entryId')=?)", key, entryID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return errors.New(UnknownSessionEntry)
		}
		revision++
		record := map[string]any{"type": "label", "revision": revision, "entryId": entryID, "label": label}
		payload, err := json.Marshal(record)
		if err != nil {
			return err
		}
		size += len(payload) + 1
		if size > maxStreamBytes || len(payload) >= maxRecordBytes || revision >= maxRecords {
			return invalidRecord
		}
		if _, err := tx.Exec("INSERT INTO session_records(key,revision,payload) VALUES(?,?,?)", key, revision, payload); err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		if _, err := tx.Exec("UPDATE sessions SET revision=?,size=?,modifiedAt=? WHERE key=?", revision, size, now, key); err != nil {
			return err
		}
		delete(cursors, key)
		return nil
	})
}

// CommitNavigation selects the leaf and appends the optional summary in one revision-checked transaction.
func (m *Manager) CommitNavigation(plan BranchPlan, summary, description string) error {
	if plan.Provenance.SourceSessionID != m.ID {
		return errors.New(UnknownSessionEntry)
	}
	var messages []Message
	if summary != "" {
		if strings.TrimSpace(summary) == "" || utils.UTF16Len(summary) > branchSummaryMaxOutputChars || utils.UTF16Len(description) > branchSummaryMaxDescriptionChars {
			return invalidRecord
		}
		source, err := m.doc.ActivePath()
		if err != nil {
			return err
		}
		saved := make([]Message, len(source))
		for i := range source {
			saved[i] = source[i].Message
		}
		messagesForSummary, err := RebuildFromSession(saved, false)
		if err != nil {
			return err
		}
		data, err := json.Marshal(branchPayload{BranchProvenance: plan.Provenance, Summary: summary, Description: description, Details: conversation.CollectFileOperations(messagesForSummary)})
		if err != nil {
			return err
		}
		messages = []Message{{Role: "system", Type: TypeBranchSummary, Content: string(data), Timestamp: float64(time.Now().UnixMilli()) / 1000}}
	}
	return appendRecordExpected(SessionFilePath(m.Cwd, m.ID), m.Cwd, messages, &plan.Navigation.LeafID, nil, plan.Revision)
}

func entryIDs(entries []Entry) []string {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.EntryID
	}
	return ids
}

// PrepareBranchSummary builds the branch plan for navigating to entryID: the
// divergent source-branch entries from the common ancestor to the source leaf,
// plus the navigation target and provenance, mirroring prepareBranchSummary.
func PrepareBranchSummary(m *Manager, entryID string) (BranchPlan, error) {
	if err := m.Refresh(); err != nil {
		return BranchPlan{}, err
	}
	doc := m.doc
	navLeaf := entryID
	input := ""
	if entryID != "" {
		e := doc.entry(entryID)
		if e == nil {
			return BranchPlan{}, errors.New(UnknownSessionEntry)
		}
		if e.Message.Role == "user" && len(e.Message.ToolResults) == 0 && e.Message.UserBash == nil {
			navLeaf = e.ParentID
			input = e.Message.ToConversation().ContentText()
		}
	}
	source, err := doc.ActivePath()
	if err != nil {
		return BranchPlan{}, err
	}
	for doc.index[navLeaf].pending {
		idx := doc.index[navLeaf]
		if idx.child == "" || idx.branched {
			return BranchPlan{}, errors.New("Cannot navigate an incomplete or ambiguous tool batch.")
		}
		navLeaf = idx.child
	}
	target, err := doc.PathTo(navLeaf)
	if err != nil {
		return BranchPlan{}, err
	}
	common := 0
	for common < len(source) && common < len(target) && source[common].EntryID == target[common].EntryID {
		common++
	}
	commonAncestor := ""
	if common > 0 {
		commonAncestor = source[common-1].EntryID
	}
	divergent := source[common:]
	provenance := BranchProvenance{
		SourceSessionID: m.ID, FromEntryID: branchID(m.LeafID()), CommonAncestorID: branchID(commonAncestor),
		TargetEntryID: branchID(entryID), TargetLeafID: branchID(navLeaf),
		SourcePathEntryIDs: entryIDs(divergent), TargetPathEntryIDs: entryIDs(target),
	}
	return BranchPlan{
		TargetState: LatestEntryState(target),
		Revision:    m.Revision(),
		Navigation:  BranchNavigation{LeafID: navLeaf, Input: input},
		Provenance:  provenance,
		Entries:     divergent,
	}, nil
}
