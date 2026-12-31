package remote

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"net/url"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/mcp"
)

type wsField struct {
	optional bool
	valid    func(json.RawMessage) bool
}

func wsString(raw json.RawMessage) bool {
	// The enclosing object was already decoded into validated JSON tokens.
	return len(raw) > 0 && raw[0] == '"'
}

func wsNonEmptyString(raw json.RawMessage) bool {
	var value string
	return wsString(raw) && json.Unmarshal(raw, &value) == nil && config.TrimProviderField(value) != ""
}

func wsHTTPURL(raw json.RawMessage) bool {
	var value string
	if !wsString(raw) || json.Unmarshal(raw, &value) != nil {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func wsEnum(values ...string) func(json.RawMessage) bool {
	return func(raw json.RawMessage) bool {
		var value string
		if !wsString(raw) || json.Unmarshal(raw, &value) != nil {
			return false
		}
		for _, allowed := range values {
			if value == allowed {
				return true
			}
		}
		return false
	}
}

var wsDataSchemas = map[string]map[string]wsField{
	"ping":                  {},
	"background_shells":     {},
	"model_list_request":    {},
	"provider_list_request": {},
	"rewind_list_request":   {},
	"user_message":          {"content": {valid: wsString}},
	"permission_response":   {"id": {valid: wsString}, "response": {valid: wsEnum("allow", "deny", "allowAlways")}},
	"ask_user_response": {"id": {valid: wsString}, "answers": {valid: func(raw json.RawMessage) bool {
		var answers map[string]json.RawMessage
		if json.Unmarshal(raw, &answers) != nil || answers == nil {
			return false
		}
		for _, answer := range answers {
			if !wsString(answer) {
				return false
			}
		}
		return true
	}}},
	"plan_approval_response": {"id": {valid: wsString}, "choice": {valid: wsEnum("yolo", "manual", "feedback", "defer")}, "feedback": {optional: true, valid: wsString}},
	"set_permission_mode":    {"mode": {valid: wsEnum("default", "acceptEdits", "bypassPermissions", "plan")}},
	"model_select":           {"model": {valid: wsString}},
	"provider_select": {"index": {valid: func(raw json.RawMessage) bool {
		var value float64
		return string(raw) != "null" && json.Unmarshal(raw, &value) == nil && value >= 0 && value <= 9007199254740991 && math.Trunc(value) == value
	}}},
	"provider_save": {
		"name": {valid: wsNonEmptyString}, "protocol": {valid: wsEnum("anthropic", "openai", "openai-compat")},
		"base_url": {valid: wsHTTPURL}, "api_key": {valid: wsNonEmptyString}, "model": {valid: wsNonEmptyString},
		"thinking": {optional: true, valid: wsEnum("off", "minimal", "low", "medium", "high", "xhigh", "max")},
	},
	"rewind_action":         {"snapshotId": {valid: wsString}, "action": {valid: wsEnum("code_and_conversation", "conversation_only", "code_only")}},
	"workspace_request":     {"requestId": {valid: wsString}, "path": {valid: wsString}, "op": {valid: wsEnum("list", "read", "save")}, "content": {optional: true, valid: wsString}, "version": {optional: true, valid: wsString}},
	"file_complete_request": {"requestId": {valid: wsString}, "query": {valid: wsString}},
	"image_upload":          {"clientId": {valid: wsString}, "name": {valid: wsString}, "dataBase64": {valid: wsString}},
}

func parseClientMessage(raw []byte) (clientMessage, bool) {
	var envelope map[string]json.RawMessage
	var msg clientMessage
	if json.Unmarshal(raw, &envelope) != nil || len(envelope) != 2 || json.Unmarshal(envelope["type"], &msg.Type) != nil {
		return msg, false
	}
	msg.Data = envelope["data"]
	if len(msg.Data) == 0 {
		return msg, false
	}
	switch msg.Type {
	case "cancel":
		return msg, string(msg.Data) == "null"
	case "mcp_app_request":
		request, ok := mcp.ParseAppRequest(msg.Data)
		if ok {
			msg.appRequest = &request
		}
		return msg, ok
	}
	schema, constrained := wsDataSchemas[msg.Type]
	if !constrained {
		return msg, false
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(msg.Data, &data) != nil || data == nil {
		return msg, false
	}
	for key := range data {
		if _, valid := schema[key]; !valid {
			return msg, false
		}
	}
	for name, field := range schema {
		value, present := data[name]
		if !present && field.optional {
			continue
		}
		if !field.valid(value) {
			return msg, false
		}
	}
	if msg.Type == "workspace_request" {
		var op string
		json.Unmarshal(data["op"], &op)
		if (data["content"] != nil) != (op == "save") || (data["version"] != nil) != (op == "save") {
			return msg, false
		}
	}
	return msg, true
}

func decodeUploadBase64(value string) []byte {
	var encoded strings.Builder
	for index := 0; index < len(value); index++ {
		char := value[index]
		if char == '=' {
			break
		}
		switch char {
		case '-':
			char = '+'
		case '_':
			char = '/'
		}
		if char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '+' || char == '/' {
			encoded.WriteByte(char)
		}
	}
	text := encoded.String()
	if len(text)%4 == 1 {
		text = text[:len(text)-1]
	}
	decoded, _ := base64.RawStdEncoding.DecodeString(text)
	return decoded
}
