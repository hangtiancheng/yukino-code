package ui

import (
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestTerminalContracts(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check-terminal with workspace dependencies installed")
	}
	t.Setenv("TSX_TSCONFIG_PATH", "../../../../packages/yukino/tsconfig.json")
	out, err := exec.CommandContext(t.Context(), "node", "--import", "tsx", "../../tests/check-terminal-contracts.ts").Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Log(string(exit.Stderr))
		}
		t.Fatal(err)
	}
	var suite struct {
		Palettes    struct{ Dark, Light ThemePalette }
		ModeDisplay map[string]string
		Cycle       []string
		Previews    []struct {
			Name, Text, Expected string
			Width                int
		}
		Layouts []struct {
			Lines []string
			Width int
			Rows  [][]string
		}
		Labels []struct {
			Row      session.TreeRow
			Width    int
			Expected string
		}
		Markdown []struct {
			Source, Expected string
			Width            int
		}
		Summary   bootstrap.InteractionSummary
		Summaries []struct {
			Columns  int
			Expected string
		}
		Commands    []string
		Definitions []struct {
			Name, Type, Description, Agent string
			Steerable                      bool
		}
		Cases     []struct{ Input, Name, Args string }
		Templates []struct {
			Args, Body, Rendered string
			Parsed               []string
		}
		Preferences []struct {
			Patch    json.RawMessage
			Expected *config.RuntimePreferences
		}
		Frames []struct {
			Rows            int
			Subtitle, Title bool
			Expected        struct {
				Borders, Title, Hint, Detail, Gap bool
				Height                            int
			}
		}
		Windows  []struct{ Items, Cursor, Count, Start int }
		Queries  []struct{ Input, Append, Remove string }
		Question tools.Question
	}
	if err := json.Unmarshal(out, &suite); err != nil {
		t.Fatal(err)
	}
	if suite.Palettes != Palettes || !reflect.DeepEqual(suite.ModeDisplay, ModeDisplay) || !slices.Equal(suite.Cycle, PermissionModeCycle) {
		t.Error("theme or permission modes differ")
	}
	for _, p := range suite.Previews {
		if got := plainTerminalText(formatToolOutputPreview(p.Name, p.Text, p.Width)); got != p.Expected {
			t.Errorf("%s preview width %d got %q want %q", p.Name, p.Width, got, p.Expected)
		}
	}
	for _, l := range suite.Labels {
		if got := treeLabel(l.Row, l.Width); got != l.Expected {
			t.Errorf("tree label %q want %q", got, l.Expected)
		}
	}
	for _, l := range suite.Layouts {
		var rows [][]string
		for _, row := range layoutInputRows(l.Lines, l.Width, nil) {
			var texts []string
			for _, cell := range row.cells {
				texts = append(texts, cell.text)
			}
			rows = append(rows, texts)
		}
		if !reflect.DeepEqual(rows, l.Rows) {
			t.Errorf("input layout width %d got %q want %q", l.Width, rows, l.Rows)
		}
	}
	if len(suite.Markdown) == 0 || len(suite.Summaries) == 0 {
		t.Fatal("missing live terminal fixtures")
	}
	t.Logf("%d Markdown layouts and %d interaction summaries", len(suite.Markdown), len(suite.Summaries))
	for _, c := range suite.Markdown {
		if got := plainTerminalText(renderMarkdownText(c.Source, c.Width, "assistant", false)); got != c.Expected {
			t.Errorf("markdown %q width %d got %q, want %q", c.Source, c.Width, got, c.Expected)
		}
	}
	for _, c := range suite.Summaries {
		if got := RenderInteractionSummary(suite.Summary, c.Columns, false, time.UnixMilli(16000)); got != c.Expected {
			t.Errorf("width %d got %q, want %q", c.Columns, got, c.Expected)
		}
	}
	registry := commands.CreateDefaultRegistry()
	var names []string
	for _, command := range registry.ListCommands() {
		names = append(names, command.Name)
	}
	if !slices.Equal(names, suite.Commands) {
		t.Errorf("commands %v, expected %v", names, suite.Commands)
	}
	for _, want := range suite.Definitions {
		got := registry.Find(want.Name)
		if got == nil || string(got.Type) != want.Type || got.Description != want.Description || got.Agent != want.Agent || got.Steerable() != want.Steerable {
			t.Errorf("command %+v, want %+v", got, want)
		}
	}
	for _, c := range suite.Cases {
		cmd := commands.Resolve(c.Input, registry)
		if cmd == nil || cmd.Name != c.Name || cmd.Args != c.Args {
			t.Errorf("resolve %q: %+v, expected %+v", c.Input, cmd, c)
		}
	}
	for _, c := range suite.Templates {
		if got := commands.ParseCommandArgs(c.Args); !slices.Equal(got, c.Parsed) {
			t.Errorf("parse %q: %q, expected %q", c.Args, got, c.Parsed)
		}
		if got := commands.RenderBody(c.Body, c.Args); got != c.Rendered {
			t.Errorf("render %q: %q, expected %q", c.Args, got, c.Rendered)
		}
	}
	for _, c := range suite.Preferences {
		patch, err := config.ParsePreferencesPatch(c.Patch)
		if (err == nil) != (c.Expected != nil) || err == nil && config.MergePreferences(config.DefaultRuntimePreferences(), patch) != *c.Expected {
			t.Errorf("patch %s: %v, expected %+v", c.Patch, err, c.Expected)
		}
	}
	for _, c := range suite.Frames {
		e := c.Expected
		if got := frameChrome(c.Rows, c.Subtitle, c.Title); got != (selectorChromeSpec{e.Borders, e.Title, e.Hint, e.Detail, e.Gap, e.Height}) {
			t.Errorf("frame %+v: %+v", c, got)
		}
	}
	for _, c := range suite.Windows {
		if got := getListWindowStart(c.Items, c.Cursor, c.Count); got != c.Start {
			t.Errorf("window %+v: %d", c, got)
		}
	}
	for _, c := range suite.Queries {
		if got := updateSelectorQuery("a", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(c.Input)}); got != c.Append {
			t.Errorf("append %+v: %q", c, got)
		}
		if got := updateSelectorQuery(c.Input, tea.KeyMsg{Type: tea.KeyBackspace}); got != c.Remove {
			t.Errorf("remove %+v: %q", c, got)
		}
	}
	question := bootstrap.TrustQuestion(project.ProjectTrustRequest{Cwd: "/tmp/雪", Manifest: []project.ManifestEntry{{Kind: project.KindSkills}, {Kind: project.KindConfig}, {Kind: project.KindSkills}}})
	if !reflect.DeepEqual(question, suite.Question) {
		t.Errorf("question %+v, expected %+v", question, suite.Question)
	}
	t.Logf("%d commands, %d command inputs, %d templates, %d patches, %d layouts, %d windows, %d search inputs", len(names), len(suite.Cases), len(suite.Templates), len(suite.Preferences), len(suite.Frames), len(suite.Windows), len(suite.Queries))
}

