package ui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type sessionPicker struct {
	rows                                  []session.ProjectSessionInfo
	cwd, currentID, query, order          string
	focused                               sessionIdentity
	cache                                 *sessionSearch
	all, archived, named, hidePaths, help bool
	action, draft, failure                string
	target                                session.ProjectSessionInfo
}

type sessionIdentity struct{ project, id string }

func sessionKey(s session.ProjectSessionInfo) sessionIdentity {
	return sessionIdentity{s.ProjectKey, s.ID}
}

type sessionSearch struct {
	opts               session.SessionFilterOptions
	named              bool
	order, query       string
	available, results []session.ProjectSessionInfo
	index              *Fuse[session.ProjectSessionInfo]
	cursor             map[sessionIdentity]int
}

func (p *sessionPicker) current(s session.ProjectSessionInfo) bool {
	return s.Cwd == p.cwd && s.ID == p.currentID
}

func (p *sessionPicker) focusCurrent() {
	p.focused = sessionIdentity{}
	for _, s := range p.rows {
		if p.current(s) {
			p.focused = sessionKey(s)
			return
		}
	}
}

func (m Model) handleResume(args string) (tea.Model, tea.Cmd) {
	cmd, err := session.ParseResumeCommand(args)
	if err != nil {
		return m.inputError(err)
	}
	wd, err := utils.CanonicalPath(".", 0)
	if err != nil {
		return m.inputError(err)
	}
	if cmd.Action == "picker" {
		p := &sessionPicker{rows: session.ListAllSessions(), cwd: wd, currentID: m.sessionID, order: "recent", query: cmd.Query, all: cmd.AllProjects, archived: cmd.IncludeArchived}
		p.focusCurrent()
		m.resume = p
		return m, nil
	}
	return m.resumeTarget(wd, cmd.Target)
}

type restorationMsg struct {
	prepared                     *session.PreparedRestoration
	confirmed, chooseDestination bool
}

func (m Model) resumeTarget(wd string, target session.ResumeTargetPayload) (tea.Model, tea.Cmd) {
	m.resume = nil
	if target.Cwd == "" && target.Destination == "" && !target.Copy {
		return m.doResumeSession(wd, target.ID)
	}
	prepared, chooseDestination, err := session.PrepareInteractiveResume(wd, target)
	if err != nil {
		return m.inputError(err)
	}
	if !prepared.Copy && prepared.SourceCwd == wd {
		return m.doResumeSession(wd, target.ID)
	}
	return m.confirmRestoration(prepared, chooseDestination)
}

func (m Model) confirmRestoration(p *session.PreparedRestoration, chooseDestination bool) (tea.Model, tea.Cmd) {
	action, title := "restore", "Restore session"
	if p.Copy {
		action, title = "copy", "Copy to a new identity"
	}
	question := fmt.Sprintf("%s %s?\nSource: %s\nDestination: %s\nRevision: %d\nProject resources require their own trust approval; source data is preserved.", title, p.SourceSessionID, p.SourceCwd, p.Destination, p.SourceRevision)
	if chooseDestination {
		action = "copy here"
		question = fmt.Sprintf("The original directory is missing. Copy session %s from %s to the existing current directory %s? The source is preserved.", p.SourceSessionID, p.SourceCwd, p.Destination)
	}
	ch := make(chan tools.QuestionResponse, 1)
	m.enqueueAsk(tools.AskUserRequest{Questions: []tools.Question{tools.ChoiceQuestion(question, []string{action, "cancel"}, false)}, ResponseCh: ch})
	life := m.lifeCtx
	return m, func() tea.Msg {
		select {
		case response := <-ch:
			return restorationMsg{p, response.Answers[question] == action, chooseDestination}
		case <-life.Done():
			return nil
		}
	}
}

