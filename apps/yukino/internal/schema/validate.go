package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

var validators = struct {
	sync.Mutex
	entries map[string]func() (*jsonschema.Schema, error)
}{entries: make(map[string]func() (*jsonschema.Schema, error))}

func getValidator(schema map[string]any) (*jsonschema.Schema, error) {
	if async, _ := schema["$async"].(bool); async {
		return nil, fmt.Errorf("async JSON schemas are not supported")
	}
	encoded, err := json.Marshal(schema)
	if err != nil {
		return nil, err
	}
	key := string(encoded)
	validators.Lock()
	load := validators.entries[key]
	if load == nil {
		load = sync.OnceValues(func() (*jsonschema.Schema, error) {
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
			if err != nil {
				return nil, err
			}
			compiler := jsonschema.NewCompiler()
			compiler.UseLoader(jsonschema.SchemeURLLoader{})
			if err := compiler.AddResource("schema.json", doc); err != nil {
				return nil, err
			}
			return compiler.Compile("schema.json")
		})
		if len(validators.entries) >= 128 {
			for k := range validators.entries {
				delete(validators.entries, k)
				break
			}
		}
		validators.entries[key] = load
	}
	validators.Unlock()
	return load()
}

func Check(schema map[string]any) error {
	_, err := getValidator(schema)
	return err
}

func Validate(value any, schema map[string]any) (bool, []string) {
	validator, err := getValidator(schema)
	if err != nil {
		return false, []string{err.Error()}
	}
	if err := validator.Validate(value); err != nil {
		var messages []string
		collectValidationErrors(err, &messages)
		if len(messages) == 0 {
			messages = []string{"validation error"}
		}
		return false, messages
	}
	return true, nil
}

func collectValidationErrors(err error, messages *[]string) {
	validationErr, ok := err.(*jsonschema.ValidationError)
	if !ok {
		*messages = append(*messages, err.Error())
		return
	}
	if len(validationErr.Causes) == 0 {
		message := strings.TrimSpace(validationErr.Error())
		location := ""
		if len(validationErr.InstanceLocation) > 0 {
			location = "/" + strings.Join(validationErr.InstanceLocation, "/")
		}
		if location != "" && !strings.Contains(message, location) {
			message = location + " " + message
		}
		*messages = append(*messages, message)
		return
	}
	for _, cause := range validationErr.Causes {
		collectValidationErrors(cause, messages)
	}
}
