package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestInteractionStatsMeasureConcurrentToolsOnce(t *testing.T) {
	m := newChatModel(t)
	m.beginInteractionRun()
	m.recordInteractionEvent(agent.ToolUseEvent{ToolID: "one"})
	m.recordInteractionEvent(agent.ToolUseEvent{ToolID: "two"})
	m.toolBatchStartedAt = time.Now().Add(-time.Second)
	m.recordInteractionEvent(agent.ToolResultEvent{ToolID: "one"})
	if m.interactionStats.ToolTimeMs != 0 {
		t.Fatal("concurrent batch ended early")
	}
	m.recordInteractionEvent(agent.ToolResultEvent{ToolID: "two", ToolResult: tools.ToolResult{IsError: true}})
	m.endInteractionRun()
	summary := m.InteractionSummary()
	if summary.SuccessfulToolCalls != 1 || summary.FailedToolCalls != 1 || summary.ToolTimeMs < 1000 || summary.ToolTimeMs > 1500 {
		t.Fatalf("stats %+v", summary)
	}
	next, _ := m.executeCommand("/clear", nil)
	m = asModel(t, next)
	if summary := m.InteractionSummary(); summary.SuccessfulToolCalls != 0 || summary.ToolTimeMs != 0 {
		t.Fatalf("clear retained stats %+v", summary)
	}
	for _, mode := range []ThemeMode{ThemeModeLight, ThemeModeDark} {
		SetThemeMode(mode)
		output := RenderInteractionSummary(m.InteractionSummary(), 80, true, time.Now())
		if !strings.Contains(output, "Session") || !strings.Contains(output, "yukino --resume") {
			t.Fatal("summary content lost")
		}
	}
}

func TestInteractionSummary(t *testing.T) {
	summary := bootstrap.InteractionSummary{AgentActiveMs: 10000, CacheCreationTokens: 2000, CacheReadTokens: 8000, FailedToolCalls: 1, InputTokens: 2000, OutputTokens: 500, SessionID: "session-123", StartedAt: 1000, SuccessfulToolCalls: 3, ToolTimeMs: 4000}
	for _, tc := range []struct {
		name    string
		summary bootstrap.InteractionSummary
		ended   int64
		parts   []string
	}{
		{"metrics", summary, 16000, []string{"Session session-123", "4 calls · ✓ 3 · ✗ 1 · 75.0% success", "15s wall · 10s active", "API 6s (60.0%) · Tools 4s (40.0%)", "↑ 2K input · ↓ 500 output", "8K read · 2K write", "66.7% (8K of 12K prompt)", "yukino --resume session-123"}},
		{"empty", bootstrap.InteractionSummary{SessionID: "empty", StartedAt: 1000}, 1000, []string{"0 calls · ✓ 0 · ✗ 0 · 0.0% success", "0s wall · 0s active", "API 0s (0.0%) · Tools 0s (0.0%)", "0.0% (0 of 0 prompt)"}},
		{"cold", bootstrap.InteractionSummary{SessionID: "cold", AgentActiveMs: 1000, CacheCreationTokens: 20000, InputTokens: 5000}, 1000, []string{"0.0% (0 of 25K prompt)", "0 read · 20K write"}},
		{"big", bootstrap.InteractionSummary{SessionID: "big", AgentActiveMs: 1000, CacheCreationTokens: 1e6, CacheReadTokens: 2.5e6, InputTokens: 999}, 1000, []string{"999 input", "2.5M read · 1M write", "71.4% (2.5M of 3.5M prompt)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := RenderInteractionSummary(tc.summary, 80, false, time.UnixMilli(tc.ended))
			for _, part := range tc.parts {
				if !strings.Contains(out, part) {
					t.Errorf("missing %q in %q", part, out)
				}
			}
			if strings.Contains(out, "yukino update") {
				t.Fatal(out)
			}
		})
	}
	before := lipgloss.ColorProfile()
	defer lipgloss.SetColorProfile(before)
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer SetThemeMode(GetThemeMode())
	for _, mode := range []ThemeMode{ThemeModeLight, ThemeModeDark} {
		t.Run(string(mode), func(t *testing.T) {
			SetThemeMode(mode)
			out := RenderInteractionSummary(summary, 80, true, time.UnixMilli(16000))
			for _, color := range []string{Theme.BorderMuted, Theme.MdHeading, Theme.MdCode} {
				var r, g, b uint8
				if _, err := fmt.Sscanf(color, "#%02x%02x%02x", &r, &g, &b); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(out, fmt.Sprintf("38;2;%d;%d;%d", r, g, b)) {
					t.Errorf("missing %s in %q", color, out)
				}
			}
			if !strings.Contains(out, "\x1b[1") {
				t.Error("missing bold headings")
			}
		})
	}
	summary.LatestVersion = "999.0.0"
	for _, color := range []bool{false, true} {
		t.Run(fmt.Sprintf("color=%t", color), func(t *testing.T) {
			out := RenderInteractionSummary(summary, 100, color, time.UnixMilli(16000))
			lines := strings.Split(plainTerminalText(out), "\n")
			if strings.Contains(out, "\x1b") != color || strings.TrimSpace(lines[len(lines)-1]) != "New Yukino version v999.0.0 is available. Run yukino update" || lines[len(lines)-2] != strings.Repeat("─", 100) {
				t.Fatal(out)
			}
		})
	}
	for _, width := range []int{1, 2, 3, 10, 20, 40, 80, 160} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			out := RenderInteractionSummary(summary, width, true, time.UnixMilli(16000))
			for line := range strings.SplitSeq(out, "\n") {
				if visibleWidth(line) > width {
					t.Errorf("overflow %q", line)
				}
			}
			text := strings.Join(strings.Fields(plainTerminalText(out)), "")
			for _, part := range []string{"yukino--resumesession-123", "API6s(60.0%)", "66.7%(8Kof12Kprompt)", "NewYukinoversionv999.0.0isavailable.Runyukinoupdate"} {
				if !strings.Contains(text, part) || strings.Contains(text, "…") {
					t.Fatal(text)
				}
			}
		})
	}
}
