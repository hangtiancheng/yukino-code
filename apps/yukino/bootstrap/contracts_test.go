package bootstrap

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tests/interop"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestToolContracts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	type contract struct {
		Policies []struct {
			Name       string
			Category   tools.ToolCategory
			Args       map[string]any
			Concurrent bool
			Decisions  map[permissions.PermissionMode]permissions.DecisionEffect
		}
		InteractionMode string                      `json:"interactionMode"`
		Mode            string                      `json:"mode"`
		Tools           []map[string]any            `json:"tools"`
		Protocols       map[string][]map[string]any `json:"protocols"`
	}
	var tests []contract
	interop.Run(t, "../tests/check-tools.ts", &tests)
	if len(tests) != 6 {
		t.Fatal("missing registry configurations")
	}
	for _, test := range tests {
		t.Run(test.InteractionMode+"-"+test.Mode, func(t *testing.T) {
			reg := CreateToolRegistry(newTaskList(t), ToolRegistryOptions{InteractionMode: test.InteractionMode, CodeMode: config.CodeModeConfig{Mode: test.Mode, InlineBudget: 12000}}).Registry
			cwd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			checkers := map[permissions.PermissionMode]*permissions.Checker{}
			for _, p := range test.Policies {
				tool := reg.Get(p.Name)
				if tool == nil || tool.Category() != p.Category || tools.IsConcurrencySafe(tool, p.Args) != p.Concurrent {
					t.Errorf("%s(%v): expected category %s, concurrent %v", p.Name, p.Args, p.Category, p.Concurrent)
					continue
				}
				for mode, want := range p.Decisions {
					if checkers[mode] == nil {
						checkers[mode] = permissions.NewChecker(permissions.NewPathSandbox(cwd), permissions.NewRuleEngine(cwd), mode)
					}
					if got := checkers[mode].CheckNamed(p.Name, tool.Category(), p.Args); got.Effect != want {
						t.Errorf("%s %s(%v): got %s, want %s", mode, p.Name, p.Args, got.Effect, want)
					}
				}
			}
			t.Logf("%d tool policies across %d modes", len(test.Policies), len(checkers))
			var raw []map[string]any
			for _, tool := range reg.ListTools() {
				raw = append(raw, tool.Schema())
			}
			compare := func(label string, got, want []map[string]any) {
				t.Helper()
				if len(got) != len(want) {
					t.Fatalf("%s: got %d schemas, expected %d", label, len(got), len(want))
				}
				for i, schema := range got {
					expected, err := json.Marshal(want[i])
					if err != nil {
						t.Fatal(err)
					}
					actual, err := json.Marshal(schema)
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(expected, actual) {
						t.Errorf("%s schema %d differs: %s, expected %s", label, i, actual, expected)
					}
				}
			}
			compare("tools", raw, test.Tools)
			for _, protocol := range []string{"anthropic", "openai", "openai-compat"} {
				compare(protocol, reg.GetAllSchemas(protocol), test.Protocols[protocol])
			}
		})
	}
}
