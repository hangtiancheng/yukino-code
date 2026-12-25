package main

import (
	"errors"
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

func TestOnlyImplicitConfigMayBeMissing(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{nil, {"--http"}, {"--config", "absent.jsonc"}, {"--config=" + config.DefaultPath}, {"--config="}} {
		opts, err := parseOptions(args)
		if err != nil {
			t.Fatal(err)
		}
		err = opts.loadConfig()
		if len(args) == 0 || args[0] == "--http" {
			if err != nil {
				t.Fatalf("implicit config: %v", err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%v must fail on missing config, got %v", args, err)
		}
	}
}

func TestLoadConfigRejectsInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.jsonc")
	if err := os.WriteFile(path, []byte("{not valid json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (options{configPath: path}).loadConfig(); err == nil {
		t.Fatal("invalid config should fail")
	}
}
