package workflow

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func hash16(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:16]
}

func TestPromptHashes(t *testing.T) {
	if !strings.Contains(WorkflowToolPrompt, "Recorded calls replay from the journal") {
		t.Error("missing replay guidance")
	}
	cases := map[string]struct{ got, want string }{

		"ultra":        {hash16(UltracodePrompt), "0f516139a20b7c21"},
		"rule":         {hash16(WorkflowRule), "0c06789a4141013d"},
		"named":        {hash16(BuildNamedWorkflowPrompt("my-flow", "some args")), "f5bec61a495e0c56"},
		"named-noargs": {hash16(BuildNamedWorkflowPrompt("my-flow", "")), "33fb758f85d309b8"},
		"structured":   {hash16(BuildStructuredOutputPrompt("do it", `{"type":"object","properties":{"a":{"type":"string"}}}`)), "810cbda96d05e2af"},
	}
	for name, c := range cases {
		if c.got != c.want {
			t.Errorf("%s hash = %s, want %s", name, c.got, c.want)
		}
	}
}
