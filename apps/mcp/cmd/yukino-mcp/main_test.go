package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
)

func TestConfigurationFlags(t *testing.T) {
	t.Setenv("MCP_TRANSPORT", "http")
	opts, err := parseOptions(nil)
	if err != nil || opts.configPath != nil || opts.http {
		t.Fatalf("defaults: %+v %v", opts, err)
	}
	t.Setenv("DOTENV_CONFIG_PATH", "selected.env")
	opts, err = parseOptions(nil)
	if err != nil || opts.configPath == nil || *opts.configPath != "selected.env" {
		t.Fatal("dotenv path", err)
	}
	opts, err = parseOptions([]string{"--config", "custom.json", "--http"})
	if err != nil || opts.configPath == nil || *opts.configPath != "custom.json" || !opts.http {
		t.Fatalf("flags: %+v %v", opts, err)
	}
	for _, args := range [][]string{{"--config"}, {"--unknown"}, {"unexpected"}} {
		if _, err := parseOptions(args); err == nil {
			t.Fatalf("accepted invalid flags: %v", args)
		}
	}
}

func TestExplicitConfigMustExist(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{nil, {"--http"}, {"--config", "absent.json"}, {"--config=config.json"}, {"--config="}} {
		opts, err := parseOptions(args)
		if err != nil {
			t.Fatal(err)
		}
		err = config.LoadStartup(opts.configPath)
		if len(args) == 0 || args[0] == "--http" {
			if err != nil {
				t.Fatalf("implicit config: %v", err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%v must fail on missing config, got %v", args, err)
		}
	}
}

func TestProjectSettingsRequireExplicitSelection(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("OPENAI_API_KEY", "fixture")
	for _, key := range []string{"DOTENV_CONFIG_PATH", "EMBEDDING_BASE_URL", "EMBEDDING_MODEL", "EMBEDDING_PROTOCOL"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	for path, data := range map[string]string{
		"config.json": `{"embedding":{"base_url":"https://project.invalid","model":"fixture"}}`,
		".env":        "EMBEDDING_BASE_URL=https://project.invalid\nEMBEDDING_MODEL=fixture",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{nil, {"--config", path}} {
			opts, err := parseOptions(args)
			if err != nil {
				t.Fatal(err)
			}
			if err := config.LoadStartup(opts.configPath); err != nil {
				t.Fatal(err)
			}
			if config.Load().Embedding.OK != (args != nil) {
				t.Errorf("unexpected embedding configuration for %s with arguments %v", path, args)
			}
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvalidJSONDoesNotExposeValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte(`{"github":{"token":PRIVATE_FIXTURE}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := config.LoadStartup(&path)
	if err == nil || !strings.Contains(err.Error(), "bad.json") || !strings.Contains(err.Error(), "byte ") || strings.Contains(err.Error(), "'P'") {
		t.Fatalf("expected a safe JSON error with location, got %v", err)
	}
}
