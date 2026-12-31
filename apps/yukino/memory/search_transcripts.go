package memory

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

const (
	searchTranscriptsName = "SearchTranscripts"
	maxMatches            = 20
	excerptContext        = 240
	maxQueryLength        = 512
)

type SearchTranscriptsTool struct {
	cwd     string
	allowed map[string]bool
}

func NewSearchTranscriptsTool(cwd string, ids []string) *SearchTranscriptsTool {
	allowed := make(map[string]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	return &SearchTranscriptsTool{cwd, allowed}
}
func (*SearchTranscriptsTool) Name() string                 { return searchTranscriptsName }
func (*SearchTranscriptsTool) Category() tools.ToolCategory { return tools.CategoryRead }
func (*SearchTranscriptsTool) Description() string {
	return "Find a literal phrase in one of the listed sessions. Returns short excerpts with entry IDs and roles."
}
func (t *SearchTranscriptsTool) Schema() map[string]any {
	return map[string]any{"name": t.Name(), "description": t.Description(), "input_schema": map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"session_id", "query"},
		"properties": map[string]any{"session_id": map[string]any{"type": "string"}, "query": map[string]any{"type": "string", "minLength": 1, "maxLength": maxQueryLength}},
	}}
}
func (t *SearchTranscriptsTool) Execute(ctx context.Context, args map[string]any) tools.ToolResult {
	fail := func(reason string) tools.ToolResult { return tools.ToolResult{Output: reason, IsError: true} }
	id, _ := args["session_id"].(string)
	if !t.allowed[id] {
		return fail("Session is outside the consolidation scope.")
	}
	query, _ := args["query"].(string)
	query = strings.ToLower(strings.TrimSpace(query))
	length := utf8.RuneCountInString(query)
	if len(args) != 2 || length == 0 || length > maxQueryLength {
		return fail("Invalid transcript search query.")
	}
	if ctx.Err() != nil {
		return fail(tools.OperationInterruptedError)
	}
	entries, err := session.LoadSessionEntries(t.cwd, id)
	if err != nil {
		return fail(err.Error())
	}
	matches := make([]map[string]string, 0, maxMatches)
	for _, entry := range entries {
		if ctx.Err() != nil {
			return fail(tools.OperationInterruptedError)
		}
		m := entry.Message
		if m.Role == "system" {
			continue
		}
		match := func(text string) {
			lower := strings.ToLower(text)
			pos := strings.Index(lower, query)
			if pos < 0 {
				return
			}
			start := utf8.RuneCountInString(lower[:pos])
			runes := []rune(text)
			excerpt := string(runes[max(0, start-excerptContext):min(len(runes), start+length+excerptContext)])
			matches = append(matches, map[string]string{"entryId": entry.EntryID, "role": m.Role, "excerpt": excerpt})
		}
		text := m.Content
		if m.ContentBlocks != nil {
			text = m.ToConversation().ContentText()
		}
		match(text)
		for _, result := range m.ToolResults {
			if len(matches) == maxMatches {
				break
			}
			match(result.Content)
		}
		if len(matches) == maxMatches {
			break
		}
	}
	data, err := json.Marshal(matches)
	if err != nil {
		return fail(err.Error())
	}
	return tools.ToolResult{Output: string(data)}
}
