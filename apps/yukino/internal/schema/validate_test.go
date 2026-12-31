package schema

import "testing"

func TestValidate(t *testing.T) {
	schema := map[string]any{
		"type":       "object",
		"properties": map[string]any{"value": map[string]any{"type": "number"}},
		"required":   []any{"value"},
	}
	if err := Check(schema); err != nil {
		t.Fatal(err)
	}
	valid, errs := Validate(map[string]any{"value": 1}, schema)
	if !valid || len(errs) != 0 {
		t.Errorf("valid case = %v %v", valid, errs)
	}
	valid, errs = Validate(map[string]any{"value": "x"}, schema)
	if valid || len(errs) == 0 {
		t.Errorf("invalid case = %v %v", valid, errs)
	}
	valid, errs = Validate(map[string]any{}, schema)
	if valid || len(errs) == 0 {
		t.Errorf("missing required = %v %v", valid, errs)
	}
}
