package conversation

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type ToolUseBlock struct {
	ToolUseID      string         `json:"toolUseId"`
	ToolName       string         `json:"toolName"`
	Arguments      map[string]any `json:"arguments"`
	ParseError     string         `json:"parseError,omitempty"`
	ProviderItemID string         `json:"providerItemId,omitempty"`
}

type ToolArtifact struct {
	ID       string `json:"id"`
	Path     string `json:"path,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Size     *int   `json:"size,omitempty"`
	Hash     string `json:"hash,omitempty"`
}

type ToolResultBlock struct {
	StructuredContent map[string]any   `json:"structuredContent,omitempty"`
	RawContent        []any            `json:"rawContent,omitempty"`
	Artifact          *ToolArtifact    `json:"artifact,omitempty"`
	ToolUseID         string           `json:"toolUseId"`
	Content           string           `json:"content"`
	IsError           bool             `json:"isError"`
	ContentBlocks     []map[string]any `json:"contentBlocks,omitempty"`
}

type ThinkingBlock struct {
	Type      string `json:"type"`
	Thinking  string `json:"thinking,omitempty"`
	Signature string `json:"signature,omitempty"`
	Data      string `json:"data,omitempty"`
}

func (b ThinkingBlock) MarshalJSON() ([]byte, error) {
	if b.Type == "redacted_thinking" {
		return json.Marshal(struct {
			Type string `json:"type"`
			Data string `json:"data"`
		}{b.Type, b.Data})
	}
	return json.Marshal(struct {
		Type      string `json:"type"`
		Thinking  string `json:"thinking"`
		Signature string `json:"signature"`
	}{b.Type, b.Thinking, b.Signature})
}

type UserInput struct {
	ID        string `json:"id"`
	Timestamp int64  `json:"timestamp"`
}

type UserBashResult struct {
	Command            string  `json:"command"`
	Output             string  `json:"output"`
	IsError            bool    `json:"isError"`
	Elapsed            float64 `json:"elapsed"`
	Status             string  `json:"status"`
	ExcludeFromContext bool    `json:"excludeFromContext"`
}

type Message struct {
	FileOperations *FileOperations   `json:"fileOperations,omitempty"`
	Role           string            `json:"role"`
	Content        string            `json:"content"`
	ContentBlocks  []map[string]any  `json:"-"`
	ThinkingBlocks []ThinkingBlock   `json:"thinkingBlocks,omitempty"`
	ToolUses       []ToolUseBlock    `json:"toolUses,omitempty"`
	ToolResults    []ToolResultBlock `json:"toolResults,omitempty"`
	UserBash       *UserBashResult   `json:"userBash,omitempty"`
	UserInput      *UserInput        `json:"userInput,omitempty"`
}

type messageFields Message

func (m Message) MarshalJSON() ([]byte, error) {
	var content any = m.Content
	if m.ContentBlocks != nil {
		content = m.ContentBlocks
	}
	return json.Marshal(struct {
		messageFields
		Content any `json:"content"`
	}{messageFields(m), content})
}

func (m *Message) UnmarshalJSON(data []byte) error {
	var value struct {
		messageFields
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	msg := Message(value.messageFields)
	var dest any = &msg.Content
	if len(value.Content) > 0 && value.Content[0] == '[' {
		dest = &msg.ContentBlocks
	}
	if err := json.Unmarshal(value.Content, dest); err != nil {
		return err
	}
	*m = msg
	return nil
}

func (m Message) HasContent() bool { return m.Content != "" || len(m.ContentBlocks) > 0 }

func (m Message) ContentText() string {
	if len(m.ContentBlocks) == 0 {
		return m.Content
	}
	var parts []string
	for _, block := range m.ContentBlocks {
		if block["type"] == "text" {
			if value, ok := block["text"].(string); ok {
				parts = append(parts, value)
			}
		}
	}
	return strings.Join(parts, "\n")
}

type Manager struct {
	mu              sync.RWMutex
	history         []Message
	deferredPrompts []Message
	ltmInjected     bool
	baselineTokens  int
	anchorCount     int
	hasUsage        bool
}

func NewManager() *Manager {
	return &Manager{}
}

func (m *Manager) AddUserMessage(content string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, Message{Role: "user", Content: content})
}

// AddUserMessageBlocks appends a user message whose content is a block array
// (text plus image blocks), mirroring the reference addUserMessage accepting
// string | Record<string, unknown>[].
func (m *Manager) AddUserMessageBlocks(blocks []map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, Message{Role: "user", ContentBlocks: blocks})
}

func (m *Manager) AddAssistantMessage(content string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, Message{Role: "assistant", Content: content})
}

func (m *Manager) AddToolUseMessage(text, toolUseID, toolName string, arguments map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, Message{
		Role:    "assistant",
		Content: text,
		ToolUses: []ToolUseBlock{{
			ToolUseID: toolUseID,
			ToolName:  toolName,
			Arguments: arguments,
		}},
	})
}

func (m *Manager) AddAssistantMessageWithTools(text string, toolUses []ToolUseBlock) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, Message{
		Role:     "assistant",
		Content:  text,
		ToolUses: toolUses,
	})
}

func (m *Manager) AddAssistantFull(text string, thinking []ThinkingBlock, toolUses []ToolUseBlock) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, Message{
		Role:           "assistant",
		Content:        text,
		ThinkingBlocks: thinking,
		ToolUses:       toolUses,
	})
}

func (m *Manager) AddToolResultMessage(toolUseID, content string, isError bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, Message{
		Role: "user",
		ToolResults: []ToolResultBlock{{
			ToolUseID: toolUseID,
			Content:   content,
			IsError:   isError,
		}},
	})
}

func (m *Manager) AddToolResultsMessage(results []ToolResultBlock) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, Message{
		Role:        "user",
		ToolResults: results,
	})
}

func (m *Manager) AddSystemReminder(content string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.addSystemReminder(content)
}

func (m *Manager) addSystemReminder(content string) {
	m.history = append(m.history, Message{
		Role:    "user",
		Content: WrapSystemReminder(content),
	})
}

func (m *Manager) HasReminderContaining(marker string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, msg := range m.history {
		content := any(msg.Content)
		if len(msg.ContentBlocks) > 0 {
			content = msg.ContentBlocks
		}
		if msg.Role == "user" && strings.Contains(utils.ContentToText(content), marker) {
			return true
		}
	}
	return false
}

func (m *Manager) InjectLongTermMemory(instructions, memories, skills string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ltmInjected {
		return
	}
	today := time.Now().UTC().Format("2006-01-02")
	wrapped, ok := BuildLongTermMemoryReminder(instructions, memories, skills, today)
	if !ok {
		return
	}
	m.history = append([]Message{{Role: "user", Content: wrapped}}, m.history...)
	m.ltmInjected = true
}

func (m *Manager) AppendMessages(messages []Message) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, messages...)
}

func (m *Manager) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.history)
}

func (m *Manager) TruncateTo(index int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 {
		index = 0
	}
	if index > len(m.history) {
		return
	}
	m.history = m.history[:index]
	m.clearUsageAnchor()
	if index == 0 {
		m.ltmInjected = false
	}
}

func (m *Manager) LastMessage(role string) (Message, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := len(m.history) - 1; i >= 0; i-- {
		if role == "" || m.history[i].Role == role {
			return m.history[i], true
		}
	}
	return Message{}, false
}

func (m *Manager) SnapshotParentMessages(count int) string {
	if m == nil || count <= 0 {
		return ""
	}
	messages := m.RecentMessages(count)
	var b strings.Builder
	for i, msg := range messages {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("[")
		b.WriteString(msg.Role)
		b.WriteString("] ")
		b.WriteString(msg.ContentText())
	}
	return b.String()
}

// Snapshot detaches mutable fields before a conversation crosses the host boundary.
func (m *Manager) Snapshot() ([]Message, error) {
	return detachMessages(m.GetMessages())
}

// SessionSnapshot omits the model-only prefix while preserving ordinary reminders and user input.
func (m *Manager) SessionSnapshot() ([]Message, error) {
	m.mu.RLock()
	history := m.history
	if m.ltmInjected {
		history = history[1:]
	}
	messages := make([]Message, len(history))
	copy(messages, history)
	m.mu.RUnlock()
	return detachMessages(messages)
}

func CloneMessages(messages []Message) ([]Message, error) {
	return detachMessages(slices.Clone(messages))
}

func (m *Message) hasNestedContent() bool {
	return m.ContentBlocks != nil || m.ThinkingBlocks != nil || m.ToolUses != nil || m.ToolResults != nil || m.FileOperations != nil
}

// JSONValue exposes the decoded wire shape for bounded validation.
func (m *Message) JSONValue() (any, error) {
	if !m.hasNestedContent() && m.UserInput == nil && m.UserBash == nil && utf8.ValidString(m.Role) && utf8.ValidString(m.Content) {
		return map[string]any{"role": m.Role, "content": m.Content}, nil
	}
	return utils.CloneJSON[any](m)
}

func detachMessages(messages []Message) ([]Message, error) {
	for i := range messages {
		msg := &messages[i]
		if msg.hasNestedContent() {
			detached, err := utils.CloneJSON(*msg)
			if err != nil {
				return nil, err
			}
			*msg = detached
			continue
		}
		if msg.UserInput != nil {
			input := *msg.UserInput
			msg.UserInput = &input
		}
		if msg.UserBash != nil {
			bash := *msg.UserBash
			msg.UserBash = &bash
		}
	}
	return messages, nil
}

func (m *Manager) GetMessages() []Message {
	return m.RecentMessages(math.MaxInt)
}

func (m *Manager) RecentMessages(limit int) []Message {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := min(len(m.history), max(0, limit))
	result := make([]Message, count)
	copy(result, m.history[len(m.history)-count:])
	return result
}

func (m *Manager) ReplaceToolResults(msgIndex int, newResults []ToolResultBlock) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if msgIndex < 0 || msgIndex >= len(m.history) {
		return
	}
	m.history[msgIndex].ToolResults = newResults
}

func (m *Manager) RecordUsageAnchor(input, output, cacheRead, cacheCreation int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	baseline := input + cacheRead + cacheCreation + output
	if baseline <= 0 {
		return
	}
	m.baselineTokens = baseline
	m.anchorCount = len(m.history)
	m.hasUsage = true
}

func (m *Manager) ClearUsageAnchor() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clearUsageAnchor()
}

func (m *Manager) clearUsageAnchor() {
	m.baselineTokens = 0
	m.anchorCount = 0
	m.hasUsage = false
}

func (m *Manager) UsageAnchorState() (baselineTokens, anchorCount int, hasUsage bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.baselineTokens, m.anchorCount, m.hasUsage
}

func (m *Manager) Fork() *Manager {
	m.mu.RLock()
	defer m.mu.RUnlock()
	data, err := json.Marshal(m.history)
	if err != nil {
		panic(err)
	}
	fork := Manager{ltmInjected: m.ltmInjected, baselineTokens: m.baselineTokens, anchorCount: m.anchorCount, hasUsage: m.hasUsage}
	if err := json.Unmarshal(data, &fork.history); err != nil {
		panic(err)
	}
	return &fork
}
func (m *Manager) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = nil
	m.deferredPrompts = nil
	m.ltmInjected = false
	m.clearUsageAnchor()
}
func (m *Manager) ReplaceWithCompacted(summary string, keep []Message, details *FileOperations) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append([]Message{{Role: "user", Content: summary, FileOperations: details}}, keep...)
	m.ltmInjected = false
	m.clearUsageAnchor()
}
func (m *Manager) latestSystemReminder(marker string) string {
	prefix := SystemReminderOpen + "\n" + marker
	for i := len(m.history) - 1; i >= 0; i-- {
		msg := &m.history[i]
		if msg.Role == "user" && msg.UserInput == nil && strings.HasPrefix(msg.Content, prefix) {
			return msg.Content
		}
	}
	return ""
}

func (m *Manager) HasSystemReminder(marker string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.latestSystemReminder(marker) != ""
}

func (m *Manager) AddSystemReminderIfChanged(marker, content string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.latestSystemReminder(marker) != WrapSystemReminder(content) {
		m.addSystemReminder(content)
	}
}

func (m *Manager) UsageSnapshot() (messages []Message, baselineTokens, anchorCount int, hasUsage bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	messages = append([]Message(nil), m.history...)
	return messages, m.baselineTokens, m.anchorCount, m.hasUsage
}

func (m *Manager) DeferPrompt(msg Message) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deferredPrompts = append(m.deferredPrompts, msg)
}

func (m *Manager) DeferredPrompts() []Message {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Message(nil), m.deferredPrompts...)
}

func (m *Manager) ClearDeferredPrompts() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deferredPrompts = nil
}
