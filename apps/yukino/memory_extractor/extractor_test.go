package memory_extractor

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"testing"
)

func TestParseTextMemoryBlocks(t *testing.T) {
	text := `MEMORY_NAME: first-topic
MEMORY_TYPE: feedback
MEMORY_DESC: prefer terse replies
MEMORY_BODY: Keep answers short.
Second body line.

---
MEMORY_NAME: second-topic
MEMORY_DESC: project context
MEMORY_BODY: Ship on Friday.
`
	memories := parseTextMemoryBlocks(text)
	if len(memories) != 2 {
		t.Fatalf("got %d memories, want 2", len(memories))
	}
	first := memories[0]
	if first.Name != "first-topic" || first.Type != "feedback" || first.Description != "prefer terse replies" {
		t.Fatalf("first = %+v", first)
	}
	if first.Body != "Keep answers short.\nSecond body line." {
		t.Fatalf("first body = %q", first.Body)
	}
	second := memories[1]
	if second.Name != "second-topic" || second.Type != "reference" || second.Body != "Ship on Friday." {
		t.Fatalf("second = %+v", second)
	}
}

func TestParseTextMemoryBlocksSentinelAndInvalid(t *testing.T) {
	if got := parseTextMemoryBlocks("NONE"); len(got) != 0 {
		t.Fatalf("NONE should produce nothing, got %+v", got)
	}
	if got := parseTextMemoryBlocks("MEMORY_NAME: bad name!\nMEMORY_BODY: x"); len(got) != 0 {
		t.Fatalf("invalid name should be rejected, got %+v", got)
	}
	if got := parseTextMemoryBlocks("MEMORY_NAME: ok\nMEMORY_BODY: "); len(got) != 0 {
		t.Fatalf("empty body should be rejected, got %+v", got)
	}
}

func TestFormatMemoryFile(t *testing.T) {
	got := formatMemoryFile(ParsedTextMemory{Name: "n", Type: "user", Description: `has "quotes"`, Body: "body"})
	want := "---\nname: \"n\"\ndescription: \"has \\\"quotes\\\"\"\ntype: \"user\"\n---\n\nbody\n"
	if got != want {
		t.Fatalf("formatMemoryFile = %q, want %q", got, want)
	}
	if !strings.HasPrefix(got, "---\n") {
		t.Fatal("missing frontmatter")
	}
}

type extractionClient struct {
	prompts chan string
	resume  chan struct{}
}

func (*extractionClient) SetSystemPrompt(string) {}
func (c *extractionClient) Stream(ctx context.Context, conv *conversation.Manager, _ []map[string]any) (<-chan llm.StreamEvent, <-chan error) {
	c.prompts <- conv.GetMessages()[0].Content
	events := make(chan llm.StreamEvent, 2)
	failures := make(chan error)
	go func() {
		defer close(events)
		defer close(failures)
		select {
		case <-ctx.Done():
			return
		case <-c.resume:
			events <- llm.TextDelta{Text: "MEMORY_NAME: preferences\nMEMORY_TYPE: feedback\nMEMORY_DESC: preferred language\nMEMORY_BODY: use Go"}
			events <- llm.StreamEnd{StopReason: "end_turn"}
		}
	}()
	return events, failures
}

func TestExtractCoalescesPendingAndPreservesExistingFiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	client := &extractionClient{prompts: make(chan string, 3), resume: make(chan struct{})}
	e := New(client, t.TempDir())
	defer e.Dispose()
	done := make(chan []string, 1)
	go func() { done <- e.Extract(t.Context(), "first summary") }()
	if prompt := <-client.prompts; !strings.Contains(prompt, "first summary") {
		t.Fatal(prompt)
	}
	e.Extract(t.Context(), "superseded")
	e.Extract(t.Context(), "newest summary")
	close(client.resume)
	names := <-done
	if len(names) != 1 || names[0] != "preferences" {
		t.Fatal(names)
	}
	if len(client.prompts) != 1 {
		t.Fatal("expected one pending extraction")
	}
	if prompt := <-client.prompts; !strings.Contains(prompt, "newest summary") || strings.Contains(prompt, "superseded") {
		t.Fatal(prompt)
	}
	if files := e.persistTextMemories("MEMORY_NAME: preferences\nMEMORY_TYPE: feedback\nMEMORY_BODY: overwritten"); len(files) != 0 {
		t.Fatal(files)
	}
	data, err := os.ReadFile(filepath.Join(e.dirForMemoryType("feedback"), "preferences.md"))
	if err != nil || !strings.Contains(string(data), "use Go") {
		t.Fatal(string(data), err)
	}
	e.Dispose()
	if got := e.Extract(t.Context(), "after disposal"); got != nil {
		t.Fatal(got)
	}
}
