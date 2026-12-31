package yukino

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/teams"
)

func TestCoordinatorRestorationAndReload(t *testing.T) {
	home, cwd := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	if err := os.Mkdir(filepath.Join(cwd, ".yukino"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".yukino", "config.yaml"), []byte("auto_retry: false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "test.yaml")
	write := func(enabled bool) {
		t.Helper()
		if err := os.WriteFile(path, fmt.Appendf(nil, "enable_coordinator_mode: %t\n", enabled), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(false)
	seed := teams.NewTeamManager(cwd)
	if _, err := seed.CreateTeam("persisted", "", ""); err != nil {
		t.Fatal(err)
	}
	seed.CloseAll()
	open := func(trust bool) *AgentSession {
		t.Helper()
		s, err := NewAgentSession(AgentSessionOptions{Cwd: cwd, ConfigPath: path, TrustProject: trust,
			Provider: &config.ProviderConfig{Name: "test", Protocol: "anthropic", Model: "test", APIKey: "test", BaseURL: "https://example.invalid"}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	untrusted := open(false)
	if untrusted.trusted || len(untrusted.teamMgr.ListTeams()) != 0 {
		t.Fatal("untrusted session restored persisted teams")
	}
	untrusted.Dispose()
	s := open(true)
	defer s.Dispose()
	if len(s.teamMgr.ListTeams()) != 1 {
		t.Fatal("trusted session did not restore persisted team")
	}
	for _, enabled := range []bool{true, false} {
		write(enabled)
		if _, err := s.Handlers()["reload"](nil); err != nil {
			t.Fatal(err)
		}
		ag := s.agent()
		blocked := ag.ToolNameFilter != nil && !ag.ToolNameFilter("ReadFile")
		if blocked != enabled || ag.CoordinatorActiveFn() != enabled {
			t.Fatalf("leader did not pick up coordinator mode %t", enabled)
		}
		team, err := s.teamMgr.CreateTeam(fmt.Sprintf("team-%t", enabled), "", "")
		if err != nil || team.RequiresLeaderPlanApproval != enabled {
			t.Fatalf("new team did not pick up coordinator mode %t: %v", enabled, err)
		}
	}
}
