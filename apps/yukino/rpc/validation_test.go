package rpc

import (
	"fmt"
	"strings"
	"testing"
)

func TestStrictNestedArguments(t *testing.T) {
	for _, tc := range []struct{ command, args string }{
		{"get_state", "null"},
		{"prompt", `{"text":"ok","attachments":[null]}`},
		{"steer", `{"text":"ok","attachments":[42]}`},
		{"set_metadata", `{"tags":[null]}`},
		{"set_metadata", `{"tags":["` + strings.Repeat("😀", 129) + `"]}`},
		{"set_settings", `{"values":{"display":{"show_thinking":null}}}`},
		{"resume_session", `{"sessionId":"s","destination":"/x","copy":{}}`},
		{"mcp_login", `{"server":"s","callbackUrl":"invalid"}`},
		{"mcp_exposure", `{"server":"s","exposure":{}}`},
		{"label", `{"entryId":"s","label":"` + strings.Repeat("a", 513) + `"}`},
	} {
		raw := fmt.Sprintf(`{"type":"request","version":1,"commandId":"c","command":%q,"args":%s}`, tc.command, tc.args)
		if _, err := ParseRequest([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	for _, command := range Commands {
		if _, ok := argSchemas[command]; !ok {
			t.Errorf("missing schema: %s", command)
		}
	}
	if ResponseError("", "invalid_request", "invalid")["commandId"] != nil {
		t.Fatal("invalid envelope requires null commandId")
	}
}
