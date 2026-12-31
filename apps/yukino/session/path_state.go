package session

import (
	"encoding/json"
	"slices"
	"strings"
)

type pathState struct {
	depth         int
	seen, pending map[string]bool
}

func (s *pathState) advance(m Message) error {
	s.depth++
	uses, results := len(m.ToolUses), len(m.ToolResults)
	if s.depth > 4096 || m.Timestamp < 0 || m.Timestamp > 8640000000000000 ||
		m.Role != "assistant" && (uses > 0 || len(m.ThinkingBlocks) > 0) ||
		m.Role != "user" && (results > 0 || m.UserBash != nil || m.UserInput != nil) ||
		m.Role != "user" && m.Role != "assistant" && m.Role != "system" {
		return invalidRecord
	}
	if m.UserBash != nil {
		if results > 0 || m.UserInput != nil {
			return invalidRecord
		}
		if m.UserBash.ExcludeFromContext {
			return nil
		}
	}
	switch m.Type {
	case TypeCompactBoundary:
		var b CompactBoundary
		if m.Role != "system" || len(s.pending) != 0 || json.Unmarshal([]byte(m.Content), &b) != nil || b.Keep == nil || strings.TrimSpace(b.Summary) == "" {
			return invalidRecord
		}
		var kept pathState
		for _, item := range b.Keep {
			if err := kept.advance(Message(item)); err != nil {
				return err
			}
		}
		if len(kept.pending) != 0 {
			return invalidRecord
		}
		return nil
	case CodeModeRecovery:
		result, err := recoveredResult(m)
		if err != nil || !s.pending[result.ToolUseID] {
			return invalidRecord
		}
		delete(s.pending, result.ToolUseID)
		return nil
	}
	switch {
	case uses > 0:
		if len(s.pending) != 0 {
			return invalidRecord
		}
		if s.seen == nil {
			s.seen = make(map[string]bool)
			s.pending = make(map[string]bool)
		}
		for _, use := range m.ToolUses {
			if use.ToolUseID == "" || use.ToolName == "" || s.seen[use.ToolUseID] {
				return invalidRecord
			}
			s.seen[use.ToolUseID] = true
			s.pending[use.ToolUseID] = true
		}
	case results > 0:
		for _, result := range m.ToolResults {
			if !s.pending[result.ToolUseID] {
				return invalidRecord
			}
			delete(s.pending, result.ToolUseID)
		}
	case len(s.pending) != 0 && m.Role != "system" && (!m.Empty() || m.UserInput != nil || m.UserBash != nil):
		return invalidRecord
	}
	return nil
}

type cursor struct {
	generation     string
	revision, size int
	leaf           *string
	state          pathState
}

// Accessed only inside storage.Write. An external append or replacement forces a replay.
var cursors = make(map[string]cursor)

func (doc *document) selectPath(leaf string) (pathState, error) {
	var state pathState
	doc.path = doc.path[:0]
	for leaf != "" {
		if len(doc.path) >= 4096 || doc.entries[leaf] == nil {
			return state, invalidRecord
		}
		doc.path = append(doc.path, leaf)
		leaf = doc.entries[leaf].ParentID
	}
	slices.Reverse(doc.path)
	for _, id := range doc.path {
		if err := state.advance(doc.entries[id].Message); err != nil {
			return state, err
		}
	}
	return state, nil
}
