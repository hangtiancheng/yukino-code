package tests_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
)

func TestRPCInterop(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check-rpc with workspace dependencies installed")
	}
	t.Setenv("TSX_TSCONFIG_PATH", "../../../packages/yukino/tsconfig.json")
	data, err := exec.CommandContext(t.Context(), "node", "--import", "tsx", "check-rpc.ts").Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Log(string(exit.Stderr))
		}
		t.Fatal(err)
	}
	var suite struct {
		Commands []string
		Cases    []struct {
			Input    json.RawMessage
			Expected map[string]any
		}
	}
	if err := json.Unmarshal(data, &suite); err != nil {
		t.Fatal(err)
	}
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
