package tests_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func TestResourceContracts(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check with workspace dependencies installed")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TSX_TSCONFIG_PATH", "../../../packages/yukino/tsconfig.json")
	cmd := exec.CommandContext(t.Context(), "node", "--import", "tsx", "check-resources.ts")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Apps []struct {
			Input    json.RawMessage
			Expected *mcp.McpAppRequest
		}
		Prompts []struct{ Args, Plan, Review, XML string }
		Servers []struct{ Input, Expected map[string]any }
		Modes   []struct {
			URL, Protocol, Expected string
			Deferred                bool
		}
		Skills []struct {
			Content, Args, SourceDir string
			Expected                 *struct{ Name, Description, Mode, Model, ForkContext, Body, Prompt string }
		}
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Apps) == 0 || len(cases.Prompts) == 0 || len(cases.Servers) == 0 || len(cases.Modes) == 0 || len(cases.Skills) == 0 {
		t.Fatal("empty reference cases")
	}
	for _, tc := range cases.Apps {
		got, ok := mcp.ParseAppRequest(tc.Input)
		if ok != (tc.Expected != nil) || ok && !reflect.DeepEqual(got, *tc.Expected) {
			t.Errorf("app %s: got %+v %v, want %+v", tc.Input, got, ok, tc.Expected)
		}
	}
	for _, tc := range cases.Prompts {
		if commands.BuildPlanPrompt(tc.Args) != tc.Plan || commands.BuildReviewPrompt(tc.Args) != tc.Review || utils.EscapeXML(tc.Args) != tc.XML {
			t.Errorf("prompt mismatch for %q", tc.Args)
		}
	}
	for _, tc := range cases.Servers {
		server, err := config.ParseMCPServerConfig(tc.Input)
		if (err != nil) != (tc.Expected == nil) {
			t.Errorf("%v: %v (want %v)", tc.Input, err, tc.Expected)
			continue
		}
		if err != nil {
			continue
		}
		raw, err := json.Marshal(server)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, tc.Expected) {
			t.Errorf("%v: got %v, want %v", tc.Input, got, tc.Expected)
		}
	}
	for _, tc := range cases.Modes {
		if got := mcp.DecideMode(tc.URL, tc.Protocol, tc.Deferred); string(got) != tc.Expected {
			t.Errorf("%+v: %s", tc, got)
		}
	}
	for _, tc := range cases.Skills {
		skill, _, ok := skills.ParseSkillFile(tc.Content)
		expected := tc.Expected
		if ok != (expected != nil) {
			t.Errorf("skill acceptance: %q", tc.Content)
			continue
		}
		if !ok {
			continue
		}
		skill.SourceDir = tc.SourceDir
		want := skills.SkillMeta{Name: expected.Name, Description: expected.Description, Mode: expected.Mode, Model: expected.Model, ForkContext: expected.ForkContext}
		if skill.Meta != want || skill.Body != expected.Body || skills.BuildSkillPrompt(&skill, tc.Args) != expected.Prompt {
			t.Errorf("%q: got %+v want %+v", tc.Content, skill, expected)
		}
	}
	t.Logf("%d MCP configurations, %d provider modes, %d skill cases", len(cases.Servers), len(cases.Modes), len(cases.Skills))
}
