package tools

func JSONValueRef() map[string]any {
	return map[string]any{"$ref": "#/definitions/__schema0"}
}

func JSONValueDefinitions(nested map[string]any) map[string]any {
	return map[string]any{"__schema0": map[string]any{"anyOf": []map[string]any{
		{"type": "string"}, {"type": "number"}, {"type": "boolean"}, {"type": "null"},
		{"type": "array", "items": nested},
		{"type": "object", "propertyNames": map[string]any{"type": "string"}, "additionalProperties": nested},
	}}}
}