func (m Model) finishRestoration(msg restorationMsg) (tea.Model, tea.Cmd) {
	if !msg.confirmed {
		m.chatMessages = append(m.chatMessages, chatMessage{role: "system", content: "Session restoration canceled; source preserved."})
		return m, nil
	}
	p := msg.prepared
	if err := p.AssertCurrent(); err != nil {
		return m.inputError(err)
	}
	if msg.chooseDestination {
		return m.confirmRestoration(p, false)
	}
	wd, err := utils.CanonicalPath(".", 0)
	if err != nil {
		return m.inputError(err)
	}
	if p.Destination != wd {
		m.ProjectSwitch = p
		return m, tea.Quit
	}
	restored, err := session.RestoreCopy(p)
	if err != nil {
		return m.inputError(err)
	}
	return m.doResumeSession(restored.Cwd, restored.ID)
}

func (p *sessionPicker) matches() ([]session.ProjectSessionInfo, int, int) {
	opts := session.SessionFilterOptions{Cwd: p.cwd, AllProjects: p.all, IncludeArchived: p.archived}
	c := p.cache
	if c == nil || c.named != p.named || c.order != p.order || c.opts.AllProjects != p.all || c.opts.IncludeArchived != p.archived || c.opts.Cwd != p.cwd {
		c = &sessionSearch{opts: opts, named: p.named, order: p.order}
		p.cache = c
		rows, _ := session.FilterProjectSessions(p.rows, opts)
		if p.named {
			rows = slices.DeleteFunc(rows, func(s session.ProjectSessionInfo) bool { return strings.TrimSpace(s.Name) == "" })
		}
		slices.SortStableFunc(rows, func(a, b session.ProjectSessionInfo) int {
			var result int
			switch p.order {
			case "modified":
				result = cmp.Compare(b.ModTime.UnixMilli(), a.ModTime.UnixMilli())
			case "name":
				result = strings.Compare(strings.ToLower(cmp.Or(a.Name, a.FirstMessage)), strings.ToLower(cmp.Or(b.Name, b.FirstMessage)))
			default:
				result = cmp.Compare(b.ActivityMillis(), a.ActivityMillis())
			}
			return cmp.Or(result, strings.Compare(a.ID, b.ID))
		})
		c.available = rows
	}
	query := strings.TrimSpace(p.query)
	if c.cursor == nil || c.query != query {
		rows := c.available
		if query != "" {
			for _, term := range strings.Fields(query) {
				if strings.HasPrefix(term, "name:") || strings.HasPrefix(term, "tag:") || strings.HasPrefix(term, "project:") {
					opts.Query = query
					break
				}
			}
			if opts.Query != "" {
				rows, _ = session.FilterProjectSessions(rows, opts)
			} else {
				if c.index == nil {
					keys := []fuseKey[session.ProjectSessionInfo]{
						{get: func(s session.ProjectSessionInfo) (string, bool) { return s.ID, true }},
						{get: func(s session.ProjectSessionInfo) (string, bool) { return s.FirstMessage, true }},
						{get: func(s session.ProjectSessionInfo) (string, bool) { return s.Name, true }},
						{get: func(s session.ProjectSessionInfo) (string, bool) { return strings.Join(s.Tags, " "), true }},
						{get: func(s session.ProjectSessionInfo) (string, bool) { return s.Cwd, true }},
					}
					c.index = NewFuse(rows, keys, 0.35, true)
				}
				rows = c.index.search(query, false)
			}
		}
		c.query, c.results = query, rows
		c.cursor = make(map[sessionIdentity]int, len(rows))
		for i, s := range rows {
			c.cursor[sessionKey(s)] = i
		}
	}
	return c.results, c.cursor[p.focused], len(c.available)
}

const activeSessionDeleteError = "Switch away from the current session before deleting it"

func (p *sessionPicker) save() error {
	s := p.target
	if p.action == "rename" {
		manager, err := session.Open(s.Cwd, s.ID)
		if err != nil {
			return err
		}
		return manager.Rename(strings.TrimSpace(p.draft))
	}
	if p.current(s) {
		return errors.New(activeSessionDeleteError)
	}
	target := session.StorageTarget{Cwd: s.Cwd, SessionID: s.ID}
	plan, err := session.PlanMaintenance(target, "delete")
	if err != nil {
		return err
	}
	_, err = session.ExecuteMaintenance(target, plan, session.MaintenanceConfirmation{Confirmed: true, PlanID: plan.PlanID})
	return err
}

