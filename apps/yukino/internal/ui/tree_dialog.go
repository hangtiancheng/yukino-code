package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

// Port of src/ui/tree-selector.tsx and the /tree flow in src/ui/app.tsx; the
// command semantics mirror remote/server.go handleTreeCommand/treeNavigate.

var treeFilters = []string{"all", "no-tools", "user-only", "labeled-only"}

type treeNavigateDoneMsg struct {
	runtime sessionRuntime
	entryID string
	input   string
	err     error
}

func (m *Model) syncTreeSession() {
	if m.treeSessionID == m.sessionID {
		return
	}
	m.treeSessionID = m.sessionID
	m.treeDialog = false
	m.treeOptions = session.TreeOptions{}
	m.treeQuery = ""
	m.treeSummary = nil
	m.treeFocusedID = ""
	m.treeNodes = nil
	m.treeVisible = nil
	m.treeLeafID = ""
}

func (m Model) treeError(err error) (tea.Model, tea.Cmd) {
	m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: err.Error()})
	return m, m.commitStaticOutput()
}

func (m Model) runTreeCommand(args string) (tea.Model, tea.Cmd) {
	cmd, err := session.ParseTreeCommand(args)
	if err != nil {
		return m.treeError(err)
	}
	m.syncTreeSession()
	wd := m.getWorkDir()
	mgr, err := session.Open(wd, m.sessionID)
	if err != nil {
		return m.treeError(err)
	}
	switch cmd.Action {
	case "label":
		var label *string
		if cmd.Text != "" {
			label = &cmd.Text
		}
		if err := session.SetLabel(wd, m.sessionID, cmd.EntryID, label, mgr.Revision()); err != nil {
			return m.treeError(err)
		}
		if !m.treeDialog {
			message := fmt.Sprintf("Labeled %s.", cmd.EntryID)
			if label == nil {
				message = fmt.Sprintf("Cleared label on %s.", cmd.EntryID)
			}
			m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: message})
			return m, m.commitStaticOutput()
		}
		if err := mgr.Refresh(); err != nil {
			return m.treeError(err)
		}
		m.treeNodes = session.BuildTree(mgr.Document())
		m.treeLeafID = mgr.LeafID()
		m.treeTotal = len(mgr.Document().Entries)
		m.refreshTreeRows(m.treeQuery)
		return m, nil
	case "go":
		return m.treeGo(mgr, cmd.EntryID, cmd.Summary)
	}
	m.treeNodes = session.BuildTree(mgr.Document())
	opts, err := session.UpdateTreeOptions(m.treeNodes, m.treeOptions, cmd)
	if err != nil {
		return m.treeError(err)
	}
	m.treeOptions = opts
	return m.openTreeDialog(mgr, cmd.Text, cmd.Summary)
}

func (m Model) openTreeDialog(mgr *session.Manager, query string, summary *string) (tea.Model, tea.Cmd) {
	m.treeTotal = len(mgr.Document().Entries)
	m.treeLeafID = mgr.LeafID()
	m.refreshTreeRows(query)
	m.treeSummary = summary
	if !m.treeDialog {
		m.treeFocusedID = m.treeLeafID
	}
	m.treeDialog = true
	return m, nil
}

func (m Model) treeGo(mgr *session.Manager, entryID string, summary *string) (tea.Model, tea.Cmd) {
	plan, err := session.PrepareBranchSummary(mgr, entryID)
	if err != nil {
		return m.treeError(err)
	}
	runtime, err := m.prepareSessionRuntime(plan.TargetState)
	if err != nil {
		return m.treeError(err)
	}
	if summary == nil {
		if err := mgr.CommitNavigation(plan, "", ""); err != nil {
			return m.treeError(err)
		}
		return m.rebuildTreeConversation(entryID, plan.Navigation.Input, runtime)
	}
	if m.client == nil {
		return m.treeError(errors.New(ClientNotReady))
	}
	ctx, cancel := context.WithCancel(m.lifeCtx)
	m.treeNavigating = true
	m.treeDialog = false
	m.cancelStream = cancel
	client := m.client
	return m, tea.Batch(func() tea.Msg {
		text, err := session.GenerateBranchSummary(ctx, plan, client, session.BranchSummaryOptions{Description: *summary})
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			err = mgr.CommitNavigation(plan, text, *summary)
		}
		return treeNavigateDoneMsg{runtime: runtime, entryID: entryID, input: plan.Navigation.Input, err: err}
	}, m.spinner.Tick)
}

