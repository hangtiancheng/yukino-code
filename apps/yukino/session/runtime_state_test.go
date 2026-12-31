package session

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRuntimeStateRecordValidation(t *testing.T) {
	hash := strings.Repeat("a", 64)
	declaration := ToolDeclaration{Name: "lookup", SchemaFingerprint: hash, SourceFingerprint: hash}
	state := RuntimeState{Provider: ProviderTarget{Name: "test", Protocol: "anthropic", Model: "m", EndpointFingerprint: hash}, Thinking: "low", Tools: []ToolDeclaration{declaration}, Discovered: []string{"lookup"}}
	msg := Message{Role: "system", Type: TypeRuntimeState, State: &state, Timestamp: Now()}
	encode := func(m Message) []byte {
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if m, err := decodeMessage(encode(msg), false); err != nil || m.State == nil || !m.State.Valid() {
		t.Fatal(m, err)
	}
	for name, change := range map[string]func(*Message){
		"wrong role":             func(m *Message) { m.Role = "user" },
		"visible content":        func(m *Message) { m.Content = "invalid" },
		"missing state":          func(m *Message) { m.State = nil },
		"wrong type":             func(m *Message) { m.Type = "other" },
		"credential":             func(m *Message) { m.State.Provider.Name = "Bearer secret" },
		"unsafe name":            func(m *Message) { m.State.Provider.Model = "__proto__" },
		"url":                    func(m *Message) { m.State.Provider.EndpointFingerprint = "https://example.invalid" },
		"protocol":               func(m *Message) { m.State.Provider.Protocol = "other" },
		"thinking":               func(m *Message) { m.State.Thinking = "unknown" },
		"duplicate declarations": func(m *Message) { m.State.Tools = append(m.State.Tools, declaration) },
		"duplicate discoveries":  func(m *Message) { m.State.Discovered = []string{"lookup", "lookup"} },
		"undeclared tool":        func(m *Message) { m.State.Discovered = []string{"other"} },
		"tool payload":           func(m *Message) { m.ToolUses = []ToolUseRecord{{ToolName: "x", ToolUseID: "call"}} },
	} {
		t.Run(name, func(t *testing.T) {
			copy := msg
			next := state
			copy.State = &next
			change(&copy)
			if _, err := decodeMessage(encode(copy), false); err == nil {
				t.Fatal("invalid record accepted")
			}
		})
	}
}
