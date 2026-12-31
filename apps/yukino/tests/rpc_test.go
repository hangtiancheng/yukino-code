package tests_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tests/interop"
)

func TestRPCInterop(t *testing.T) {
	var suite struct {
		Commands []string
		Cases    []struct {
			Input    json.RawMessage
			Expected map[string]any
		}
	}
	interop.Run(t, "check-rpc.ts", &suite)
	if !reflect.DeepEqual(suite.Commands, rpc.Commands) {
		t.Fatalf("command mismatch: %v", suite.Commands)
	}
	t.Logf("%d requests across %d commands", len(suite.Cases), len(suite.Commands))
	for _, tc := range suite.Cases {
		req, err := rpc.ParseRequest(tc.Input)
		if (err != nil) != (tc.Expected == nil) {
			t.Errorf("acceptance mismatch for %s: Go error %v", tc.Input, err)
			continue
		}
		if err != nil {
			continue
		}
		encoded, err := json.Marshal(req.Args)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(encoded, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.Expected) {
			t.Errorf("%s: got %v, want %v", tc.Input, got, tc.Expected)
		}
	}
}
