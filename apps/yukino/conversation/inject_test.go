package conversation

import (
	"strings"
	"testing"
)

func TestInjectLongTermMemoryCarriesSkills(t *testing.T) {
	m := NewManager()
	m.AddUserMessage("hello")
	m.InjectLongTermMemory("my instructions", "my memories", "- /pdf: fill forms")

	msgs := m.GetMessages()
	if len(msgs) != 2 {
		t.Fatalf("want 2 messages, got %d", len(msgs))
	}
	first := msgs[0]
	if first.Role != "user" {
		t.Errorf("injected message role = %q, want user", first.Role)
	}
	for _, want := range []string{"my instructions", "my memories", "- /pdf: fill forms"} {
		if !strings.Contains(first.Content, want) {
			t.Errorf("injected message missing %q:\n%s", want, first.Content)
		}
	}
	if !strings.HasPrefix(first.Content, "<system-reminder>") {
		t.Errorf("injected message should be wrapped in system-reminder, got:\n%s", first.Content)
	}
	if msgs[1].Content != "hello" {
		t.Errorf("original message should follow, got %q", msgs[1].Content)
	}
}

func TestInjectLongTermMemoryOnlyOnce(t *testing.T) {
	m := NewManager()
	m.InjectLongTermMemory("a", "b", "c")
	m.InjectLongTermMemory("a", "b", "c")

	if got := len(m.GetMessages()); got != 1 {
		t.Errorf("want 1 injected message, got %d", got)
	}
}

func TestInjectLongTermMemorySkipsWhenEmpty(t *testing.T) {
	m := NewManager()
	m.InjectLongTermMemory("", "", "")

	if got := len(m.GetMessages()); got != 0 {
		t.Errorf("want no message, got %d", got)
	}
}

func TestInjectLongTermMemorySkillsOnly(t *testing.T) {
	m := NewManager()
	m.InjectLongTermMemory("", "", "- /review: review code")

	msgs := m.GetMessages()
	if len(msgs) != 1 {
		t.Fatalf("want 1 message, got %d", len(msgs))
	}
	if !strings.Contains(msgs[0].Content, "- /review: review code") {
		t.Errorf("skill section missing:\n%s", msgs[0].Content)
	}
}

func TestSessionSnapshotTracksInjectedPrefix(t *testing.T) {
	m := NewManager()
	m.AddSystemReminder("keep me")
	original := m.GetMessages()
	m.InjectLongTermMemory("instructions", "", "")
	fork := m.Fork()
	check := func(conv *Manager, want ...string) {
		t.Helper()
		msgs, err := conv.SessionSnapshot()
		if err != nil || len(msgs) != len(want) {
			t.Fatal(msgs, err)
		}
		for i, content := range want {
			if msgs[i].Content != content {
				t.Fatal(msgs)
			}
		}
	}
	check(fork, original[0].Content)
	fork.ReplaceWithCompacted("summary", original, nil)
	fork.InjectLongTermMemory("", "", "skills")
	check(fork, "summary", original[0].Content)
	fork.TruncateTo(0)
	fork.AddUserMessage("fresh")
	check(fork, "fresh")
	m.Reset()
	check(m)
}
