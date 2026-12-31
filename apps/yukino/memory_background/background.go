package memory_background

import (
	"context"
	"reflect"
	"strings"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory_consolidation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory_extractor"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type Callbacks struct {
	OnSaved      func(names []string)
	AppendSystem func(message string)
}

type Tasks struct {
	extractor    *memory_extractor.Extractor
	consolidator *memory_consolidation.Consolidator
	callbacks    Callbacks

	mu         sync.Mutex
	cursor     *conversation.Message
	pending    []conversation.Message
	completion chan struct{}
	disposed   bool
}

func New(client llm.Client, cwd string, callbacks Callbacks) *Tasks {
	tasks := &Tasks{callbacks: callbacks}
	tasks.extractor = memory_extractor.New(client, cwd)
	tasks.consolidator = memory_consolidation.New(client, cwd, memory_consolidation.Options{
		AppendSystem: func(message string) {
			tasks.mu.Lock()
			disposed := tasks.disposed
			tasks.mu.Unlock()
			if !disposed && callbacks.AppendSystem != nil {
				callbacks.AppendSystem(message)
			}
		},
	})
	return tasks
}

// Run queues the conversation's latest messages and starts the drain when it
// is not already running, then checks the consolidation gates.
func (t *Tasks) Run(conversationManager *conversation.Manager) {
	t.mu.Lock()
	if t.disposed {
		t.mu.Unlock()
		return
	}
	t.pending = conversationManager.GetMessages()
	start := t.completion == nil
	if start {
		t.completion = make(chan struct{})
	}
	done := t.completion
	t.mu.Unlock()

	if start {
		go t.startDrain(done)
	}
	t.consolidator.MaybeRun(context.Background())
}

func (t *Tasks) startDrain(done chan struct{}) {
	defer close(done)
	for {
		t.mu.Lock()
		if t.disposed || len(t.pending) == 0 {
			t.pending = nil
			t.completion = nil
			t.mu.Unlock()
			return
		}
		messages := t.pending
		t.pending = nil
		cursor := t.cursor
		t.mu.Unlock()

		start := 0
		if cursor != nil {
			for i := len(messages) - 1; i >= 0; i-- {
				if reflect.DeepEqual(messages[i], *cursor) {
					start = i + 1
					break
				}
			}
		}
		if len(messages)-start < memory.MinExtractMessages {
			continue
		}
		windowStart := start
		if len(messages)-memory.ExtractSummaryWindow > windowStart {
			windowStart = len(messages) - memory.ExtractSummaryWindow
		}
		var lines []string
		for _, message := range messages[windowStart:] {
			line := "[" + message.Role + "]: " + utils.ContentToText(contentOf(message))
			if len(line) > memory.MinSummaryLineChars {
				lines = append(lines, line)
			}
		}
		summary := strings.Join(lines, "\n")
		saved := t.extractor.Extract(context.Background(), summary)
		t.mu.Lock()
		if t.disposed {
			t.completion = nil
			t.mu.Unlock()
			return
		}
		last := messages[len(messages)-1]
		t.cursor = &last
		t.mu.Unlock()
		if len(saved) > 0 && t.callbacks.OnSaved != nil {
			t.callbacks.OnSaved(saved)
		}
	}
}

func contentOf(message conversation.Message) any {
	if len(message.ContentBlocks) > 0 {
		return message.ContentBlocks
	}
	return message.Content
}

// Dispose stops in-flight work and awaits its settlement.
func (t *Tasks) Dispose() {
	t.mu.Lock()
	t.disposed = true
	t.pending = nil
	completion := t.completion
	t.mu.Unlock()
	t.extractor.Dispose()
	t.consolidator.Dispose()
	if completion != nil {
		<-completion
	}
}