func (m Model) handleResumeDialog(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.resume
	key := msg.String()
	if p.action != "" {
		if key == "esc" || p.action == "delete" && strings.EqualFold(key, "n") {
			p.action, p.failure = "", ""
		} else if p.action == "rename" && key == "enter" || p.action == "delete" && strings.EqualFold(key, "y") {
			if err := p.save(); err != nil {
				p.failure = err.Error()
				return m, nil
			}
			p.rows = session.ListAllSessions()
			p.cache = nil
			p.action, p.failure = "", ""
		} else if p.action == "rename" {
			p.draft = utils.TruncateUTF16(updateSelectorQuery(p.draft, msg), session.MaxMetadataText)
		}
		return m, nil
	}
	if strings.HasPrefix(key, "ctrl+") {
		p.failure = ""
	}
	switch key {
	case "esc":
		m.resume = nil
	case "ctrl+a":
		p.all = !p.all
	case "ctrl+x":
		p.archived = !p.archived
	case "ctrl+n":
		p.named = !p.named
	case "ctrl+p":
		p.hidePaths = !p.hidePaths
	case "ctrl+k":
		p.help = !p.help
	case "ctrl+s":
		switch p.order {
		case "recent":
			p.order = "modified"
		case "modified":
			p.order = "name"
		default:
			p.order = "recent"
		}
	case "ctrl+r", "ctrl+d", "up", "down", "enter":
		rows, cursor, _ := p.matches()
		if len(rows) == 0 {
			return m, nil
		}
		s := rows[cursor]
		switch key {
		case "ctrl+r":
			p.action, p.target, p.draft = "rename", s, s.Name
		case "ctrl+d":
			if p.current(s) {
				p.failure = activeSessionDeleteError
			} else {
				p.action, p.target = "delete", s
			}
		case "up", "down":
			step := 1
			if key == "up" {
				step = -1
			}
			p.focused = sessionKey(rows[(cursor+step+len(rows))%len(rows)])
		case "enter":
			return m.resumeTarget(p.cwd, session.ResumeTargetPayload{ID: s.ID, Cwd: s.Cwd})
		}
	default:
		query := utils.TruncateUTF16(updateSelectorQuery(p.query, msg), session.MaxSessionSearchChars)
		if query != p.query {
			p.query, p.focused = query, sessionIdentity{}
			if strings.TrimSpace(query) == "" {
				p.focusCurrent()
			}
		}
	}
	return m, nil
}

// formatSessionAgo mirrors formatRelativeTime in src/ui/session-selector.tsx.
func formatSessionAgo(t time.Time) string {
	seconds := int64(time.Since(t).Seconds())
	if seconds < 0 {
		seconds = 0
	}
	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds ago", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dm ago", seconds/60)
	case seconds < 86400:
		return fmt.Sprintf("%dh ago", seconds/3600)
	default:
		return fmt.Sprintf("%dd ago", seconds/86400)
	}
}

