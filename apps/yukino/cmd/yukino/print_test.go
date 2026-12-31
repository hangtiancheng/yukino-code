package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old
	data, _ := io.ReadAll(r)
	return string(data)
}

func decodeLine(t *testing.T, out string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &m); err != nil {
		t.Fatalf("invalid JSON line %q: %v", out, err)
	}
	return m
}

func TestEmitStreamJSONContract(t *testing.T) {
	run := printRun{sessionID: "s", runID: "r"}
	for i, event := range []agent.AgentEvent{agent.StreamText{Text: "hello"}, agent.ToolUseEvent{ToolName: "Grep", ToolID: "id"}, agent.ToolResultEvent{ToolName: "Grep", ToolID: "id", Elapsed: time.Second}, agent.UsageEvent{InputTokens: 2}, agent.LoopComplete{StopReason: "end_turn"}} {
		m := decodeLine(t, captureStdout(t, func() { run.emitStreamJSON(event) }))
		if m["sequence"] != float64(i+1) || m["runId"] != "r" || m["sessionId"] != "s" || m["source"] != "agent" {
			t.Fatal(m)
		}
		p := m["payload"].(map[string]any)
		if i == 0 && p["text"] != "hello" || i == 1 && p["toolName"] != "Grep" || i == 2 && p["elapsed"] != float64(1) || i == 3 && p["usage"].(map[string]any)["inputTokens"] != float64(2) || i == 4 && p["stopReason"] != "end_turn" {
			t.Fatal(m)
		}
	}
}
