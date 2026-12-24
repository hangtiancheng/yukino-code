package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyPatchChanges(t *testing.T) {
	dir := t.TempDir()
	cache := NewFileStateCache()
	ctx := WithExecutionContext(t.Context(), ExecutionContext{WorkDir: dir, IsAgentRuntime: true, FileStateCache: cache})
	tool := new(ApplyPatchTool)
	run := func(patch string) ToolResult { return tool.Execute(ctx, map[string]any{"patch": patch}) }
	path := func(name string) string { return filepath.Join(dir, name) }
	read := func(name, want string) {
		t.Helper()
		b, err := os.ReadFile(path(name))
		if err != nil || string(b) != want {
			t.Fatalf("%s=%q %v", name, b, err)
		}
	}
	add := "--- /dev/null\n+++ b/sub/a\n@@ -0,0 +1 @@\n+alpha\n"
	if r := run(add); r.IsError {
		t.Fatal(r.Output)
	}
	read("sub/a", "alpha\n")
	if r := run(add); !r.IsError {
		t.Fatal("overwrote existing file")
	}
	move := "--- a/sub/a\n+++ b/b\n@@ -1 +1 @@\n-alpha\n+beta\n"
	if r := run(move); r.IsError {
		t.Fatal(r.Output)
	}
	read("b", "beta\n")
	if _, err := os.Stat(path("sub/a")); !os.IsNotExist(err) || cache.Has(path("sub/a")) {
		t.Fatal("move source still exists")
	}
	remove := "--- a/b\n+++ /dev/null\n@@ -1 +0,0 @@\n-beta\n"
	if r := run(add + strings.ReplaceAll(remove, "beta", "wrong")); !r.IsError {
		t.Fatal("accepted invalid hunk")
	}
	if _, err := os.Stat(path("sub/a")); !os.IsNotExist(err) {
		t.Fatal("partially committed invalid batch")
	}
	if r := run(remove); r.IsError {
		t.Fatal(r.Output)
	}
	if cache.Has(path("b")) {
		t.Fatal("stale cache")
	}
	if err := os.WriteFile(path("x"), []byte("one\r\ntwo\r\n"), 0755); err != nil {
		t.Fatal(err)
	}
	patch := "--- a/x\n+++ b/x\n@@ -1,2 +1,2 @@\n one\n-two\n+three\n"
	if r := run(patch); !r.IsError {
		t.Fatal("modified unread file")
	}
	cache.Update(path("x"))
	if r := run(patch); r.IsError {
		t.Fatal(r.Output)
	}
	read("x", "one\r\nthree\r\n")
	for _, bad := range []string{"bad", add + add, "--- /dev/null\n+++ /dev/null\n@@ -0,0 +1 @@\n+x\n"} {
		if r := run(bad); !r.IsError {
			t.Fatal(bad)
		}
	}
}

func BenchmarkPatch(b *testing.B) {
	const text = "--- a/test.go\n+++ b/test.go\n@@ -1,2 +1,2 @@\n package test\n-const n = 1\n+const n = 2\n"
	args := map[string]any{"patch": text}
	b.Run("permissionPaths", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			files, err := ParseFilePatches(args)
			if err != nil || len(files) != 1 {
				b.Fatal(files, err)
			}
		}
	})
	b.Run("parseAndApply", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			patch, err := parsePatch(text)
			if err != nil {
				b.Fatal(err)
			}
			result, err := patch[0].apply("package test\nconst n = 1\n")
			if err != nil || result != "package test\nconst n = 2\n" {
				b.Fatal(result, err)
			}
		}
	})
}

func TestPatchFormats(t *testing.T) {
	const marker = "\\ No newline at end of file\n"
	for _, tc := range []struct {
		name, patch, kind, path, move, input, want string
	}{
		{"absolute empty file", "===================================================================\n--- /dev/null\n+++ /tmp/empty file\n", "add", "/tmp/empty file", "", "", ""},
		{"empty delete", "--- sub/file\n+++ /dev/null\n", "delete", "sub/file", "", "", ""},
		{"quoted move", "--- \"a/sub/old name\"\tstamp\n+++ \"b/other/new name\"\tstamp\n@@ -1 +1 @@\n-old\n+new\n", "update", "sub/old name", "other/new name", "old\n", "new\n"},
		{"git rename", "diff --git a/src/a b/src/b\nsimilarity index 100%\nrename from src/a\nrename to src/b\n", "update", "src/a", "src/b", "text", "text"},
		{"git create", "diff --git a/src/a b/src/a\nnew file mode 100644\n--- /dev/null\n+++ b/src/a\n@@ -0,0 +1 @@\n+new\n", "add", "src/a", "", "", "new\n"},
		{"git update", "diff --git a/src/a b/src/a\nindex 1111111..2222222 100644\n--- a/src/a\n+++ b/src/a\n@@ -1 +1 @@\n-old\n+new\n", "update", "src/a", "", "old\n", "new\n"},
		{"missing newline", "Index: src/a\n===\n--- src/a\n+++ src/a\n@@ -1,2 +1,2 @@\n one\n-two\n" + marker + "+three\n" + marker, "update", "src/a", "", "one\r\ntwo", "one\r\nthree"},
		{"insert", "--- x\n+++ x\n@@ -1,0 +2 @@\n+b\n", "update", "x", "", "a\nc\n", "a\nb\nc\n"},
		{"prepend", "--- x\n+++ x\n@@ -0,0 +1 @@\n+a\n", "update", "x", "", "b\n", "a\nb\n"},
		{"remove first", "--- x\n+++ x\n@@ -1 +0,0 @@\n-a\n", "update", "x", "", "a\nb\n", "b\n"},
		{"header in content", "--- x\n+++ x\n@@ -1 +1 @@\n--- hidden\n+++ hidden\n@@ -3 +3 @@\n-c\n+d\n", "update", "x", "", "-- hidden\nb\nc\n", "++ hidden\nb\nd\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, err := parsePatch(tc.patch)
			if err != nil || len(files) != 1 {
				t.Fatalf("files %v, error %v", files, err)
			}
			f := files[0]
			if f.Type != tc.kind || f.Path != tc.path || f.MovePath != tc.move {
				t.Fatalf("%+v", f)
			}
			got, err := f.apply(tc.input)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, want %q, error %v", got, tc.want, err)
			}
		})
	}
}

func TestPatchRejectsUnsupportedChanges(t *testing.T) {
	for _, patch := range []string{
		"--- a/x\n+++ b/x\n",
		"--- /dev/null\n+++ /dev/null\n",
		"--- a/\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n",
		"--- a/x\n+++ b/bad\x00\n@@ -1 +1 @@\n-a\n+b\n",
		"--- x\n+++ x\n@@ -2,3 +2 @@\n-a\n+b\n",
		"diff --git a/x b/x\nold mode 100644\nnew mode 100755\n",
		"diff --git a/x b/x\nnew file mode 100755\n",
		"diff --git a/x b/y\ncopy from x\ncopy to y\n",
		"diff --git a/x b/x\nGIT binary patch\n",
		"diff --git a/x b/x\nBinary files a/x and b/x differ\n",
		"--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n--- /dev/null\n+++ bad\n@@ bad\n",
	} {
		if got, err := parsePatch(patch); err == nil {
			t.Errorf("accepted %q as %v", patch, got)
		}
	}
}
