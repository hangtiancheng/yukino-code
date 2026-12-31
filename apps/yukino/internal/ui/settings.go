package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

type settingsDialog struct {
	query, focused, failure string
	persist                 bool
}

type settingRow struct {
	key, label string
	value      any
	choices    []any
}

func (r settingRow) display() string {
	if r.key == "theme" {
		switch r.value {
		case "dark":
			return "Mocha · Dark"
		case "light":
			return "Latte · Light"
		default:
			return "System"
		}
	}
	if v, ok := r.value.(bool); ok {
		if v {
			return "On"
		}
		return "Off"
	}
	return plainTerminalLine(fmt.Sprint(r.value))
}

func (m Model) settingsRows() ([]settingRow, int, int) {
	p := m.preferences
	boolean := []any{true, false}
	delivery := []any{"all", "one-at-a-time"}
	padding := []any{0, 1, 2, 3}
	rows := []settingRow{
		{"model", "Model", m.getModelName(), nil},
		{"thinking", "Thinking", m.thinkingLevel(), nil},
		{"theme", "Theme", p.Theme, []any{"auto", "dark", "light"}},
		{"auto_compaction", "Automatic compaction", p.AutoCompaction, boolean},
		{"auto_retry", "Automatic retry", p.AutoRetry, boolean},
		{"steering_mode", "Steering delivery", p.SteeringMode, delivery},
		{"follow_up_mode", "Follow-up delivery", p.FollowUpMode, delivery},
		{"code_mode.mode", "Tool presentation", p.CodeMode.Mode, []any{"off", "on", "only"}},
		{"code_mode.inline_budget", "Inline declarations (characters)", p.CodeMode.InlineBudget, []any{0, 4000, 12000, 24000, 48000}},
		{"display.show_thinking", "Show thinking", p.Display.ShowThinking, boolean},
		{"display.expanded_tools", "Expand tool output", p.Display.ExpandedTools, []any{false, true}},
		{"display.editor_padding", "Editor padding", p.Display.EditorPadding, padding},
		{"display.output_padding", "Output padding", p.Display.OutputPadding, padding},
		{"display.autocomplete_max_visible", "Completion rows", p.Display.AutocompleteMaxVisible, []any{3, 5, 8, 12, 20}},
	}
	total := len(rows)
	query := strings.ToLower(m.settings.query)
	filtered := rows[:0]
	cursor := 0
	for _, row := range rows {
		if query != "" && !strings.Contains(strings.ToLower(fmt.Sprint(row.label, " ", row.value, " ", row.display())), query) {
			continue
		}
		if row.key == m.settings.focused {
			cursor = len(filtered)
		}
		filtered = append(filtered, row)
	}
	return filtered, cursor, total
}

func (m *Model) applyPreferences(p config.RuntimePreferences) {
	if m.preferences.CodeMode != p.CodeMode {
		code_mode.Configure(m.registry, p.CodeMode)
	}
	if m.preferences.Theme != p.Theme {
		mode := ThemeMode(p.Theme)
		if p.Theme == "auto" {
			mode = m.detectedTheme
		}
		SetThemeMode(mode)
	}
	m.preferences = p
	m.toolsExpanded = p.Display.ExpandedTools
	m.editor.SetWidth(max(1, m.width-2*m.editorPadding()))
	if m.ag != nil {
		m.ag.SetPreferences(p)
	}
	if m.steeringAgent != nil {
		m.steeringAgent.SetPreferences(p)
	}
}

func (m Model) editorPadding() int {
	return min(m.preferences.Display.EditorPadding, max(0, (m.width-1)/2))
}
func (m Model) outputPadding() int {
	return min(m.preferences.Display.OutputPadding, max(0, (m.width-1)/2))
}

func (m Model) handleSettings(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.settings
	switch key.Type {
	case tea.KeyEsc:
		m.settings = nil
		return m, nil
	case tea.KeyCtrlS:
		s.persist = !s.persist
		return m, nil
	case tea.KeyUp, tea.KeyDown, tea.KeyLeft, tea.KeyRight, tea.KeyEnter:
	default:
		s.query = updateSelectorQuery(s.query, key)
		return m, nil
	}
	rows, cursor, _ := m.settingsRows()
	if len(rows) == 0 {
		return m, nil
	}
	direction := 1
	if key.Type == tea.KeyLeft || key.Type == tea.KeyUp {
		direction = -1
	}
	if key.Type == tea.KeyUp || key.Type == tea.KeyDown {
		s.focused = rows[(cursor+direction+len(rows))%len(rows)].key
		return m, nil
	}
	row := rows[cursor]
	switch row.key {
	case "model":
		m.settings = nil
		return m.openModelDialog()
	case "thinking":
		m.settings = nil
		return m.openThinkingDialog()
	}
	index := slices.Index(row.choices, row.value)
	value := row.choices[(index+direction+len(row.choices))%len(row.choices)]
	group, field, nested := strings.Cut(row.key, ".")
	if nested {
		value = map[string]any{field: value}
	}
	raw, err := json.Marshal(map[string]any{group: value})
	if err != nil {
		s.failure = err.Error()
		return m, nil
	}
	patch, err := config.ParsePreferencesPatch(raw)
	if err == nil && s.persist {
		_, err = config.SavePreferences(m.configPath, patch)
	}
	if err != nil {
		s.failure = err.Error()
		return m, nil
	}
	s.failure = ""
	m.applySetting(row.key, patch)
	if group == "theme" || group == "display" {
		return m, tea.Sequence(tea.ClearScreen, tea.Println(m.renderTranscriptHeader()+"\n"+m.renderMessagesRange(0, m.committedUpTo)))
	}
	return m, nil
}

func (m *Model) applySetting(key string, patch *config.PreferencesPatch) {
	group, _, _ := strings.Cut(key, ".")
	if m.settingSources == nil {
		m.settingSources = make(map[string]string)
	}
	m.settingSources[group] = "override"
	if m.settingOverrides == nil {
		m.settingOverrides = make(map[string]*config.PreferencesPatch)
	}
	m.settingOverrides[key] = patch
	m.applyPreferences(config.MergePreferences(m.preferences, patch))
}

func (m Model) renderSettings() string {
	rows, cursor, total := m.settingsRows()
	scope := "Session override"
	if m.settings.persist {
		scope += " + save globally"
	}
	labelWidth := 0
	for _, row := range rows {
		labelWidth = max(labelWidth, len(row.label))
	}
	return renderSelectorList(selectorListParams{
		title: "Settings", subtitle: scope + " · model choices are saved with the session", failure: m.settings.failure,
		query: m.settings.query, cursor: cursor, itemCount: len(rows), totalCount: total, itemHeight: 1, emptyText: "No matching settings", searchActive: true,
		hint: "←/→ change · Ctrl+S save scope · Enter change · Esc close", width: m.width, rows: m.dialogAvailableRows(),
		renderRows: func(start, count, width int) string {
			var out strings.Builder
			for i := start; i < min(start+count, len(rows)); i++ {
				row := rows[i]
				label := row.display() + "  " + row.label
				if width >= 54 {
					label = fmt.Sprintf("%-*s  %s", labelWidth, row.label, row.display())
				}
				group, _, _ := strings.Cut(row.key, ".")
				source := m.settingSources[group]
				switch source {
				case "global":
					source = "user"
				case "override":
					source = "session/invocation"
				case "":
					source = "default"
				}
				if row.key == "model" || row.key == "thinking" {
					source = "session"
				}
				out.WriteString(renderSelectorListRow(selectorListRowParams{label: label, description: source, focused: i == cursor, width: width}))
			}
			return out.String()
		},
	})
}
