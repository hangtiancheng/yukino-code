package session

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/rivo/uniseg"
)

func graphemeCount(s string) int {
	n := 0
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		n++
	}
	return n
}

func utf16Units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func TestSuggestedNameGraphemeCap(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "name-cap"
	long := strings.Repeat("🐈", 100)
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: long, Timestamp: 1, UserInput: &conversation.UserInput{ID: "33333333-3333-4333-8333-333333333333", Timestamp: 1}}); err != nil {
		t.Fatal(err)
	}
	doc, err := loadFullDocument(SessionFilePath(cwd, id))
	if err != nil || doc == nil {
		t.Fatal(doc, err)
	}
	name := suggestedName(doc)
	if name == "" || name == long {
		t.Fatalf("name not truncated: %q", name)
	}
	if graphemeCount(name) > 64 || utf16Units(name) > 256 {
		t.Fatalf("name exceeds caps: graphemes=%d utf16=%d", graphemeCount(name), utf16Units(name))
	}
	if !strings.HasSuffix(name, "…") || !strings.HasPrefix(name, "🐈") {
		t.Fatalf("unexpected ellipsis form: %q", name)
	}
}

func TestSuggestedNameShortAndMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	if err := SaveMessage(cwd, "short", Message{Role: "user", Content: "Fix the login bug", Timestamp: 1, UserInput: &conversation.UserInput{ID: "44444444-4444-4444-8444-444444444444", Timestamp: 1}}); err != nil {
		t.Fatal(err)
	}
	doc, _ := loadFullDocument(SessionFilePath(cwd, "short"))
	if name := suggestedName(doc); name != "Fix the login bug" {
		t.Fatalf("short name altered: %q", name)
	}
	if err := SaveMessage(cwd, "noinput", Message{Role: "user", Content: "no user input", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	doc, _ = loadFullDocument(SessionFilePath(cwd, "noinput"))
	if name := suggestedName(doc); name != "" {
		t.Fatalf("expected no suggestion without user_input, got %q", name)
	}
}

func TestPreviewApplyNameSuggestion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "name-apply"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "Hello world", Timestamp: 1, UserInput: &conversation.UserInput{ID: "55555555-5555-4555-8555-555555555555", Timestamp: 1}}); err != nil {
		t.Fatal(err)
	}
	preview, err := PreviewNameSuggestion(cwd, id)
	if err != nil || preview == nil || preview.Name != "Hello world" {
		t.Fatalf("bad preview: %+v (%v)", preview, err)
	}
	applied, err := ApplyNameSuggestion(cwd, id, *preview)
	if err != nil || !applied {
		t.Fatalf("apply failed: %v (%v)", applied, err)
	}
	metadata, err := ReadMetadata(cwd, id)
	if err != nil || metadata.Name != "Hello world" {
		t.Fatalf("name not persisted: %+v (%v)", metadata, err)
	}
	applied, err = ApplyNameSuggestion(cwd, id, *preview)
	if err != nil || applied {
		t.Fatalf("re-apply should be a no-op conflict: %v (%v)", applied, err)
	}
}

func TestFilterProjectSessionsAllProjects(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwdA := t.TempDir()
	cwdB := t.TempDir()
	if err := SaveMessage(cwdA, "a1", Message{Role: "user", Content: "alpha", Timestamp: 1, UserInput: &conversation.UserInput{ID: "66666666-6666-4666-8666-666666666666", Timestamp: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveMessage(cwdB, "b1", Message{Role: "user", Content: "beta", Timestamp: 2, UserInput: &conversation.UserInput{ID: "77777777-7777-4777-8777-777777777777", Timestamp: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateMetadata(cwdA, "a1", MetadataUpdate{Tags: []string{"go"}}); err != nil {
		t.Fatal(err)
	}
	all := ListAllSessions()
	if len(all) != 2 {
		t.Fatalf("expected two projects listed, got %d", len(all))
	}
	filtered, err := FilterProjectSessions(all, SessionFilterOptions{Cwd: cwdA, AllProjects: true})
	if err != nil || len(filtered) != 2 {
		t.Fatalf("--all should keep both: %d (%v)", len(filtered), err)
	}
	filtered, err = FilterProjectSessions(all, SessionFilterOptions{Cwd: cwdA})
	if err != nil || len(filtered) != 1 || filtered[0].ID != "a1" {
		t.Fatalf("current-project filter wrong: %+v (%v)", filtered, err)
	}
	keyA, _ := storage.ProjectKey(cwdA)
	filtered, err = FilterProjectSessions(all, SessionFilterOptions{Cwd: cwdA, ProjectKey: keyA, AllProjects: true})
	if err != nil || len(filtered) != 1 || filtered[0].ID != "a1" {
		t.Fatalf("projectKey filter wrong: %+v (%v)", filtered, err)
	}
	filtered, err = FilterProjectSessions(all, SessionFilterOptions{Cwd: cwdA, AllProjects: true, Tags: []string{"go"}})
	if err != nil || len(filtered) != 1 || filtered[0].ID != "a1" {
		t.Fatalf("tag filter wrong: %+v (%v)", filtered, err)
	}
	rows, err := SessionPickerRows(all, SessionFilterOptions{Cwd: cwdA, AllProjects: true})
	if err != nil || len(rows) != 2 || rows[0].ID == "" || rows[0].Detail == "" {
		t.Fatalf("picker rows wrong: %+v (%v)", rows, err)
	}
}

func TestParseResumeCommand(t *testing.T) {
	cmd, err := ParseResumeCommand("--all --archived foo bar")
	if err != nil || cmd.Action != "picker" || !cmd.AllProjects || !cmd.IncludeArchived || cmd.Query != "foo bar" {
		t.Fatalf("picker parse wrong: %+v (%v)", cmd, err)
	}
	cmd, err = ParseResumeCommand("some-session")
	if err != nil || cmd.Action != "resume" || cmd.Target.ID != "some-session" {
		t.Fatalf("id parse wrong: %+v (%v)", cmd, err)
	}
	cmd, err = ParseResumeCommand(`{"id":"x","cwd":"/a","destination":"/b","copy":true}`)
	if err != nil || cmd.Action != "resume" || cmd.Target.Destination != "/b" || !cmd.Target.Copy {
		t.Fatalf("json parse wrong: %+v (%v)", cmd, err)
	}
	if _, err := ParseResumeCommand("--bogus"); err == nil {
		t.Fatal("accepted an unsupported flag")
	}
}

func TestResumeTargetCrossProjectCopy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	sourceCwd := t.TempDir()
	currentCwd := t.TempDir()
	id := "resume-cross"
	if err := SaveMessage(sourceCwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"id": id, "cwd": sourceCwd, "destination": currentCwd, "copy": true})
	newID, err := ResumeTarget(currentCwd, string(payload))
	if err != nil || newID == "" || newID == id {
		t.Fatalf("cross-project copy failed: %q (%v)", newID, err)
	}
	messages, err := LoadSession(currentCwd, newID)
	if err != nil || len(messages) != 1 || messages[0].Content != "hello" {
		t.Fatalf("copied session not resumable in current project: %+v (%v)", messages, err)
	}
	if _, err := ResumeTarget(currentCwd, `{"id":"`+id+`","cwd":"`+sourceCwd+`"}`); err == nil {
		t.Fatal("cross-project resume without copy should fail")
	}
}
