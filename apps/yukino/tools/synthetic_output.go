package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/schema"
)

type SyntheticOutputTool struct {
	JSONSchema map[string]any
}

func (t *SyntheticOutputTool) Name() string           { return "SyntheticOutput" }
func (t *SyntheticOutputTool) Category() ToolCategory { return CategoryRead }

func (t *SyntheticOutputTool) Description() string { return SyntheticOutputDescription }

func (t *SyntheticOutputTool) Schema() map[string]any {
	return map[string]any{
		"name":        t.Name(),
		"description": t.Description(),
		"input_schema": map[string]any{"definitions": JSONValueDefinitions(map[string]any{"allOf": []map[string]any{JSONValueRef()}}),
			"type": "object", "additionalProperties": false,
			"properties": map[string]any{
				"output": map[string]any{
					"allOf": []map[string]any{JSONValueRef()}, "description": SyntheticOutputOutputDescription,
				},
			},
			"required": []string{"output"},
		},
	}
}

func (t *SyntheticOutputTool) Execute(ctx context.Context, args map[string]any) ToolResult {
	output, ok := args["output"]
	if !ok {
		return ToolResult{Output: OutputRequiredError, IsError: true}
	}

	if len(args) != 1 {
		return invalidArguments(t.Name())
	}
	if t.JSONSchema != nil {
		if valid, errs := schema.Validate(output, t.JSONSchema); !valid {
			return ToolResult{Output: "Output does not match required schema: " + strings.Join(errs, "; "), IsError: true}
		}
	}

	if s, isString := output.(string); isString {
		return ToolResult{Output: s}
	}

	encoded, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return ToolResult{
			Output:  fmt.Sprintf("Error: output is not serializable: %s", err),
			IsError: true,
		}
	}
	return ToolResult{Output: string(encoded)}
}
