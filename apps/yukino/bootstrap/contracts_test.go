package bootstrap

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

func TestToolContracts(t *testing.T) {
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check-tools with workspace dependencies installed")
	}
	t.Setenv("TSX_TSCONFIG_PATH", "../../../packages/yukino/tsconfig.json")
	data, err := exec.CommandContext(t.Context(), "node", "--import", "tsx", "../tests/check-tools.ts").Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Log(string(exit.Stderr))
		}
		t.Fatal(err)
	}
	type contract struct {
		InteractionMode string                      `json:"interactionMode"`
		Mode            string                      `json:"mode"`
		Tools           []map[string]any            `json:"tools"`
		Protocols       map[string][]map[string]any `json:"protocols"`
	}
	var tests []contract
	if err := json.Unmarshal(data, &tests); err != nil {
		t.Fatal(err)
	}
	if len(tests) != 6 {
		t.Fatal("missing registry configurations")
	}
	for _, test := range tests {
		t.Run(test.InteractionMode+"-"+test.Mode, func(t *testing.T) {
			reg := CreateToolRegistry(newTaskList(t), ToolRegistryOptions{InteractionMode: test.InteractionMode, CodeMode: config.CodeModeConfig{Mode: test.Mode, InlineBudget: 12000}}).Registry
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
