package remote

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceFiles(t *testing.T) {
	root := t.TempDir()
	file := workspaceRequest{Op: "save", Path: "note.md", Content: "snow 雪\r\n"}
	saved := file.run(root)
	if saved["op"] != "save" || file.run(root)["message"] != workspaceConflict {
		t.Fatal(saved)
	}
	listed := workspaceRequest{Op: "list"}.run(root)
	if listed["op"] != "list" || listed["entries"].([]map[string]any)[0]["name"] != "note.md" {
		t.Fatal(listed)
	}
	read := workspaceRequest{Op: "read", Path: file.Path}.run(root)
	if read["content"] != file.Content || read["version"] != saved["version"] {
		t.Fatal(read)
	}
	file.Version = read["version"].(string)
	file.Content = ""
	if file.run(root)["op"] != "save" || file.run(root)["message"] != workspaceConflict {
		t.Fatal("expected stale revision rejection")
	}
	if data, err := os.ReadFile(filepath.Join(root, file.Path)); err != nil || len(data) != 0 {
		t.Fatal(err)
	}
	for _, name := range []string{"../escape", "/root", "a//b", "a/./b", "C:/temp", "a\\b"} {
		if (workspaceRequest{Op: "save", Path: name}).run(root)["op"] != "error" {
			t.Fatal(name)
		}
	}
	for _, content := range []string{"\x00", strings.Repeat("a", workspaceLimit+1)} {
		if (workspaceRequest{Op: "save", Path: "bad", Content: content}).run(root)["message"] != workspaceTextOnly {
			t.Fatal("unsafe content accepted")
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err == nil {
		if (workspaceRequest{Op: "save", Path: "link/out"}).run(root)["op"] != "error" {
			t.Fatal("followed directory symlink")
		}
	}
}

func TestWorkspaceProtocol(t *testing.T) {
	for raw, valid := range map[string]bool{
		`{"op":"read","path":"x","requestId":"1"}`:                           true,
		`{"op":"save","path":"x","requestId":"1","content":"","version":""}`: true,
		`{"op":"save","path":"x","requestId":"1","content":""}`:              false,
		`{"op":"read","path":"x","requestId":"1","version":""}`:              false,
		`{"op":"delete","path":"x","requestId":"1"}`:                         false,
	} {
		if _, ok := parseClientMessage([]byte(`{"type":"workspace_request","data":` + raw + "}")); ok != valid {
			t.Error(raw)
		}
	}
}

func BenchmarkWorkspaceRead(b *testing.B) {
	root := b.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(strings.Repeat("package main\n", 1000)), 0600); err != nil {
		b.Fatal(err)
	}
	req := workspaceRequest{Op: "read", Path: "main.go"}
	for b.Loop() {
		if req.run(root)["op"] != "read" {
			b.Fatal("read failed")
		}
	}
}
