package remote

import (
	"encoding/json"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tests/interop"
)

func TestClientMessageContracts(t *testing.T) {
	var suite struct {
		Types []string
		Cases []struct {
			Input json.RawMessage
			Valid bool
		}
	}
	interop.Run(t, "../tests/check-remote.ts", &suite)
	if len(suite.Types) != len(wsDataSchemas)+2 || len(suite.Cases) == 0 {
		t.Fatal("client message types differ", suite.Types)
	}
	for _, c := range suite.Cases {
		if _, valid := parseClientMessage(c.Input); valid != c.Valid {
			t.Errorf("%s: expected valid=%t", c.Input, c.Valid)
		}
	}
	t.Logf("%d client message types, %d validation cases", len(suite.Types), len(suite.Cases))
}
