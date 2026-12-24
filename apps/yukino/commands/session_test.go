package commands

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func TestSessionOrganization(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "session-metadata"
	registry := CreateDefaultRegistry()
	run := func(name, args string) string {
		t.Helper()
		cmd := registry.Find(name)
		if cmd == nil {
			t.Fatal(name)
		}
		return cmd.Handler(&Context{Cwd: cwd, SessionID: id, Args: args})
	}
	run("name", "跨平台测试")
	run("tags", "Résumé, re\u0301sume\u0301, Go")
	if got := run("tags", ""); got != "Session tags: Résumé, Go" {
		t.Fatal(got)
	}
	if err := session.SaveMessage(cwd, id, session.Message{Role: "user", Content: "one", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	path := session.SessionFilePath(cwd, id)
	leaf, err := session.ActiveLeaf(path)
	if err != nil {
		t.Fatal(err)
	}
	run("archive", "")
	list := session.ListSessions(cwd)
	if len(list) != 1 || !list[0].Archived || list[0].Name != "跨平台测试" {
		t.Fatal(list)
	}
	list[0].Tags[0] = "mutated"

	for query, want := range map[string]int{"": 0, "--archived tag:go name:平台": 1, "--archived tag:résumé": 1, "--archived name:wrong": 0} {
		cmd, err := session.ParseResumeCommand(query)
		if err != nil {
			t.Fatal(err)
		}
		opts := session.SessionFilterOptions{Cwd: cwd, Query: cmd.Query, IncludeArchived: cmd.IncludeArchived, AllProjects: cmd.AllProjects}
		got, err := session.FilterProjectSessions(session.PickerSessions(opts), opts)
		if err != nil || len(got) != want {
			t.Fatal(query, got, err)
		}
	}
	run("unarchive", "")
	run("tags", "clear")
	meta, err := session.ReadMetadata(cwd, id)
	if err != nil || meta.Archived || len(meta.Tags) != 0 || meta.Name != "跨平台测试" {
		t.Fatal(meta, err)
	}
	if got, err := session.ActiveLeaf(path); err != nil || got != leaf {
		t.Fatal(got, err)
	}
	if got := run("name", strings.Repeat("🐈", 129)); !strings.Contains(got, "invalid") {
		t.Fatal(got)
	}
	for _, project := range []string{cwd, t.TempDir()} {
		input, _ := json.Marshal(map[string]string{"id": id, "cwd": project})
		got, err := session.ResumeTarget(cwd, string(input))
		if (project == cwd) != (got == id && err == nil) {
			t.Fatal(project, got, err)
		}
	}
}
