package mcp

import (
	"maps"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

type instructionSource struct {
	live         []string
	instructions []McpInstruction
}

func (s instructionSource) ConnectedServers() []string              { return s.live }
func (s instructionSource) ConnectedInstructions() []McpInstruction { return s.instructions }

func TestInstructionAnnouncements(t *testing.T) {
	history := conversation.NewManager()
	announced := map[string]bool{}
	syncSource := func(s instructionSource) bool { return SyncMcpInstructions(history, announced, s) }
	latest := func() string {
		msg, ok := history.LastMessage("")
		if !ok {
			t.Fatal("missing reminder")
		}
		return msg.ContentText()
	}
	a, b, c := McpInstruction{"a", "a guidance"}, McpInstruction{"b", "b guidance"}, McpInstruction{"c", "c guidance"}
	initial := instructionSource{[]string{"a", "b"}, []McpInstruction{b, a}}
	if syncSource(instructionSource{live: []string{"quiet"}}) || syncSource(instructionSource{}) || len(history.GetMessages()) != 0 {
		t.Fatal("unexpected announcement")
	}
	if !syncSource(initial) || syncSource(initial) || len(history.GetMessages()) != 1 {
		t.Fatal(history.GetMessages())
	}
	if text := latest(); !strings.Contains(text, MCPInstructionsMarker) || !strings.Contains(text, "## a\na guidance\n\n## b\nb guidance") {
		t.Fatal(text)
	}
	if !syncSource(instructionSource{[]string{"b", "c"}, []McpInstruction{c, b}}) || !maps.Equal(announced, map[string]bool{"b": true, "c": true}) {
		t.Fatal(announced)
	}
	if delta := latest(); !strings.Contains(delta, "## c\nc guidance") || strings.Contains(delta, "## b") || !strings.Contains(delta, "no longer apply:\na") {
		t.Fatal(delta)
	}
	history.Reset()
	if !syncSource(initial) || strings.Contains(latest(), "no longer apply") || syncSource(initial) {
		t.Fatal(latest())
	}
	history = conversation.NewManager()
	if !syncSource(initial) || !RetractMcpInstructions(history, announced) || len(announced) != 0 || RetractMcpInstructions(history, announced) {
		t.Fatal(history.GetMessages())
	}
}
