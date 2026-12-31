package rpc

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"math"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Request struct {
	Version   int            `json:"version"`
	Type      string         `json:"type"`
	CommandID string         `json:"commandId"`
	Command   string         `json:"command"`
	Args      map[string]any `json:"args"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func ResponseSuccess(commandID string, result any) map[string]any {
	return map[string]any{"version": Version, "type": "response", "commandId": commandID, "success": true, "result": result}
}

func ResponseError(commandID string, code, message string) map[string]any {
	var id any
	if commandID != "" {
		id = commandID
	}
	return map[string]any{"version": Version, "type": "response", "commandId": id, "success": false, "error": Error{Code: code, Message: message}}
}

func EventMessage(sequence int, sessionID string, event any, commandID string) map[string]any {
	msg := map[string]any{"version": Version, "type": "event", "sequence": sequence, "sessionId": sessionID, "event": event}
	if commandID != "" {
		msg["commandId"] = commandID
	}
	return msg
}

func InteractionMessage(interactionID, sessionID, kind string, expiresAt int64, payload any) map[string]any {
	return map[string]any{"version": Version, "type": "interaction", "interactionId": interactionID, "sessionId": sessionID, "kind": kind, "expiresAt": expiresAt, "payload": payload}
}

var (
	hashRe   = regexp.MustCompile(`^[a-f0-9]{64}$`)
	base64Re = regexp.MustCompile(`^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$`)
	uuidRe   = regexp.MustCompile(`(?i)^(?:[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`)
)

type field struct {
	optional bool
	def      any
	valid    func(json.RawMessage) bool
}

func validLength(s string, limit int) bool {
	return len(s) <= limit || utf8.RuneCountInString(s) <= limit
}
func fString(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '"' }
func fID(raw json.RawMessage) bool {
	var s string
	return fString(raw) && json.Unmarshal(raw, &s) == nil && s != "" && validLength(s, 128)
}
func fText(raw json.RawMessage) bool         { return fString(raw) && len(raw) <= MaxLineBytes+2 }
func fNonEmptyText(raw json.RawMessage) bool { return fText(raw) && len(raw) > 2 }
func fBool(raw json.RawMessage) bool {
	var b bool
	return json.Unmarshal(raw, &b) == nil && (string(raw) == "true" || string(raw) == "false")
}
func fEnum(values ...string) func(json.RawMessage) bool {
	return func(raw json.RawMessage) bool {
		var s string
		if !fString(raw) || json.Unmarshal(raw, &s) != nil {
			return false
		}
		for _, v := range values {
			if s == v {
				return true
			}
		}
		return false
	}
}
func fInt(min, max int64) func(json.RawMessage) bool {
	return func(raw json.RawMessage) bool {
		var n float64
		if string(raw) == "null" || json.Unmarshal(raw, &n) != nil || math.Trunc(n) != n {
			return false
		}
		return int64(n) >= min && int64(n) <= max
	}
}
func fObject(raw json.RawMessage) bool {
	var m map[string]json.RawMessage
	return len(raw) > 0 && raw[0] == '{' && json.Unmarshal(raw, &m) == nil && m != nil
}
func fUUID(raw json.RawMessage) bool {
	var s string
	return fString(raw) && json.Unmarshal(raw, &s) == nil && uuidRe.MatchString(s)
}
func fHash(raw json.RawMessage) bool {
	var s string
	return fString(raw) && json.Unmarshal(raw, &s) == nil && hashRe.MatchString(s)
}
func fNullableID(raw json.RawMessage) bool {
	return string(raw) == "null" || fID(raw)
}
func fDirection(raw json.RawMessage) bool {
	var n float64
	return json.Unmarshal(raw, &n) == nil && (n == 1 || n == -1)
}

var empty = map[string]field{}

func promptFields(extra map[string]field) map[string]field {
	m := map[string]field{
		"text":        {valid: fText},
		"attachments": {optional: true, valid: func(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '[' }},
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

var restorationFields = map[string]field{
	"sessionId":   {valid: fID},
	"cwd":         {optional: true, valid: fNonEmptyText},
	"destination": {optional: true, valid: fNonEmptyText},
	"copy":        {optional: true, valid: func(raw json.RawMessage) bool { return fBool(raw) || fObject(raw) }},
}

const maxSafeInteger = 1<<53 - 1

var transferBinding = map[string]field{
	"transferId": {valid: fUUID},
	"sessionId":  {valid: fID},
	"revision":   {valid: fInt(0, maxSafeInteger)},
}

func transferFields(extra map[string]field) map[string]field {
	m := map[string]field{}
	for k, v := range transferBinding {
		m[k] = v
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

var exportFields = map[string]field{
	"scope":  {optional: true, def: "active", valid: fEnum("active", "tree")},
	"format": {optional: true, def: "jsonl", valid: fEnum("jsonl", "html")},
	"redact": {optional: true, def: true, valid: fBool},
}

var argSchemas = map[string]map[string]field{
	"reload": empty, "get_settings": empty, "get_available_models": empty, "abort_retry": empty,
	"get_queue": empty, "get_queue_modes": empty, "clear_queue": empty, "get_state": empty,
	"get_commands": empty, "get_messages": empty, "get_entries": empty, "get_tree": empty,
	"clone": empty, "get_model": empty, "get_thinking": empty, "get_retry_state": empty,
	"get_code_mode": empty, "stop_code_mode": empty, "get_warming_state": empty, "stop_warming": empty,
	"resume_warming": empty, "get_tasks": empty, "get_workflows": empty, "get_mcp": empty,
	"set_settings":        {"values": {valid: fObject}, "persist": {optional: true, def: false, valid: fBool}},
	"cycle_model":         {"direction": {optional: true, def: 1, valid: fDirection}},
	"cycle_thinking":      {"direction": {optional: true, def: 1, valid: fDirection}},
	"set_auto_compaction": {"enabled": {valid: fBool}},
	"set_auto_retry":      {"enabled": {valid: fBool}},
	"prompt":              promptFields(map[string]field{"delivery": {optional: true, valid: fEnum("steer", "follow_up")}}),
	"steer":               promptFields(nil),
	"follow_up":           promptFields(nil),
	"set_queue_mode":      {"kind": {valid: fEnum("steer", "follow_up")}, "mode": {valid: fEnum("all", "one-at-a-time")}},
	"abort":               {"scope": {optional: true, def: "run", valid: fEnum("run", "session", "task")}, "taskId": {optional: true, valid: fID}},
	"new_session":         {"cwd": {optional: true, valid: fText}, "persist": {optional: true, valid: fBool}},
	"switch_session":      restorationFields,
	"resume_session":      restorationFields,
	"name_session": {"name": {valid: func(raw json.RawMessage) bool {
		var s string
		return fNonEmptyText(raw) && json.Unmarshal(raw, &s) == nil && validLength(s, 512)
	}}},
	"set_metadata": {
		"name": {optional: true, valid: func(raw json.RawMessage) bool {
			var s string
			return fText(raw) && json.Unmarshal(raw, &s) == nil && validLength(s, 512)
		}},
		"tags":     {optional: true, valid: func(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '[' }},
		"archived": {optional: true, valid: fBool},
	},
	"navigate":             {"entryId": {valid: fNullableID}, "summary": {optional: true, valid: fText}},
	"label":                {"entryId": {valid: fID}, "label": {valid: func(raw json.RawMessage) bool { return string(raw) == "null" || fText(raw) }}},
	"fork":                 {"entryId": {valid: fID}},
	"import_session":       {"data": {valid: fText}, "cwd": {optional: true, valid: fText}},
	"export_session":       exportFields,
	"export_session_begin": exportFields,
	"import_session_begin": {"size": {valid: fInt(1, TransferMaxBytes)}, "sha256": {valid: fHash}, "cwd": {optional: true, valid: fNonEmptyText}},
	"read_transfer_chunk":  transferFields(map[string]field{"offset": {valid: fInt(0, TransferMaxBytes)}, "length": {valid: fInt(1, TransferChunkBytes)}}),
	"write_transfer_chunk": transferFields(map[string]field{
		"offset": {valid: fInt(0, TransferMaxBytes)}, "length": {valid: fInt(1, TransferChunkBytes)},
		"data": {valid: func(raw json.RawMessage) bool {
			var s string
			return fString(raw) && json.Unmarshal(raw, &s) == nil && len(s) >= 4 && len(s) <= 4*((TransferChunkBytes+2)/3) && base64Re.MatchString(s)
		}},
		"sha256": {valid: fHash},
	}),
	"finish_transfer":      transferBinding,
	"cancel_transfer":      transferBinding,
	"set_model":            {"provider": {optional: true, valid: fID}, "model": {valid: fID}},
	"set_thinking":         {"level": {valid: fEnum("off", "minimal", "low", "medium", "high", "xhigh", "max")}},
	"compact":              {"instructions": {optional: true, valid: fText}},
	"bash":                 {"command": {valid: fNonEmptyText}, "excludeFromContext": {optional: true, def: false, valid: fBool}},
	"stop_task":            {"taskId": {valid: fID}},
	"stop_workflow":        {"runId": {valid: fID}},
	"mcp_resources":        {"server": {valid: fID}, "cursor": {optional: true, valid: fText}, "limit": {optional: true, valid: fInt(1, 4096)}},
	"mcp_templates":        {"server": {valid: fID}, "cursor": {optional: true, valid: fText}, "limit": {optional: true, valid: fInt(1, 4096)}},
	"mcp_read":             {"server": {valid: fID}, "uri": {valid: fNonEmptyText}},
	"mcp_register":         {"config": {valid: fObject}},
	"mcp_unregister":       {"server": {valid: fID}},
	"mcp_connect":          {"server": {valid: fID}},
	"mcp_disconnect":       {"server": {valid: fID}},
	"mcp_login":            {"server": {valid: fID}, "callbackUrl": {optional: true, valid: fNonEmptyText}},
	"mcp_logout":           {"server": {valid: fID}},
	"mcp_exposure":         {"server": {valid: fID}, "tool": {optional: true, valid: fText}, "exposure": {optional: true, valid: fEnum("direct", "deferred", "hidden", "code-mode")}},
	"diagnostics":          {"includeTranscript": {optional: true, def: false, valid: fBool}},
	"interaction_response": {"interactionId": {valid: fID}, "sessionId": {valid: fID}, "response": {valid: func(raw json.RawMessage) bool { return len(raw) > 0 }}},
}

// ParseRequest validates the envelope and per-command args (strict keys,
// defaults, refinements), mirroring parseRpcRequest.
func ParseRequest(raw []byte) (*Request, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, errors.New("Invalid RPC request")
	}
	for key := range envelope {
		switch key {
		case "version", "type", "commandId", "command", "args":
		default:
			return nil, errors.New("Invalid RPC request")
		}
	}
	var req Request
	if v, ok := envelope["version"]; !ok || !fInt(Version, Version)(v) {
		return nil, errors.New("Invalid RPC request")
	}
	req.Version = Version
	if v, ok := envelope["type"]; !ok || json.Unmarshal(v, &req.Type) != nil || req.Type != "request" {
		return nil, errors.New("Invalid RPC request")
	}
	if v, ok := envelope["commandId"]; !ok || !fID(v) || json.Unmarshal(v, &req.CommandID) != nil {
		return nil, errors.New("Invalid RPC request")
	}
	if v, ok := envelope["command"]; !ok || !fString(v) || json.Unmarshal(v, &req.Command) != nil || !commandSet[req.Command] {
		return nil, errors.New("Invalid RPC request")
	}
	argsRaw := envelope["args"]
	if len(argsRaw) == 0 {
		argsRaw = json.RawMessage("{}")
	}
	args, err := validateArgs(req.Command, argsRaw)
	if err != nil {
		return nil, err
	}
	req.Args = args
	return &req, nil
}

func validateArgs(command string, raw json.RawMessage) (map[string]any, error) {
	schema, ok := argSchemas[command]
	if !ok {
		return nil, errors.New("Invalid RPC request")
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil || data == nil {
		return nil, errors.New("Invalid RPC request")
	}
	for key := range data {
		if _, valid := schema[key]; !valid {
			return nil, fmt.Errorf("Invalid RPC request")
		}
	}
	out := make(map[string]any, len(schema))
	for name, spec := range schema {
		value, present := data[name]
		if !present {
			if spec.def != nil {
				out[name] = spec.def
			} else if !spec.optional {
				return nil, errors.New("Invalid RPC request")
			}
			continue
		}
		if !spec.valid(value) {
			return nil, errors.New("Invalid RPC request")
		}
		var decoded any
		if err := json.Unmarshal(value, &decoded); err != nil {
			return nil, errors.New("Invalid RPC request")
		}
		out[name] = decoded
	}
	if err := refine(command, out); err != nil {
		return nil, err
	}
	return out, nil
}

func refine(command string, args map[string]any) error {
	switch command {
	case "set_settings":
		data, err := json.Marshal(args["values"])
		if err != nil {
			return err
		}
		_, err = config.ParsePreferencesPatch(data)
		return err
	case "mcp_login":
		if callback, ok := args["callbackUrl"].(string); ok {
			parsed, err := url.Parse(callback)
			if err != nil || !parsed.IsAbs() {
				return errors.New("invalid callback URL")
			}
		}
	case "label":
		if label, ok := args["label"].(string); ok && !validLength(label, 512) {
			return errors.New("invalid label")
		}
	case "set_metadata":
		tags, _ := args["tags"].([]any)
		if len(tags) > 64 {
			return errors.New("too many tags")
		}
		for _, v := range tags {
			if tag, ok := v.(string); !ok || !validLength(tag, 128) {
				return errors.New("invalid tag")
			}
		}
	case "prompt", "steer", "follow_up":
		text, _ := args["text"].(string)
		attachments, _ := args["attachments"].([]any)
		for _, item := range attachments {
			if _, ok := item.(map[string]any); !ok {
				return errors.New("invalid attachment")
			}
		}
		if strings.TrimSpace(text) == "" && len(attachments) == 0 {
			return errors.New("Prompt input is empty")
		}
	case "abort":
		if args["scope"] == "task" {
			if id, _ := args["taskId"].(string); id == "" {
				return errors.New("task scope requires taskId")
			}
		}
	case "switch_session", "resume_session":
		_, hasCwd := args["cwd"]
		copyVal := args["copy"]
		if confirmation, ok := copyVal.(map[string]any); ok {
			source, _ := confirmation["sourceSessionId"].(string)
			cwd, _ := confirmation["sourceCwd"].(string)
			revision, number := confirmation["sourceRevision"].(float64)
			leaf, present := confirmation["sourceLeafId"]
			id, isString := leaf.(string)
			dest, _ := confirmation["destination"].(string)
			if len(confirmation) != 5 || source == "" || !validLength(source, 128) || cwd == "" || dest == "" || !number || revision < 0 || revision > maxSafeInteger || math.Trunc(revision) != revision || !present || leaf != nil && (!isString || id == "" || !validLength(id, 128)) {
				return errors.New("invalid copy confirmation")
			}
		}
		copyTruthy := copyVal != nil && copyVal != false
		_, hasDest := args["destination"]
		if (hasCwd || copyTruthy) && !hasDest {
			return errors.New("An explicit source project or copy requires an explicit destination")
		}
	case "write_transfer_chunk":
		data, _ := args["data"].(string)
		length, _ := args["length"].(float64)
		if len(data) != 4*((int(length)+2)/3) {
			return errors.New("Base64 length mismatch")
		}
	}
	return nil
}