func (m Model) renderResumeDialog() string {
	p := m.resume
	if p == nil {
		return ""
	}
	matches, cursor, total := p.matches()
	title, scope, names, archive := "Resume session", "This project", "all names", "active"
	if p.all {
		scope = "All projects"
		title += " · all projects"
	}
	title += " · " + p.order
	if p.named {
		names = "named only"
		title += " · named"
	}
	if p.archived {
		archive = "including archived"
		title += " · archived"
	}
	subtitle := strings.Join([]string{scope, p.order, names, archive}, " · ")
	hint := "↑↓ · Enter resume · Ctrl+R rename · Ctrl+D delete · Ctrl+K help · Esc"
	query, label, placeholder := p.query, "", ""
	var help []string
	if p.action != "" {
		name := cmp.Or(p.target.Name, p.target.FirstMessage, p.target.ID)
		subtitle = name + " · " + p.target.Cwd
		if p.action == "rename" {
			title, hint = "Rename session · "+name, "Enter save · Esc cancel · Ctrl+U clear"
			query, label, placeholder = p.draft, "Name: ", "type a name"
		} else {
			title, hint = "Delete session · "+name, "Y delete · N/Esc cancel"
		}
	} else if p.help {
		help = []string{"Ctrl+A scope · Ctrl+S sort · Ctrl+N named", "Ctrl+P paths · Ctrl+X archived · Ctrl+K hide help", "Search name:/tag:/project: · Ctrl+U clear"}
	}
	emptyText := "No saved sessions"
	if strings.TrimSpace(p.query) != "" {
		emptyText = "No matching sessions"
	}
	return renderSelectorList(selectorListParams{
		title: title, subtitle: subtitle, hint: hint, help: help, failure: p.failure,
		query: query, queryLabel: label, queryPlaceholder: placeholder, emptyText: emptyText,
		itemCount: len(matches), itemHeight: 2, totalCount: total, cursor: cursor,
		searchActive: p.action != "delete", width: m.width, rows: m.dialogAvailableRows(),
		renderRows: func(start, count, width int) string {
			var sb strings.Builder
			for i := start; i < start+count && i < len(matches); i++ {
				s := matches[i]
				label := s.Name
				if label == "" {
					label = s.FirstMessage
				}
				if label == "" {
					label = "(empty session)"
				}
				activity := "no user messages"
				if s.LastUserMessageTime != nil {
					activity = formatSessionAgo(*s.LastUserMessageTime)
				}
				detail := fmt.Sprintf("%s · %d messages · %s", s.ID, s.MessageCount, activity)
				if !p.hidePaths {
					detail += " · " + s.Cwd
				}
				if len(s.Tags) > 0 {
					detail += " · #" + strings.Join(s.Tags, " #")
				}
				if s.Archived {
					detail += " · archived"
				}
				sb.WriteString(renderSelectorListRow(selectorListRowParams{
					label:     label,
					detail:    detail,
					hasDetail: true,
					focused:   i == cursor,
					current:   p.current(s),
					width:     width,
				}))
			}
			return sb.String()
		},
	})
}

func (m Model) doResumeSession(wd, targetID string) (tea.Model, tea.Cmd) {
	saved, err := code_mode.LoadForResume(wd, targetID, true)
	if err != nil {
		return m.inputError(fmt.Errorf("Failed to load session %q: %w", targetID, err))
	}
	if len(saved) == 0 {
		m.chatMessages = append(m.chatMessages, chatMessage{
			role:    "error",
			content: fmt.Sprintf("Session %q not found or empty.", targetID),
		})
		return m, nil
	}

	replay, chat, err := restoreTranscript(saved)
	if err != nil {
		return m.inputError(err)
	}
	state := session.LatestRuntimeState(saved)
	runtime, err := m.prepareSessionRuntime(state)
	if err != nil {
		return m.inputError(err)
	}
	if name := m.Invocation.Name; name != "" {
		if err := session.UpdateMetadata(wd, targetID, session.MetadataUpdate{Name: &name}); err != nil {
			return m.inputError(err)
		}
	}
	if err := m.switchSession(targetID, runtime); err != nil {
		return m.inputError(err)
	}
	m.updateDismissed = true
	m.injectSessionContext()
	m.chatMessages = append(m.chatMessages, chat...)
	m.conversation.AppendMessages(replay)
	m.chatMessages = append(m.chatMessages, chatMessage{
		role:    "system",
		content: fmt.Sprintf("Resumed session %s (%d messages).", targetID, len(replay)),
	})
	// Resuming remounts the transcript in the reference (the Static key
	// changes with the session id): clear the screen and replay under a
	// fresh header.
	commitText := m.renderTranscriptHeader() + "\n" + m.renderMessagesRange(0, len(m.chatMessages))
	m.committedUpTo = len(m.chatMessages)
	return m, tea.Batch(
		func() tea.Msg { return tea.ClearScreen() },
		tea.Println(commitText),
	)
}
