package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
)

func TestConfigurationFlags(t *testing.T) {
	t.Setenv("MCP_TRANSPORT", "http")
	opts, err := parseOptions(nil)
	if err != nil || opts.configPath != config.DefaultPath || opts.http {
		t.Fatalf("defaults: %+v %v", opts, err)
	}
	opts, err = parseOptions([]string{"--config", "custom.json", "--http"})
	if err != nil || opts.configPath != "custom.json" || !opts.http {
		t.Fatalf("flags: %+v %v", opts, err)
	}
	for _, args := range [][]string{{"--config"}, {"--unknown"}, {"unexpected"}} {
		if _, err := parseOptions(args); err == nil {
			t.Fatalf("accepted invalid flags: %v", args)
		}
	}
}

func TestLoadConfigToleratesMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.jsonc")
	if err := loadConfig(missing); err != nil {
		t.Fatalf("missing config should fall back to defaults, got %v", err)
	}
}

func TestLoadConfigRejectsInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.jsonc")
	if err := os.WriteFile(path, []byte("{not valid json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := loadConfig(path); err == nil {
		t.Fatal("invalid config should fail")
	}
}
