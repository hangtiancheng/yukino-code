package utils

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
)

const (
	MaxJSONDepth      = 64
	MaxJSONReferences = 200_000
	maxJSONBytes      = 64 << 20
)

// StableJSON matches stableStringify for project and cache identities.
func StableJSON(value any) ([]byte, error) {
	raw, err := jsonv2.Marshal(value)
	if err != nil {
		return nil, err
	}
	data := jsontext.Value(raw)
	if err := data.Canonicalize(); err != nil {
		return nil, err
	}
	return data, nil
}

func CloneJSON[T any](value T) (T, error) {
	var out T
	raw, err := json.Marshal(value)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

// CheckBoundedJSON validates a decoded session record or replay request.
func CheckBoundedJSON(value any) error {
	references, size := 0, 0
	var walk func(any, int) error
	walk = func(node any, depth int) error {
		references++
		if references > MaxJSONReferences || depth > MaxJSONDepth {
			return errors.New("JSON limits exceeded")
		}
		switch v := node.(type) {
		case string:
			size += len(v)
		case map[string]any:
			for key, child := range v {
				if key == "__proto__" || key == "constructor" || key == "prototype" {
					return errors.New("unsafe JSON key")
				}
				size += len(key)
				if err := walk(child, depth+1); err != nil {
					return err
				}
			}
		case []any:
			digits, next := 1, 10
			for index, child := range v {
				if index == next {
					digits++
					next *= 10
				}
				size += digits
				if err := walk(child, depth+1); err != nil {
					return err
				}
			}
		case nil, bool, float64, json.Number:
		default:
			return errors.New("non-JSON value")
		}
		if size > maxJSONBytes {
			return errors.New("byte limit exceeded")
		}
		return nil
	}
	return walk(value, 0)
}

func AnySlice[T any](items []T) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}
