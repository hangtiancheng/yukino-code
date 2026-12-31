package conversation

import "slices"

func EnsureToolPairing(messages []Message) []Message {
	out := make([]Message, 0, len(messages))
	for i := 0; i < len(messages); i++ {
		m := messages[i]
		if m.Role == "assistant" && len(m.ToolUses) > 0 {
			out = append(out, m)
			pending := make(map[string]bool, len(m.ToolUses))
			for _, use := range m.ToolUses {
				pending[use.ToolUseID] = true
			}
			var results []ToolResultBlock
			var groups []Message
			for i+1 < len(messages) {
				next := messages[i+1]
				if next.Role != "user" || len(next.ToolResults) == 0 || len(next.ToolUses) > 0 {
					break
				}
				i++
				groups = append(groups, next)
				for _, result := range next.ToolResults {
					if pending[result.ToolUseID] {
						results = append(results, result)
						delete(pending, result.ToolUseID)
					}
				}
			}
			for _, use := range m.ToolUses {
				if pending[use.ToolUseID] {
					results = append(results, ToolResultBlock{ToolUseID: use.ToolUseID, Content: InterruptedToolResult, IsError: true})
					delete(pending, use.ToolUseID)
				}
			}
			merged := Message{Role: "user"}
			if len(groups) > 0 {
				merged = groups[0]
			}
			merged.ToolResults = results
			out = append(out, merged)
			if len(groups) > 1 {
				for _, remaining := range groups[1:] {
					if remaining.HasContent() || len(remaining.ThinkingBlocks) > 0 {
						remaining.ToolResults = nil
						out = append(out, remaining)
					}
				}
			}
			continue
		}
		if len(m.ToolResults) > 0 {
			if !m.HasContent() && len(m.ToolUses) == 0 && len(m.ThinkingBlocks) == 0 {
				continue
			}
			m.ToolResults = nil
		}
		out = append(out, m)
	}
	return out
}

func (m *Manager) PendingToolUses(name string) []ToolUseBlock {
	m.mu.RLock()
	defer m.mu.RUnlock()
	pending := map[string]int{}
	var calls []ToolUseBlock
	for i := range m.history {
		msg := &m.history[i]
		for _, use := range msg.ToolUses {
			if name != "" && use.ToolName != name {
				continue
			}
			if pos, ok := pending[use.ToolUseID]; ok {
				calls[pos] = use
				continue
			}
			pending[use.ToolUseID] = len(calls)
			calls = append(calls, use)
		}
		for _, result := range msg.ToolResults {
			delete(pending, result.ToolUseID)
		}
		if len(pending) == 0 && len(calls) > 0 {
			clear(calls)
			calls = calls[:0]
		}
	}
	out := calls[:0]
	for i, use := range calls {
		if pos, ok := pending[use.ToolUseID]; ok && pos == i {
			out = append(out, use)
		}
	}
	clear(calls[len(out):])
	return out
}

func (m *Manager) HasPendingToolResults() bool { return len(m.PendingToolUses("")) > 0 }

func (m *Manager) InsertRecoveredToolResult(result ToolResultBlock) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.history) - 1; i >= 0; i-- {
		for _, call := range m.history[i].ToolUses {
			if call.ToolUseID != result.ToolUseID {
				continue
			}
			if i+1 < len(m.history) && len(m.history[i+1].ToolResults) > 0 {
				m.history[i+1].ToolResults = append(m.history[i+1].ToolResults, result)
			} else {
				m.history = slices.Insert(m.history, i+1, Message{Role: "user", ToolResults: []ToolResultBlock{result}})
			}
			m.clearUsageAnchor()
			return
		}
	}
}
