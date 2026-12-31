package config

import (
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tests/interop"
)

func TestConfigContracts(t *testing.T) {
	var cases []struct {
		Input map[string]any
		Valid bool
	}
	interop.Run(t, "../tests/check-config.ts", &cases)
	for _, c := range cases {
		cfg, err := parseAppConfig(c.Input)
		if err == nil {
			err = ValidateMCPServers(cfg.MCPServers)
		}
		if (err == nil) != c.Valid {
			t.Errorf("%v: expected valid=%t, got %v", c.Input, c.Valid, err)
		}
	}
	t.Logf("%d configuration cases", len(cases))
}
