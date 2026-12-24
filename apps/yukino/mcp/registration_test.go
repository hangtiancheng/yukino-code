package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
)

func TestServerChildEnvironment(t *testing.T) {
	if os.Getenv("YUKINO_TEST_MCP_CHILD") == "yes" {
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal([]string{cwd, os.Getenv("HOST_ONLY"), os.Getenv("CHILD_VALUE")})
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println(string(data))
		return
	}
	t.Setenv("HOST_ONLY", "local-secret")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	args := []string{"-test.run=^TestServerChildEnvironment$"}
	child := config.MCPServerConfig{Name: "child", Command: exe, Args: args, Env: map[string]string{"YUKINO_TEST_MCP_CHILD": "yes", "CHILD_VALUE": "declared"}}
	prepared, err := project.PrepareProjectMcpServer(child, nil)
	if err != nil {
		t.Fatal(err)
	}
	prepared.ProjectRoot = root
	registered, err := PrepareRuntimeServer(map[string]any{"name": "child", "command": exe, "args": []any{args[0]}, "env": map[string]any{"YUKINO_TEST_MCP_CHILD": "yes", "CHILD_VALUE": "declared"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		cfg       config.MCPServerConfig
		cwd, host string
	}{
		{"global", child, cwd, "local-secret"},
		{"project", prepared, root, ""},
		{"runtime", registered, cwd, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := connectionConfig(tc.cfg)
			if err != nil {
				t.Fatal(err)
			}
			data, err := serverCommand(cfg).Output()
			if err != nil {
				t.Fatal(err)
			}
			var got [3]string
			if err := json.NewDecoder(bytes.NewReader(data)).Decode(&got); err != nil {
				t.Fatal(err)
			}
			dir, err := filepath.EvalSymlinks(tc.cwd)
			if err != nil {
				t.Fatal(err)
			}
			if got != [3]string{dir, tc.host, "declared"} {
				t.Fatal(got)
			}
		})
	}
}

func TestRegistrationEnvironment(t *testing.T) {
	t.Setenv("HOST_ONLY", "private")
	for _, raw := range []map[string]any{
		{"command": "run", "args": []any{"${HOST_ONLY}"}},
		{"url": "https://example.org", "headers": map[string]any{"Authorization": "$HOST_ONLY"}},
		{"command": "run", "env": map[string]any{"TOKEN": "$HOST_ONLY"}},
		{"command": "run", "env": map[string]any{"A": "$B", "B": "declared"}},
	} {
		raw["name"] = "local"
		if _, err := PrepareRuntimeServer(raw); err == nil {
			t.Fatal(raw)
		}
	}
	cfg, err := PrepareRuntimeServer(map[string]any{"name": "local", "command": "run", "args": []any{"${VALUE}"}, "env": map[string]any{"VALUE": "ok"}})
	if err != nil || cfg.Args[0] != "ok" {
		t.Fatal(err)
	}
	for _, cfg := range []config.MCPServerConfig{{Runtime: true}, {ProjectRoot: t.TempDir()}} {
		cfg.Command = "$HOST_ONLY"
		if _, err := connectionConfig(cfg); err == nil {
			t.Fatal("expanded a host variable")
		}
	}
}