func (m Model) finishTreeNavigate(msg treeNavigateDoneMsg) (tea.Model, tea.Cmd) {
	m.treeNavigating = false
	if m.cancelStream != nil {
		m.cancelStream()
		m.cancelStream = nil
	}
	if msg.err != nil {
		return m.treeError(msg.err)
	}
	return m.rebuildTreeConversation(msg.entryID, msg.input, msg.runtime)
}

// rebuildTreeConversation rotates the transcript to the selected leaf the way
// /rewind does: interrupt the foreground, rebuild the conversation and goal
// state, remount the static transcript, then prefill the trimmed child input.
func (m Model) rebuildTreeConversation(entryID, input string, runtime sessionRuntime) (tea.Model, tea.Cmd) {
	wd := m.getWorkDir()
	saved, err := session.LoadSession(wd, m.sessionID)
	if err != nil {
		return m.treeError(err)
	}
	replay, chat, err := restoreTranscript(saved)
	if err != nil {
		return m.treeError(err)
	}
	m.interruptForeground()
	m.stopMemoryTasks()
	m.applySessionRuntime(runtime)
	m.pendingMessages = nil
	m.steeringPending = nil
	m.queuePaused = false
	m.subagents = nil
	m.chatMessages = nil
	m.committedUpTo = 0
	m.conversation.Reset()

	m.conversation.AppendMessages(replay)
	m.injectSessionContext()
	m.chatMessages = chat
	m.invalidateGoal()
	if m.ag != nil {
		m.ag.FileStateCache.Clear()
		m.ag.GoalManager = m.currentGoal()
	}
	m.treeDialog = false
	m.treeNodes = nil
	m.treeVisible = nil
	m.treeLeafID = ""
	m.chatMessages = append(m.chatMessages, chatMessage{
		role:    "system",
		content: fmt.Sprintf("⟲ Navigated to %s (%d messages).", entryID, len(replay)),
	})
	if input != "" {
		m.editor.SetValue(input)
		m.editor.pastes = nil
		m.historyIndex = 0
		m.historyDraft = nil
		m.resizeInput()
	}
	commitText := m.renderTranscriptHeader() + "\n" + m.renderMessagesRange(0, len(m.chatMessages))
	m.committedUpTo = len(m.chatMessages)
	return m, tea.Batch(
		func() tea.Msg { return tea.ClearScreen() },
		tea.Println(commitText),
	)
}

func (m *Model) refreshTreeRows(query string) {
	rows, err := session.TreeRows(m.treeNodes, m.treeLeafID, query, m.treeOptions)
	if err == nil {
		m.treeVisible = rows
		m.treeQuery = query
	}
}

func treeLabel(row session.TreeRow, width int) string {
	depth := min(6, max(0, width/6))
	marker := "·"
	if row.HasChildren {
		marker = "▾"
		if row.Folded {
			marker = "▸"
		}
	}
	if row.Depth > depth {
		marker = "…" + marker
	}
	return strings.Repeat("  ", min(depth, row.Depth)) + marker + " " + row.Label
}

func treeRowIndex(rows []session.TreeRow, id string) int {
	for i, row := range rows {
		if row.ID == id {
			return i
		}
	}
	return 0
}

