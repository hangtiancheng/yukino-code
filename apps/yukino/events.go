package yukino

import (
	"maps"
	"slices"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type subscription struct{ listen func(any) }

func (s *AgentSession) Subscribe(listener func(any)) func() {
	sub := &subscription{listener}
	s.listenersMu.Lock()
	s.listeners = append(slices.Clip(s.listeners), sub)
	s.listenersMu.Unlock()
	return sync.OnceFunc(func() {
		s.listenersMu.Lock()
		defer s.listenersMu.Unlock()
		if i := slices.Index(s.listeners, sub); i >= 0 {
			s.listeners = slices.Delete(slices.Clone(s.listeners), i, i+1)
		}
	})
}

func (sub *subscription) notify(event, payload map[string]any) {
	// An observer must never affect the execution or another observer.
	defer func() { recover() }()
	data := maps.Clone(payload)
	for key, value := range data {
		var err error
		switch v := value.(type) {
		case []conversation.Message:
			data[key], err = conversation.CloneMessages(v)
		case map[string]int:
			data[key] = maps.Clone(v)
		case map[string]any:
			data[key], err = utils.CloneJSON(v)
		case []map[string]any:
			data[key], err = utils.CloneJSON(v)
		case []any, *conversation.ToolArtifact, *session.CompactBoundary, *tools.McpAppResult:
			data[key], err = utils.CloneJSON(v)
		}
		if err != nil {
			return
		}
	}
	snapshot := maps.Clone(event)
	snapshot["payload"] = data
	sub.listen(snapshot)
}

func (s *AgentSession) publish(eventType string, payload map[string]any) {
	sequence := s.sequence.Add(1)
	s.listenersMu.Lock()
	listeners := s.listeners
	s.listenersMu.Unlock()
	if len(listeners) == 0 {
		return
	}
	source := "agent"
	switch eventType {
	case "run_started", "run_settled", "session_changed", "queue_changed", "disposed":
		source = "session"
	case "task_changed":
		source = "task"
	}
	s.mu.Lock()
	sessionID, runID := s.sessionID, s.runID
	s.mu.Unlock()
	event := map[string]any{"sequence": sequence, "sessionId": sessionID, "type": eventType, "source": source}
	if runID != "" {
		event["runId"] = runID
	}
	for _, sub := range listeners {
		sub.notify(event, payload)
	}
}

func (s *AgentSession) publishTasks(tasks []tools.BackgroundTask) {
	if s.IsDisposed() {
		return
	}
	entries := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		item := map[string]any{"id": task.ID, "name": task.Name, "status": task.Status, "output": task.Output}
		if task.Kind != "" {
			item["kind"] = task.Kind
		}
		entries = append(entries, item)
	}
	s.publish("task_changed", map[string]any{"tasks": entries})
}
