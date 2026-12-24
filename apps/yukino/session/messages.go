package session

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
)

type ToolUseRecord struct {
	ToolUseID      string         `json:"tool_use_id"`
	ToolName       string         `json:"tool_name"`
	Arguments      map[string]any `json:"arguments,omitempty"`
	ProviderItemID string         `json:"provider_item_id,omitempty"`
}

type ToolResultRecord struct {
	Artifact          *conversation.ToolArtifact `json:"artifact,omitempty"`
	StructuredContent map[string]any             `json:"structured_content,omitempty"`
	RawContent        []any                      `json:"raw_content,omitempty"`
	ToolUseID         string                     `json:"tool_use_id"`
	Content           string                     `json:"content"`
	ContentBlocks     []any                      `json:"content_blocks,omitempty"`
	IsError           bool                       `json:"is_error,omitempty"`
}

type Message struct {
	FileOperations *conversation.FileOperations `json:"file_operations,omitempty"`
	State          *RuntimeState                `json:"state,omitempty"`
	Historical     bool                         `json:"historical,omitempty"`
	Role           string                       `json:"role"`
	Type           string                       `json:"type,omitempty"`
	Content        string                       `json:"content"`
	ContentBlocks  []map[string]any             `json:"-"`
	Timestamp      float64                      `json:"timestamp"`
	ToolUses       []ToolUseRecord              `json:"tool_uses,omitempty"`
	ToolResults    []ToolResultRecord           `json:"tool_results,omitempty"`
	ThinkingBlocks []conversation.ThinkingBlock `json:"thinking_blocks,omitempty"`
	UserBash       *conversation.UserBashResult `json:"user_bash,omitempty"`
	UserInput      *conversation.UserInput      `json:"user_input,omitempty"`
}

type messageFields Message

func (m Message) MarshalJSON() ([]byte, error) {
	if m.ContentBlocks == nil {
		return json.Marshal(messageFields(m))
	}
	return json.Marshal(struct {
		messageFields
		Content []map[string]any `json:"content"`
	}{messageFields(m), m.ContentBlocks})
}

func decodeMessage(data []byte, kept bool) (Message, error) {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return Message{}, err
	}
	return messageFromFields(raw, kept)
}

func messageFromFields(raw map[string]any, kept bool) (Message, error) {
	var m Message
	m.Role, _ = raw["role"].(string)
	if m.Role != "system" && m.Role != "assistant" && m.Role != "user" {
		return Message{}, invalidRecord
	}
	ts, ok := raw["timestamp"].(float64)
	if !kept && (!ok || ts < 0 || ts > 8640000000000000) {
		return Message{}, invalidRecord
	}
	m.Timestamp = ts
	if !optional(raw, "historical", &m.Historical) || !optional(raw, "type", &m.Type) {
		return Message{}, invalidRecord
	}
	switch content := raw["content"].(type) {
	case string:
		m.Content = content
	case []any:
		m.ContentBlocks = make([]map[string]any, len(content))
		for i, block := range content {
			b, ok := block.(map[string]any)
			if !ok {
				return Message{}, invalidRecord
			}
			m.ContentBlocks[i] = b
		}
	default:
		return Message{}, invalidRecord
	}
	if m.Type == TypeRuntimeState {
		if kept || m.Role != "system" || m.Content != "" || m.ContentBlocks != nil {
			return Message{}, invalidRecord
		}
		for field := range raw {
			switch field {
			case "type", "role", "content", "timestamp", "state", "historical":
			default:
				return Message{}, invalidRecord
			}
		}
		state, err := decodeRuntimeState(raw["state"])
		if err != nil {
			return Message{}, err
		}
		m.State = state
		return m, nil
	}
	if _, exists := raw["state"]; exists {
		return Message{}, invalidRecord
	}
	if v, exists := raw["file_operations"]; exists {
		m.FileOperations = conversation.DeclaredFileOperations(map[string]any{"fileOperations": v})
		if m.FileOperations == nil {
			return Message{}, invalidRecord
		}
	}
	if v, exists := raw["user_input"]; exists {
		input, _ := v.(map[string]any)
		id, _ := input["id"].(string)
		timestamp, ok := input["timestamp"].(float64)
		parsed, err := uuid.Parse(id)
		if err != nil || len(id) != 36 || parsed.String() != strings.ToLower(id) || !ok || timestamp < 0 || timestamp > 9007199254740991 || timestamp != float64(int64(timestamp)) {
			return Message{}, invalidRecord
		}
		m.UserInput = &conversation.UserInput{ID: id, Timestamp: int64(timestamp)}
	}
	if v, exists := raw["user_bash"]; exists {
		b, _ := v.(map[string]any)
		bash := &conversation.UserBashResult{}
		if !required(b, "command", &bash.Command) || !required(b, "output", &bash.Output) || !required(b, "isError", &bash.IsError) || !required(b, "elapsed", &bash.Elapsed) || !required(b, "excludeFromContext", &bash.ExcludeFromContext) || !required(b, "status", &bash.Status) ||
			bash.Status != "completed" && bash.Status != "failed" && bash.Status != "stopped" {
			return Message{}, invalidRecord
		}
		m.UserBash = bash
	}
	if !blocks(raw, "tool_uses", &m.ToolUses, decodeUse) || !blocks(raw, "tool_results", &m.ToolResults, decodeResult) || !blocks(raw, "thinking_blocks", &m.ThinkingBlocks, decodeThinking) {
		return Message{}, invalidRecord
	}
	return m, nil
}

