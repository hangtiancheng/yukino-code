package memory_consolidation

import (
	"context"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type counter struct{ calls atomic.Int32 }

func (*counter) SetSystemPrompt(string) {}
func (c *counter) Stream(context.Context, *conversation.Manager, []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	c.calls.Add(1)
	events := make(chan llm.StreamEvent, 1)
	events <- llm.StreamEnd{StopReason: "end_turn"}
	close(events)
	failures := make(chan error)
	close(failures)
	return events, failures
}
func TestConsolidationRearmsAndThrottles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	path := memory.GetAutoMemPath(cwd)
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	client := &counter{}
	c := New(client, cwd, Options{MinSessions: 1})
	defer c.Dispose()
	for round := 1; round <= 2; round++ {
		if round == 2 {
			if readLastConsolidatedAt(path) == 0 {
				t.Fatal("missing success timestamp")
			}
			if err := os.Remove(path + string(os.PathSeparator) + memory.LockFile); err != nil {
				t.Fatal(err)
			}
		}
		if err := session.SaveMessage(cwd, session.NewID(), session.Message{Role: "user", Content: "hello"}); err != nil {
			t.Fatal(err)
		}
		c.mu.Lock()
		c.lastScanAt = 0
		c.mu.Unlock()
		var wg sync.WaitGroup
		for range 12 {
			wg.Go(func() { c.MaybeRun(t.Context()) })
		}
		wg.Wait()
		c.mu.Lock()
		done := c.completion
		c.mu.Unlock()
		if done != nil {
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("timeout")
			}
		}
		if int(client.calls.Load()) != round {
			t.Fatalf("round %d, got %d calls", round, client.calls.Load())
		}
	}
}