func TestToolContracts(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check-tools with workspace dependencies installed")
	}
	m := runtimeRegistryModel(t)
	t.Setenv("TSX_TSCONFIG_PATH", "../../../../packages/yukino/tsconfig.json")
	data, err := exec.CommandContext(t.Context(), "node", "--import", "tsx", "../../tests/check-tools.ts", "--runtime").Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Log(string(exit.Stderr))
		}
		t.Fatal(err)
	}
	var want []map[string]any
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	for _, tool := range m.registry.ListTools() {
		got = append(got, tool.Schema())
	}
	if len(got) != len(want) {
		t.Fatalf("got %d tools, expected %d", len(got), len(want))
	}
	for i, expected := range want {
		a, err := json.Marshal(got[i])
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(expected)
		if err != nil {
			t.Fatal(err)
		}
		if string(a) != string(b) {
			t.Errorf("schema mismatch for %s: %s, expected %s", got[i]["name"], a, b)
		}
	}
}

func TestDialogContracts(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check-terminal with workspace dependencies installed")
	}
	t.Setenv("TSX_TSCONFIG_PATH", "../../../../packages/yukino/tsconfig.json")
	cmd := exec.CommandContext(t.Context(), "node", "--import", "tsx", "../../tests/check-dialogs.ts")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var suite struct {
		Cwd       string
		Providers []struct {
			Name, Protocol, Model string
			URL                   string `json:"base_url"`
		}
		Models    []llm.DiscoveredModel
		Questions []tools.Question
		Sessions  []session.ProjectSessionInfo
		Commands  []struct {
			Input    string
			Expected *session.ResumeCommand
		}
		Dialogs []struct {
			Footers []struct {
				PermissionMode, View         string
				ContextTokens, ContextWindow int
			}
			Columns, Rows                           int
			Provider, Plan, Ask, Thinking, Settings string
			Models                                  []struct {
				Status ModelPickerStatus
				View   string
			}
			Sessions []struct{ Query, View string }
		}
	}
	if err := json.Unmarshal(data, &suite); err != nil {
		t.Fatal(err)
	}
	if len(suite.Dialogs) == 0 || len(suite.Commands) == 0 {
		t.Fatal("missing live dialog fixtures")
	}
	for _, c := range suite.Commands {
		got, err := session.ParseResumeCommand(c.Input)
		if (err != nil) != (c.Expected == nil) || !reflect.DeepEqual(got, c.Expected) {
			t.Errorf("resume %q: got %+v (%v), want %+v", c.Input, got, err, c.Expected)
		}
	}
	var providers []config.ProviderConfig
	for _, p := range suite.Providers {
		providers = append(providers, config.ProviderConfig{Name: p.Name, Protocol: p.Protocol, BaseURL: p.URL, Model: p.Model})
	}
	for _, d := range suite.Dialogs {
		m := Model{width: d.Columns, providers: providers, selectedProvider: &providers[1], providerDialog: true, providerFocusSet: true, providerFocusURL: providers[1].BaseURL}
		for m.height = 1; m.height < d.Rows+16 && m.dialogAvailableRows() != d.Rows; m.height++ {
		}
		if m.dialogAvailableRows() != d.Rows {
			t.Fatal("unreachable budget", d.Rows)
		}
		check := func(name, got, want string) {
			lines := strings.Split(plainTerminalText(got), "\n")
			for i := range lines {
				lines[i] = strings.TrimRight(lines[i], " ")
			}
			if got := strings.TrimRight(strings.Join(lines, "\n"), "\n"); got != want {
				t.Errorf("%s %dx%d got %q want %q", name, d.Columns, d.Rows, got, want)
			}
		}
		for _, f := range d.Footers {
			check("footer", renderFooter(footerData{mode: f.PermissionMode, contextTokens: f.ContextTokens, contextWindow: f.ContextWindow, inputTokens: 123456, outputTokens: 789, model: "模型", provider: "local", sessionID: "0123456789abcdef", thinking: "high", cwd: suite.Cwd}, d.Columns, 3), strings.TrimRight(f.View, "\n"))
		}
		check("provider", m.renderProviderDialog(), d.Provider)
		check("plan", m.renderPlanApprovalDialog(), d.Plan)
		m.client = &thinkingClient{current: "high", levels: config.ThinkingLevels}
		m.thinkingFocus = "high"
		check("thinking", m.renderThinkingDialog(), d.Thinking)
		m.settings = &settingsDialog{focused: "model"}
		m.preferences = config.DefaultRuntimePreferences()
		check("settings", m.renderSettings(), d.Settings)
		m.settings = nil
		m.enqueueAsk(tools.AskUserRequest{Questions: suite.Questions})
		check("ask", m.renderAskUserDialog(), d.Ask)
		m.askUserDialog = false
		m.modelDialog = true
		m.modelFocusedID = "model"
		for _, tc := range d.Models {
			m.modelState = modelPickerState{status: tc.Status}
			if tc.Status == ModelPickerReady {
				m.modelState.models = suite.Models
			}
			check("model "+string(tc.Status), m.renderModelDialog(), tc.View)
		}
		m.modelDialog = false
		for _, tc := range d.Sessions {
			m.resume = &sessionPicker{cwd: suite.Cwd, rows: suite.Sessions, order: "recent", currentID: "session-1", query: tc.Query}
			m.resume.focusCurrent()
			check("session "+tc.Query, m.renderResumeDialog(), tc.View)
		}
	}
}
