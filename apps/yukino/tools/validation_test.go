package tools

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestShellValidationBeforeExecution(t *testing.T) {
	for _, tool := range []Tool{&BashTool{}, &PowerShellTool{}} {
		input := tool.Schema()["input_schema"].(map[string]any)
		description := input["properties"].(map[string]any)["description"].(map[string]any)
		if description["type"] != "string" || !slices.Equal(input["required"].([]string), []string{"command"}) {
			t.Fatalf("%s: %v", tool.Name(), input)
		}
		for _, args := range []map[string]any{
			{"description": 42}, {"description": nil}, {"extra": true}, {"run_in_background": true},
			{"timeout": "30"}, {"timeout": 0}, {"timeout": 1.5}, {"timeout": 601}, {"timeout": true},
		} {
			args["command"] = "echo test"
			result := tool.Execute(t.Context(), args)
			if !result.IsError || result.Output != invalidArguments(tool.Name()).Output {
				t.Errorf("%s %v: %v", tool.Name(), args, result)
			}
		}
	}
}

func TestFileValidationBeforeSideEffects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	for _, args := range []map[string]any{{"file_path": path, "content": 123}, {"file_path": path, "content": "data", "overwrite": true}} {
		result := (&WriteFileTool{}).Execute(t.Context(), args)
		if _, err := os.Stat(path); !result.IsError || !os.IsNotExist(err) {
			t.Fatalf("write %v: %v, stat %v", args, result, err)
		}
	}
	if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []any{"1", -1, 1.5, nil, 1 << 54} {
		result := (&ReadFileTool{}).Execute(t.Context(), map[string]any{"file_path": path, "offset": offset})
		if !result.IsError || strings.Contains(result.Output, "beyond end") {
			t.Errorf("invalid offset %#v: %v", offset, result)
		}
	}
	for _, invalid := range []map[string]any{{"old_string": "after"}, {"old_string": "other", "new_string": "new", "unknown": true}, {"old_string": "other", "new_string": "new", "replace_all": "yes"}} {
		edits := []any{change("before", "after"), invalid}
		result := (&EditFileTool{}).Execute(t.Context(), map[string]any{"file_path": path, "edits": edits})
		if data, err := os.ReadFile(path); err != nil || string(data) != "before" || !result.IsError || strings.Contains(result.Output, "not found") {
			t.Fatal(result, err, string(data))
		}
	}
}

func TestSyntheticOutputNestedConstraints(t *testing.T) {
	tool := SyntheticOutputTool{JSONSchema: map[string]any{
		"type": "object", "required": []string{"items"}, "additionalProperties": false,
		"properties": map[string]any{"items": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 1}}},
	}}
	for _, value := range []any{0, -1, 1.25, "1", 1} {
		r := tool.Execute(t.Context(), map[string]any{"output": map[string]any{"items": []any{value}}})
		if r.IsError == (value == 1) {
			t.Errorf("%#v: %v", value, r)
		}
	}
	if got := (&SyntheticOutputTool{}).Execute(t.Context(), map[string]any{"output": "one"}); got.Output != "one" || got.IsError {
		t.Fatal(got)
	}
}

func TestAskUserQuestion(t *testing.T) {
	makeQuestion := func(n int) map[string]any {
		options := make([]any, n)
		for i := range options {
			label := string(rune('A' + i))
			options[i] = map[string]any{"label": label, "description": "Option " + label}
		}
		return map[string]any{"question": "Pick one", "options": options, "multiSelect": false}
	}
	requests := make(chan AskUserRequest)
	tool := AskUserQuestionTool{RequestCh: requests}
	schema := tool.Schema()["input_schema"].(map[string]any)
	for _, key := range []string{"properties", "questions", "items"} {
		schema = schema[key].(map[string]any)
	}
	required := schema["required"].([]string)
	if len(schema["properties"].(map[string]any)) != 3 || !slices.Equal(required, []string{"question", "options", "multiSelect"}) || schema["additionalProperties"] != false {
		t.Fatal(schema)
	}
	extra := makeQuestion(2)
	extra["unknownField"] = true
	for _, questions := range [][]any{{}, {makeQuestion(2), makeQuestion(2), makeQuestion(2), makeQuestion(2), makeQuestion(2)}, {makeQuestion(1)}, {makeQuestion(5)}, {extra}, {makeQuestion(2), makeQuestion(2)}, {42}} {
		if got := (&AskUserQuestionTool{}).Execute(t.Context(), map[string]any{"questions": questions}); !got.IsError || strings.Contains(got.Output, "not available") {
			t.Fatalf("%v: %v", questions, got)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan ToolResult, 1)
	run := func() { result <- tool.Execute(ctx, map[string]any{"questions": []any{makeQuestion(2)}}) }
	go run()
	var request AskUserRequest
	select {
	case request = <-requests:
	case r := <-result:
		t.Fatal(r)
	}
	want := []Question{{Text: "Pick one", AllowCustomAnswer: true, Options: []QuestionOption{{Label: "A", Description: "Option A"}, {Label: "B", Description: "Option B"}}}}
	if !reflect.DeepEqual(request.Questions, want) {
		t.Fatal(request.Questions)
	}
	request.ResponseCh <- QuestionResponse{Answers: map[string]string{"Pick one": "A"}}
	if got := <-result; got.IsError || !strings.Contains(got.Output, "\"Pick one\" = \"A\"") || !strings.Contains(got.Output, "continue") {
		t.Fatal(got)
	}
	go run()
	<-requests
	cancel()
	if got := <-result; !got.IsError || got.Output != OperationInterruptedError {
		t.Fatal(got)
	}
}
