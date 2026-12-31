package ui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type toolBlockInfo struct {
	toolID, toolName         string
	args                     map[string]any
	output, progress, status string
	isError                  bool
	elapsed                  float64
	loading                  bool
}

func isDiffTool(name string) bool { return name == "EditFile" || name == "ApplyPatch" }

func renderDiffLines(output string) string {
	lines := strings.Split(output, "\n")
	for i, line := range lines {
		color := Theme.ToolDiffContext
		if strings.HasPrefix(line, "+ ") {
			color = Theme.ToolDiffAdded
		}
		if strings.HasPrefix(line, "- ") {
			color = Theme.ToolDiffRemoved
		}
		lines[i] = paint(line, color)
	}
	return strings.Join(lines, "\n")
}

func isShellTool(name string) bool {
	return strings.EqualFold(name, "Bash") || strings.EqualFold(name, "PowerShell")
}

func formatToolOutputPreview(name, text string, width int, expanded bool) string {
	normalized := expandTabs(strings.TrimRightFunc(plainTerminalText(text), unicode.IsSpace))
	diff := isDiffTool(name)
	if expanded {
		if diff {
			return renderDiffLines(normalized)
		}
		return normalized
	}
	lower := strings.ToLower(name)
	if name == "AskUserQuestion" {
		return strings.Join(wrapToLines(normalized, width), "\n")
	}
	limit := 10
	shell := isShellTool(name)
	switch {
	case strings.Contains(lower, "grep"):
		limit = 15
	case strings.Contains(lower, "glob") || strings.Contains(lower, "find") || strings.Contains(lower, "list"):
		limit = 20
	case shell:
		limit = 5
	}
	lines := strings.Split(normalized, "\n")
	fits := true
	for _, line := range lines {
		if !plainLineFits(line, width) {
			fits = false
			break
		}
	}
	if !fits {
		if diff {
			normalized = renderDiffLines(normalized)
		}
		lines = wrapToLines(normalized, width)
	}
	hidden := len(lines) - limit
	if hidden > 0 {
		if shell {
			lines = lines[hidden:]
		} else {
			lines = lines[:limit]
		}
	}
	visible := strings.Join(lines, "\n")
	if fits && diff {
		visible = renderDiffLines(visible)
	}
	if hidden <= 0 {
		return visible
	}
	return fmt.Sprintf("%s\n… (%d more lines, Ctrl+O to expand)", visible, hidden)
}

func (m Model) renderToolBlock(tb toolBlockInfo) string {
	columns := max(1, m.width)
	padding := m.outputPadding()
	width := columns - padding*2
	status := tb.status
	if status == "" {
		if tb.loading {
			status = "running"
		} else if tb.isError {
			status = "failed"
		}
	}
	background, color := Theme.ToolSuccessBg, Theme.Success
	label := ""
	switch status {
	case "running":
		background, color, label = Theme.ToolPendingBg, Theme.Accent, "● running"
	case "failed":
		background, color, label = Theme.ToolErrorBg, Theme.Error, "✗ failed"
	case "stopped":
		background, color, label = Theme.ToolStoppedBg, Theme.Warning, "– stopped"
	case "completed":
		label = "✓ completed"
	}
	shell := isShellTool(tb.toolName)
	args := utils.FormatToolArgs(tb.args)
	var title string
	if shell {
		prefix := "$ "
		if strings.EqualFold(tb.toolName, "PowerShell") {
			prefix = "> "
		}
		title = expandTabs(plainTerminalText(prefix + args))
	} else {
		title = plainTerminalLine(strings.Join(nonEmpty(tb.toolName, args), " "))
	}
	timing := ""
	if tb.elapsed > 0 {
		timing = fmt.Sprintf("%.1fs", tb.elapsed)
	}
	metadata := strings.Join(nonEmpty(label, timing), " · ")
	metadataWidth := visibleWidth(metadata)
	inline := metadata != "" && width >= metadataWidth+4 && (!shell || !strings.Contains(title, "\n") && visibleWidth(title)+metadataWidth+2 <= width)
	titleWidth := width
	if inline {
		titleWidth -= metadataWidth + 2
	}
	titleLines := []string{title}
	if shell {
		titleLines = wrapToLines(title, titleWidth)
	}
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(Theme.ToolTitle))
	for i, line := range titleLines {
		titleLines[i] = titleStyle.Render(truncateToWidth(line, titleWidth, "…"))
	}
	lines := []string{strings.Join(titleLines, "\n")}
	if inline {
		lines[0] += "  " + paint(metadata, color)
	} else if metadata != "" {
		lines = append(lines, paint(strings.Join(wrapToLines(metadata, width), "\n"), color))
	}
	if tb.progress != "" {
		lines = append(lines, paint(truncateToWidth(plainTerminalLine(tb.progress), width, "…"), Theme.ToolOutput))
	}
	if tb.output != "" {
		preview := formatToolOutputPreview(tb.toolName, tb.output, width, m.toolsExpanded)
		if !isDiffTool(tb.toolName) {
			preview = paint(preview, Theme.ToolOutput)
		}
		lines = append(lines, strings.Join(wrapTerminalTextOptions(preview, width, true, false), "\n"))
	}
	return "\n" + renderPanel("\n"+strings.Join(lines, "\n")+"\n", columns, padding, background, Theme.ToolOutput)
}

func renderPanel(text string, columns, padding int, background, foreground string) string {
	width := max(1, columns-padding*2)
	lines := wrapToLines(text, width)
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(foreground))
	if background != "" {
		style = style.Background(lipgloss.Color(background))
	}
	pad := strings.Repeat(" ", padding)
	for i, line := range lines {
		line = truncateToWidth(line, width, "…")
		if background != "" {
			line += strings.Repeat(" ", max(0, width-visibleWidth(line)))
		}
		lines[i] = style.Render(pad + line + pad)
	}
	return strings.Join(lines, "\n")
}

func nonEmpty(values ...string) []string {
	var result []string
	for _, value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}
