package code_mode

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type value struct {
	StructuredContent map[string]any   `json:"structuredContent,omitempty"`
	Output            string           `json:"output"`
	IsError           bool             `json:"isError"`
	Blocks            []map[string]any `json:"contentBlocks,omitempty"`
}

func (v value) result() tools.ToolResult {
	return tools.ToolResult{Output: v.Output, IsError: v.IsError, ContentBlocks: v.Blocks, StructuredContent: v.StructuredContent}
}

type journal struct{ path, id string }

func (j journal) acquire() (func() error, error) {
	release, err := storage.TryAcquireFileSyncLock(fmt.Sprintf("%s.code-mode-%x", j.path, sha256.Sum256([]byte(j.id))))
	if err == nil && release == nil {
		err = errors.New("Code Mode is already executing in another process")
	}
	return release, err
}

var interrupted = errors.New("Code Mode was interrupted. Calls with unknown outcomes will not be retried.")

func (j journal) write(kind string, fields map[string]any) error {
	if j.path == "" {
		return nil
	}
	fields["kind"] = kind
	return j.batch([]map[string]any{fields})
}

func (j journal) batch(events []map[string]any) error {
	if j.path == "" {
		return nil
	}
	messages := make([]session.Message, len(events))
	for i, fields := range events {
		fields["id"] = j.id
		raw, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		if err := js_vm.ValidateJSON(raw, maxOutput, false); err != nil {
			return err
		}
		messages[i] = session.Message{Role: "system", Type: session.CodeModeRecord, Content: string(raw), Timestamp: session.Now()}
	}
	return session.SaveTranscriptMessage(j.path, messages...)
}

type journalEvent struct {
	ID, Kind string
	Result   *value
	Store    map[string]json.RawMessage
}

func (j journal) read() (map[string]json.RawMessage, *value, error) {
	messages, err := session.LoadTranscript(j.path)
	if err != nil {
		return nil, nil, err
	}
	var store map[string]json.RawMessage
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if m.Type != session.CodeModeRecord || m.Historical {
			continue
		}
		var event journalEvent
		if err := json.Unmarshal([]byte(m.Content), &event); err != nil {
			return nil, nil, err
		}
		if event.ID == j.id {
			if event.Kind != "finished" || event.Result == nil {
				return nil, nil, interrupted
			}
			return nil, event.Result, nil
		}
		if store == nil && event.Kind == "finished" && event.Result != nil && !event.Result.IsError && event.Store != nil {
			store = event.Store
		}
	}
	return store, nil, nil
}

func pendingCalls(msgs []session.Message) ([]string, error) {
	var pending []string
	for i := len(msgs) - 1; i >= 0; i-- {
		m := &msgs[i]
		if m.Type == session.TypeCompactBoundary {
			break
		}
		if len(m.ToolUses) == 0 {
			continue
		}
		for _, use := range m.ToolUses {
			if use.ToolName == Name {
				pending = append(pending, use.ToolUseID)
			}
		}
		if len(pending) == 0 {
			break
		}
		completed := map[string]bool{}
		for _, later := range msgs[i+1:] {
			for _, r := range later.ToolResults {
				completed[r.ToolUseID] = true
			}
			if later.Type == session.CodeModeRecovery {
				var recovered struct{ ID string }
				if err := json.Unmarshal([]byte(later.Content), &recovered); err != nil {
					return nil, err
				}
				completed[recovered.ID] = true
			}
		}
		return slices.DeleteFunc(pending, func(id string) bool { return completed[id] }), nil
	}
	return pending, nil
}

// LoadForResume pairs interrupted CodeMode calls without repeating side effects.
func LoadForResume(cwd, id string, persist bool) ([]session.Message, error) {
	path := session.SessionFilePath(cwd, id)
	msgs, err := session.LoadTranscript(path)
	if err != nil {
		return nil, err
	}
	pending, err := pendingCalls(msgs)
	if err != nil || len(pending) == 0 {
		return msgs, err
	}
	locked := make(map[string]bool, len(pending))
	for _, callID := range pending {
		release, err := (journal{path, callID}).acquire()
		if err != nil {
			return nil, err
		}
		defer release()
		locked[callID] = true
	}
	// A running call may have completed before we acquired its lock.
	msgs, err = session.LoadTranscript(path)
	if err != nil {
		return nil, err
	}
	pending, err = pendingCalls(msgs)
	if err != nil || len(pending) == 0 {
		return msgs, err
	}
	results := make(map[string]*value, len(pending))
	for _, callID := range pending {
		if !locked[callID] {
			return nil, errors.New("Code Mode calls changed while resuming")
		}
	}
	for i := len(msgs) - 1; i >= 0 && len(results) < len(pending); i-- {
		m := &msgs[i]
		if len(m.ToolUses) > 0 || m.Type == session.TypeCompactBoundary {
			break
		}
		if m.Type != session.CodeModeRecord || m.Historical {
			continue
		}
		var event journalEvent
		if err := json.Unmarshal([]byte(m.Content), &event); err != nil {
			return nil, err
		}
		if _, seen := results[event.ID]; seen || !locked[event.ID] {
			continue
		}
		if event.Kind != "finished" {
			event.Result = nil
		}
		results[event.ID] = event.Result
	}
	start := len(msgs)
	for _, callID := range pending {
		result := results[callID]
		if result == nil {
			result = &value{Output: interrupted.Error(), IsError: true}
		}
		raw, err := json.Marshal(map[string]any{"id": callID, "result": result})
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, session.Message{Role: "system", Type: session.CodeModeRecovery, Content: string(raw), Timestamp: session.Now()})
	}
	if persist {
		if err := session.SaveTranscriptMessage(path, msgs[start:]...); err != nil {
			return nil, err
		}
	}
	return msgs, nil
}