func (m *Model) applyTreeOptions(cmd *session.TreeCommand) {
	opts, err := session.UpdateTreeOptions(m.treeNodes, m.treeOptions, cmd)
	if err == nil {
		m.treeOptions = opts
		m.refreshTreeRows(m.treeQuery)
	}
}

func (m Model) handleTreeDialog(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	rows := m.treeVisible
	cursor := treeRowIndex(rows, m.treeFocusedID)
	switch msg.String() {
	case "esc":
		m.treeDialog = false
		return m, nil
	case "up", "down":
		if len(rows) > 0 {
			next := cursor - 1
			if msg.String() == "down" {
				next = cursor + 1
			}
			m.treeFocusedID = rows[(next+len(rows))%len(rows)].ID
		}
		return m, nil
	case "enter":
		if len(rows) == 0 {
			return m, nil
		}
		mgr, err := session.Open(m.getWorkDir(), m.sessionID)
		if err != nil {
			return m.treeError(err)
		}
		return m.treeGo(mgr, rows[cursor].ID, m.treeSummary)
	case "left", "right":
		if cursor < len(rows) && rows[cursor].HasChildren {
			action := "fold"
			if msg.String() == "right" {
				action = "unfold"
			}
			m.applyTreeOptions(&session.TreeCommand{Action: action, EntryID: rows[cursor].ID})
		}
		return m, nil
	case "ctrl+f":
		filter := m.treeOptions.Filter
		if filter == "" {
			filter = "all"
		}
		index := 0
		for i, name := range treeFilters {
			if name == filter {
				index = i
				break
			}
		}
		m.treeOptions.Filter = treeFilters[(index+1)%len(treeFilters)]
		m.refreshTreeRows(m.treeQuery)
		return m, nil
	case "ctrl+l":
		m.treeOptions.LabeledOnly = !m.treeOptions.LabeledOnly
		m.refreshTreeRows(m.treeQuery)
		return m, nil
	case "ctrl+e", "ctrl+o":
		action := "fold"
		if msg.String() == "ctrl+o" {
			action = "unfold"
		}
		m.applyTreeOptions(&session.TreeCommand{Action: action, All: true})
		return m, nil
	default:
		nextQuery := utils.TruncateUTF16(updateSelectorQuery(m.treeQuery, msg), session.MaxSessionSearchChars)
		if nextQuery != m.treeQuery {
			m.refreshTreeRows(nextQuery)
		}
		return m, nil
	}
}

func (m Model) renderTreeDialog() string {
	if !m.treeDialog {
		return ""
	}
	rows := m.treeVisible
	cursor := treeRowIndex(rows, m.treeFocusedID)

	filter := m.treeOptions.Filter
	if filter == "" {
		filter = "all"
	}
	title := "Session tree · " + filter
	if m.treeOptions.LabeledOnly {
		title += " · labels + active branch"
	}
	return renderSelectorList(selectorListParams{
		title:        title,
		hint:         "Ctrl+F filter · Ctrl+L labels + branch · ←/→ fold · Ctrl+E/O fold/unfold all · Enter navigate · Esc cancel",
		query:        m.treeQuery,
		emptyText:    "No matching entries",
		itemCount:    len(rows),
		itemHeight:   2,
		totalCount:   m.treeTotal,
		cursor:       cursor,
		searchActive: true,
		width:        m.width,
		rows:         m.dialogAvailableRows(),
		renderRows: func(start, count, width int) string {
			var sb strings.Builder
			for i := start; i < start+count && i < len(rows); i++ {
				row := rows[i]
				detail := row.Detail
				if row.Current {
					detail += " · current"
				} else if row.OnCurrentPath {
					detail += " · active branch"
				}
				sb.WriteString(renderSelectorListRow(selectorListRowParams{
					label:     treeLabel(row, width),
					detail:    detail,
					hasDetail: true,
					focused:   i == cursor,
					current:   row.Current,
					width:     width,
				}))
			}
			return sb.String()
		},
	})
}
