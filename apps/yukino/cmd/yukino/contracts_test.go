package main

import (
	"reflect"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tests/interop"
)

func TestCLIContracts(t *testing.T) {
	var cases []struct {
		Argv     []string
		Expected *cliMode
	}
	interop.Run(t, "../../tests/check-cli.ts", &cases)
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