func required[T any](raw map[string]any, key string, out *T) bool {
	value, ok := raw[key].(T)
	*out = value
	return ok
}
func optional[T any](raw map[string]any, key string, out *T) bool {
	_, exists := raw[key]
	return !exists || required(raw, key, out)
}

func blocks[T any](raw map[string]any, key string, out *[]T, decode func(map[string]any, *T) bool) bool {
	v, exists := raw[key]
	if !exists {
		return true
	}
	list, ok := v.([]any)
	if !ok {
		return false
	}
	items := make([]T, len(list))
	for i, item := range list {
		fields, ok := item.(map[string]any)
		if !ok || !decode(fields, &items[i]) {
			return false
		}
	}
	*out = items
	return true
}

func decodeUse(v map[string]any, use *ToolUseRecord) bool {
	return required(v, "tool_use_id", &use.ToolUseID) && required(v, "tool_name", &use.ToolName) &&
		optional(v, "arguments", &use.Arguments) && optional(v, "provider_item_id", &use.ProviderItemID)
}

func decodeResult(v map[string]any, result *ToolResultRecord) bool {
	if ref, exists := v["artifact"]; exists {
		fields, _ := ref.(map[string]any)
		a := &conversation.ToolArtifact{}
		if !required(fields, "id", &a.ID) || a.ID == "" || !optional(fields, "path", &a.Path) || !optional(fields, "hash", &a.Hash) || !optional(fields, "mimeType", &a.MimeType) {
			return false
		}
		if raw, exists := fields["size"]; exists {
			size, ok := raw.(float64)
			if !ok || size < 0 || size != float64(int(size)) {
				return false
			}
			a.Size = new(int(size))
		}
		result.Artifact = a
	}
	return required(v, "tool_use_id", &result.ToolUseID) && required(v, "content", &result.Content) &&
		optional(v, "is_error", &result.IsError) && optional(v, "content_blocks", &result.ContentBlocks) &&
		optional(v, "structured_content", &result.StructuredContent) && optional(v, "raw_content", &result.RawContent)
}

func decodeThinking(v map[string]any, block *conversation.ThinkingBlock) bool {
	block.Type, _ = v["type"].(string)
	switch block.Type {
	case "thinking":
		return required(v, "thinking", &block.Thinking) && required(v, "signature", &block.Signature)
	case "redacted_thinking":
		return required(v, "data", &block.Data)
	}
	return false
}

func (m *Message) UnmarshalJSON(data []byte) error {
	result, err := decodeMessage(data, false)
	if err == nil {
		*m = result
	}
	return err
}

func (m Message) Empty() bool {
	return m.Content == "" && len(m.ContentBlocks) == 0 && len(m.ToolUses) == 0 && len(m.ToolResults) == 0 && len(m.ThinkingBlocks) == 0
}

func Now() float64 { return float64(time.Now().UnixMilli()) / 1000 }

