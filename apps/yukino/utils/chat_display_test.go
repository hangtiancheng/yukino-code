package utils

import (
	"encoding/json"
	"os"
	"testing"
)

func TestChatDisplay(t *testing.T) {
	data, err := os.ReadFile("testdata/chat_display.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Name, Text, Visible string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			if got := DisplayMessage(tc.Text); got != tc.Visible {
				t.Errorf("got %q, want %q", got, tc.Visible)
			}
			if got := DisplayMessage(tc.Visible); got != tc.Visible {
				t.Errorf("repeated display changed text to %q", got)
			}
		})
	}
	if got := WithoutInternalBlocks("  Answer\n<system-reminder>hidden"); got != "  Answer\n" {
		t.Errorf("unexpected stream text %q", got)
	}
	if HasMessageText("\u200B \t\u2060") || !HasMessageText("👩‍💻") {
		t.Error("invalid blank draft detection")
	}
}

func BenchmarkDisplayMessage(b *testing.B) {
	for b.Loop() {
		DisplayMessage("Look @/tmp/file-history/0123456789abcdef.png\n<system-reminder>private</system-reminder>")
	}
}
