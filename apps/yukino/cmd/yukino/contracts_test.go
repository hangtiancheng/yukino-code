package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"testing"
)

func TestCLIContracts(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check with workspace dependencies installed")
	}
	t.Setenv("TSX_TSCONFIG_PATH", "../../../../packages/yukino/tsconfig.json")
	data, err := exec.CommandContext(t.Context(), "node", "--import", "tsx", "../../tests/check-cli.ts").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	var cases []struct {
		Argv     []string
		Expected *cliMode
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got, err := parseCliArgs(c.Argv)
		if c.Expected == nil {
			if err == nil {
				t.Errorf("%q: expected a usage error", c.Argv)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.Argv, err)
			continue
		}
		if got.Kind == "ui" && got.SessionID != "" {
			c.Expected.Resume = got.SessionID
		}
		if got.Kind != "ui" {
			got.Resume = nil
		}
		if !reflect.DeepEqual(got, *c.Expected) {
			t.Errorf("%q: got %+v, expected %+v", c.Argv, got, *c.Expected)
		}
	}
	t.Logf("%d CLI invocations", len(cases))
}
