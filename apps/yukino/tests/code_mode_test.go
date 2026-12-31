package tests_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tests/interop"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestCodeModeInterop(t *testing.T) {
	interop.Require(t)
	code, err := os.ReadFile("../../../packages/yukino/tests/fixtures/code-mode-body.txt")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	for _, origin := range []string{"ts", "go"} {
		for _, stage := range []string{"recorded", "unknown"} {
			t.Run(origin+"-"+stage, func(t *testing.T) {
				cwd := t.TempDir()
				path := session.SessionFilePath(cwd, "code-mode-fixture")
				counter := filepath.Join(cwd, "effects.jsonl")
				if err := os.WriteFile(counter, nil, 0600); err != nil {
					t.Fatal(err)
				}
				invoke := func(stop bool) tools.ToolResult {
					tool := &code_mode.Tool{}
					host := code_mode.Host{Path: path, Tools: []code_mode.Declaration{{Name: "Record", Description: "Record once", Schema: map[string]any{"name": "Record", "description": "Record once", "input_schema": map[string]any{"type": "object", "properties": map[string]any{}}}}}}
					host.Execute = func(ctx context.Context, calls []code_mode.Call, before func(int) error, receive func(int, tools.ToolResult) error) error {
						for _, c := range calls {
							if err := before(c.ID); err != nil {
								return err
							}
							f, err := os.OpenFile(counter, os.O_APPEND|os.O_WRONLY, 0600)
							if err != nil {
								return err
							}
							err = json.NewEncoder(f).Encode(c.Args)
							if e := f.Close(); err == nil {
								err = e
							}
							if err != nil {
								return err
							}
							if stop && stage == "unknown" {
								_ = tool.Dispose()
								return context.Canceled
							}
							if err := receive(c.ID, tools.ToolResult{Output: c.Args["key"].(string)}); err != nil {
								return err
							}
							if stop {
								_ = tool.Dispose()
								return context.Canceled
							}
						}
						return nil
					}
					ctx := tools.WithExecutionContext(t.Context(), tools.ExecutionContext{ToolCallID: "durable-call", SessionID: "code-mode-fixture"})
					return tool.Execute(code_mode.WithHost(ctx, host), map[string]any{"code": string(code)})
				}
				var result tools.ToolResult
				if origin == "ts" {
					interop.Run(t, "check-code-mode.ts", nil, path, counter, stage)
					result = invoke(false)
				} else {
					if first := invoke(true); !first.Suspended {
						t.Fatalf("expected suspension: %+v", first)
					}
					interop.Run(t, "check-code-mode.ts", &result, path, counter, "resume")
				}
				if stage == "recorded" && (result.IsError || result.Output != "Script completed\n[\"a\",\"b\"]") {
					t.Fatal(result)
				}
				if stage == "unknown" && (!result.IsError || !strings.Contains(result.Output, "will not be retried")) {
					t.Fatal(result)
				}
				if again := invoke(false); again.Output != result.Output || again.IsError != result.IsError {
					t.Fatal(again)
				}
				raw, err := os.ReadFile(counter)
				if err != nil {
					t.Fatal(err)
				}
				var effects []map[string]any
				for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
					var v map[string]any
					if err := json.Unmarshal(line, &v); err != nil {
						t.Fatal(err)
					}
					effects = append(effects, v)
				}
				if effects[0]["key"] != "a" || stage == "unknown" && len(effects) != 1 || stage == "recorded" && (len(effects) != 2 || effects[1]["key"] != "b" || !reflect.DeepEqual(effects[0]["sample"], effects[1]["sample"])) {
					t.Fatal(effects)
				}
			})
		}
	}
}
