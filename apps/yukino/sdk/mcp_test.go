package sdk

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestToolContracts(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check-tools with workspace dependencies installed")
	}
	t.Setenv("TSX_TSCONFIG_PATH", "../../../packages/yukino/tsconfig.json")
	cmd := exec.CommandContext(t.Context(), "node", "--import", "tsx", "../tests/check-tools.ts", "--sources")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var expected []session.ToolDeclaration
	if err := json.Unmarshal(out, &expected); err != nil {
		t.Fatal(err)
	}
	live, err := mcp.PrepareRuntimeServer(map[string]any{"name": "live", "url": "https://example.org", "headers": map[string]any{"X-Key": "abc"}})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := project.PrepareProjectMcpServer(config.MCPServerConfig{Name: "repo", URL: "https://example.org"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	repo.ProjectRoot = "/repo"
	s := Session{registry: tools.NewRegistry(), servers: []config.MCPServerConfig{
		{Name: "docs", Command: "docs", Args: []string{}, Env: map[string]string{"LANG": "en"}, Exposure: "direct", ToolExposure: []config.MCPExposureRule{{Tool: "find", Exposure: "deferred"}}},
		{Name: "api", URL: "https://example.org", Transport: "http", OAuth: &config.MCPOAuthConfig{Issuer: "https://issuer.example.org", ClientID: "id", Callback: &config.MCPOAuthCallbackConfig{Mode: "loopback", Port: new(0)}}},
		repo, live,
	}}
	for _, cfg := range s.servers {
		s.registry.Register(mcp.NewMCPToolWrapper(nil, cfg.Name, mcp.MCPTool{Name: "find", Description: "Search", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}}))
	}
	got, err := s.registry.SnapshotDeclarations(s.toolSources())
	if err != nil || len(got) != len(s.servers) || !slices.Equal(got, expected) {
		t.Fatalf("got %v, expected %v: %v", got, expected, err)
	}
	s.servers[0].Command = "different"
	s.authorized = &project.AuthorizedProject{Fingerprint: "changed"}
	dropped, err := s.registry.RestoreDiscovered(expected, s.toolSources())
	if err != nil || !slices.Equal(dropped, []string{mcp.BuildMCPToolName("docs", "find"), mcp.BuildMCPToolName("live", "find"), mcp.BuildMCPToolName("repo", "find")}) {
		t.Fatal(dropped, err)
	}
}
