package memory_background

import (
	"context"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"sync"
	"testing"
	"time"
)

type blockingClient struct{ started chan struct{} }

func (*blockingClient) SetSystemPrompt(string) {}
func (c *blockingClient) Stream(ctx context.Context, _ *conversation.Manager, _ []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	c.started <- struct{}{}
	events := make(chan llm.StreamEvent)
	failures := make(chan error)
	go func() { <-ctx.Done(); close(events); close(failures) }()
	return events, failures
}
func TestDisposeCancelsSingleExtraction(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	client := &blockingClient{started: make(chan struct{}, 32)}
	tasks := New(client, t.TempDir(), Callbacks{})
	conv := conversation.NewManager()
	conv.AddUserMessage("first user message for memory extraction")
	conv.AddUserMessage("second user message for memory extraction")
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() { tasks.Run(conv) })
	}
	wg.Wait()
	select {
	case <-client.started:
	case <-time.After(10 * time.Second):
		t.Fatal("no extraction")
	}
	tasks.Dispose()
	tasks.Run(conv)
	if len(client.started) != 0 {
		t.Fatal("overlapping extraction")
	}
}