func FromConversation(msg conversation.Message) Message {
	rec := Message{FileOperations: msg.FileOperations, Role: msg.Role, Content: msg.Content, ContentBlocks: msg.ContentBlocks, Timestamp: Now(), UserBash: msg.UserBash}
	if msg.Role == "user" && msg.UserBash == nil {
		rec.UserInput = msg.UserInput
	}
	if msg.Role == "assistant" {
		rec.ThinkingBlocks = msg.ThinkingBlocks
	}
	for _, tu := range msg.ToolUses {
		rec.ToolUses = append(rec.ToolUses, ToolUseRecord{ToolUseID: tu.ToolUseID, ToolName: tu.ToolName, Arguments: tu.Arguments, ProviderItemID: tu.ProviderItemID})
	}
	for _, tr := range msg.ToolResults {
		record := ToolResultRecord{ToolUseID: tr.ToolUseID, Content: tr.Content, IsError: tr.IsError, StructuredContent: tr.StructuredContent, RawContent: tr.RawContent, Artifact: tr.Artifact}
		for _, block := range tr.ContentBlocks {
			record.ContentBlocks = append(record.ContentBlocks, block)
		}
		rec.ToolResults = append(rec.ToolResults, record)
	}
	return rec
}

func (m Message) ToConversation() conversation.Message {
	msg := conversation.Message{FileOperations: m.FileOperations, Role: m.Role, Content: m.Content, ContentBlocks: m.ContentBlocks, UserBash: m.UserBash}
	if m.Role == "user" {
		msg.UserInput = m.UserInput
	}
	if m.Role == "assistant" {
		msg.ThinkingBlocks = m.ThinkingBlocks
	}
	for _, tu := range m.ToolUses {
		args := tu.Arguments
		if args == nil {
			args = map[string]any{}
		}
		msg.ToolUses = append(msg.ToolUses, conversation.ToolUseBlock{ToolUseID: tu.ToolUseID, ToolName: tu.ToolName, Arguments: args, ProviderItemID: tu.ProviderItemID})
	}
	for _, tr := range m.ToolResults {
		result := conversation.ToolResultBlock{ToolUseID: tr.ToolUseID, Content: tr.Content, IsError: tr.IsError, StructuredContent: tr.StructuredContent, RawContent: tr.RawContent, Artifact: tr.Artifact}
		for _, raw := range tr.ContentBlocks {
			if block := conversation.NormalizeToolResultContentBlock(raw); block != nil {
				result.ContentBlocks = append(result.ContentBlocks, block)
			}
		}
		msg.ToolResults = append(msg.ToolResults, result)
	}
	return msg
}

type KeepMessage Message

func (m KeepMessage) MarshalJSON() ([]byte, error) {
	var content any = m.Content
	if m.ContentBlocks != nil {
		content = m.ContentBlocks
	}
	return json.Marshal(struct {
		messageFields
		Content   any      `json:"content"`
		Timestamp *float64 `json:"timestamp,omitempty"`
		Type      string   `json:"type,omitempty"`
	}{messageFields: messageFields(m), Content: content})
}

func (m *KeepMessage) UnmarshalJSON(data []byte) error {
	message, err := decodeMessage(data, true)
	if err == nil {
		*m = KeepMessage(message)
	}
	return err
}
func FromConversationKeep(msg conversation.Message) KeepMessage {
	return KeepMessage(FromConversation(msg))
}

func recoveredResult(m Message) (conversation.ToolResultBlock, error) {
	var payload struct {
		ID     string
		Result struct {
			Output            *string
			IsError           *bool
			ContentBlocks     []any
			StructuredContent map[string]any
			RawContent        []any
			Artifact          *conversation.ToolArtifact
		}
	}
	if m.Role != "system" || json.Unmarshal([]byte(m.Content), &payload) != nil || payload.ID == "" || payload.Result.Output == nil || payload.Result.IsError == nil {
		return conversation.ToolResultBlock{}, invalidRecord
	}
	result := conversation.ToolResultBlock{ToolUseID: payload.ID, Content: *payload.Result.Output, IsError: *payload.Result.IsError, StructuredContent: payload.Result.StructuredContent, RawContent: payload.Result.RawContent, Artifact: payload.Result.Artifact}
	for _, b := range payload.Result.ContentBlocks {
		if block := conversation.NormalizeToolResultContentBlock(b); block != nil {
			result.ContentBlocks = append(result.ContentBlocks, block)
		}
	}
	return result, nil
}
