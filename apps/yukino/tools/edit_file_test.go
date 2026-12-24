package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type editFixture struct {
	t     *testing.T
	ctx   context.Context
	path  string
	cache *FileStateCache
}

func newEditFixture(t *testing.T, original string) *editFixture {
	t.Helper()
	dir := t.TempDir()
	cache := NewFileStateCache()
	ctx := WithExecutionContext(t.Context(), ExecutionContext{WorkDir: dir, IsAgentRuntime: true, FileStateCache: cache})
	return &editFixture{t, ctx, fixtureFile(t, dir, "file.txt", original), cache}
}

func (f *editFixture) read(offset, limit int) string {
	f.t.Helper()
	result := (&ReadFileTool{}).Execute(f.ctx, map[string]any{"file_path": f.path, "offset": offset, "limit": limit})
	if result.IsError {
		f.t.Fatal(result.Output)
	}
	return result.Output
}

func (f *editFixture) expect(text string) {
	f.t.Helper()
	data, err := os.ReadFile(f.path)
	if err != nil || string(data) != text {
		f.t.Fatalf("got %.256q (%v), want %.256q", data, err, text)
	}
}

func change(old, newText string) map[string]any {
	return map[string]any{"old_string": old, "new_string": newText}
}
func changeAll(old, newText string) map[string]any {
	e := change(old, newText)
	e["replace_all"] = true
	return e
}
func (f *editFixture) edit(edits ...any) ToolResult {
	return (&EditFileTool{}).Execute(f.ctx, map[string]any{"file_path": f.path, "edits": edits})
}

func TestEditFileBatch(t *testing.T) {
	for _, tc := range []struct {
		name, original, want, notice string
		edits                        []any
	}{
		{"swap", "alpha\nbeta\ngamma", "beta\nalpha\ngamma", "2 replacements", []any{change("beta", "alpha"), change("alpha", "beta")}},
		{"replace and delete", "same one\nsame two\nlast", "changed one\nchanged two\n", "3 replacements", []any{changeAll("same", "changed"), change("last", "")}},
		{"BOM", "\ufeffheader\r\nfirst\r\nsecond\r\nunchanged  \r\n", "\ufeffheader\r\nONE\r\nTWO\r\nTHREE\r\nunchanged  \r\n", "1 replacement", []any{change("first\nsecond", "ONE\nTWO\nTHREE")}},
		{"literal CR", "before\na\rb\nafter\n", "before\nc\rd\nafter\n", "1 replacement", []any{change("a\rb", "c\rd")}},
		{"leading newline", "first\r\nsecond\r\n", "first\r\nTHIRD\r\n", "1 replacement", []any{change("\nsec\rond", "\nTH\rIRD")}},
		{"mixed endings", "\ufeffheader 🐾\n\tfirst\r\n\tsecond\n\tthird\r\nunchanged  \r\nlast\n", "\ufeffheader 🐾\n\tONE\r\n\tTWO\r\nunchanged  \r\nLAST\n", "2 replacements", []any{change("\tfirst\r\n\tsecond\r\n\tthird", "\tONE\r\n\tTWO"), change("last\r\n", "LAST\r\n")}},
		{"all endings", "first\nsecond\nfirst\r\nsecond\nfirst\nsecond", "ONE\nTWO\nONE\r\nTWO\nONE\nTWO", "3 replacements", []any{changeAll("fi\rrst\r\nsec\rond", "O\rNE\r\nT\rWO")}},
		{"metacharacters", "before\n.*+?^${}()|[]\\r\nafter\n", "before\n$& $$ $\x60 $'\nafter\n", "1 replacement", []any{change(".*+?^\r${}()|[]\\r\r\n", "$&\r $$ $\x60 $'\r\n")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newEditFixture(t, tc.original)
			f.read(0, 100)
			res := f.edit(tc.edits...)
			if res.IsError || !strings.Contains(res.Output, tc.notice) {
				t.Fatal(res.Output)
			}
			f.expect(tc.want)
		})
	}
	for _, ending := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("injected CR/%q", ending), func(t *testing.T) {
			join := func(lines ...string) string { return strings.Join(lines, ending) }
			f := newEditFixture(t, join("package proxy_test", "import (", "\t\"github.com/example/bridge\"", ")", "\tif err := upstream.New(p).Check(ctx); err != nil {", "unchanged  ", ""))
			f.read(0, 100)
			res := f.edit(change("\t\"github\r.com\r/example\r/bridge\"", "\t\"github\r.com\r/example\"\n\t\"github\r.com\r/example\r/bridge\""), change("if\r err\r \r:\r=\r upstream\r.New\r(p\r)\r.Check\r(ctx\r)", "if\r err\r \r:\r=\r example\r.Check\r(ctx\r,\r upstream\r.New\r(p\r)\r)"))
			if res.IsError || !strings.Contains(res.Output, "2 replacements") {
				t.Fatal(res.Output)
			}
			f.expect(join("package proxy_test", "import (", "\t\"github.com/example\"", "\t\"github.com/example/bridge\"", ")", "\tif err := example.Check(ctx, upstream.New(p)); err != nil {", "unchanged  ", ""))
		})
		for _, snippet := range []string{"\n", "\r\n"} {
			t.Run(fmt.Sprintf("file %q edit %q", ending, snippet), func(t *testing.T) {
				f := newEditFixture(t, "header"+ending+"first"+ending+"second"+ending+"unchanged  "+ending)
				f.read(0, 100)
				res := f.edit(change("first"+snippet+"second", "ONE"+snippet+"TWO"+snippet+"THREE"))
				if res.IsError {
					t.Fatal(res.Output)
				}
				f.expect("header" + ending + "ONE" + ending + "TWO" + ending + "THREE" + ending + "unchanged  " + ending)
			})
		}
	}
}

func TestEditFileRejectsEntireBatch(t *testing.T) {
	for _, invalid := range []map[string]any{change("missing", "value"), change("new", "other"), change("alpha", "duplicate"), change("alpha\nbeta", "overlap"), {"old_string": "beta"}} {
		t.Run(fmt.Sprint(invalid), func(t *testing.T) {
			f := newEditFixture(t, "alpha\nbeta")
			f.read(0, 100)
			if res := f.edit(change("alpha", "new"), invalid); !res.IsError {
				t.Fatal(res)
			}
			f.expect("alpha\nbeta")
		})
	}
	for _, tc := range []struct {
		name, original, reason string
		edits                  []any
	}{
		{"ambiguous", "same one\nsame two\nlast", "occurs more than once", []any{change("same", "changed")}},
		{"mixed ambiguity", "first\nsecond\nfirst\r\nsecond\nfirst\nsecond", "occurs more than once", []any{change("fi\rrst\r\nsec\rond", "O\rNE\r\nT\rWO")}},
		{"overlap", "first\r\nsecond\nthird\r\n", "overlaps another edit", []any{change("first\nsecond", "ONE"), change("sec\rond\r\nthi\rrd", "TWO")}},
		{"double break", "first\r\nsecond\r\n", "not found in file", []any{change("first\n\nsecond", "changed")}},
		{"encoding only", "first\r\nsecond\r\n", "would not change", []any{change("fi\rrst\r\nsec\rond", "first\nsecond")}},
		{"missing", "alpha", "at least one", nil},
		{"empty", "alpha", "at least one", []any{}},
		{"empty match", "alpha", "old_string", []any{change("", "x")}},
		{"unchanged", "alpha", "would not change", []any{change("alpha", "alpha")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newEditFixture(t, tc.original)
			f.read(0, 100)
			res := f.edit(tc.edits...)
			if !res.IsError || !strings.Contains(res.Output, tc.reason) {
				t.Fatal(res.Output)
			}
			f.expect(tc.original)
		})
	}
}

func TestEditFileDiffRegions(t *testing.T) {
	var b strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&b, "line-%d\n", i)
	}
	f := newEditFixture(t, b.String())
	f.read(0, 1000)
	res := f.edit(change("line-10\n", "new-10\ninserted\n"), change("line-900\n", "new-900\n"))
	if res.IsError || !strings.Contains(res.Output, "3 additions and 2 removals") || !strings.Contains(res.Output, "+  902  new-900") || strings.Contains(res.Output, "line-500") || strings.Contains(res.Output, "truncated") {
		t.Fatal(res.Output)
	}
}

const mailbox = "model MailboxCode {\n  id         String   @id\n  attempts   Int      @default(0)\n  createdAt  DateTime @default(now())\n}\n\n"

func TestEditFileDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, original, old string
		want                []string
	}{
		{"carriage return", "first\nsecond\n", "\r", nil},
		{"carriage returns", "first\nsecond\n", "\r\r", nil},
		{"wrong", "first\nsecond\n", "wrong\r\rtext", nil},
		{"alignment", "header\n" + mailbox, strings.ReplaceAll(strings.ReplaceAll(mailbox, "Int      ", "Int       "), "DateTime ", "DateTime  "), []string{"edits[1]", "horizontal whitespace", "file line 4, column 23", "old_string line 3, column 23", "U+0020", "U+0040", "\\u0020"}},
		{"case", "intro\n相同的第一行\n下一行 (Bash) DANGEROUS_PATTERNS\ntail\n", "相同的第一行\n下一行 (bash) DANGEROUS_PATTERNS", []string{"file line 3, column 6", "old_string line 2, column 6", "U+0062", "U+0042"}},
		{"ambiguous", "a  b\na\tb\na   b\na    b\n", "a b", []string{"file line 1, column 1; file line 2, column 1; file line 3, column 1"}},
		{"columns", "header   value\nprefix    a  b\n", "a b", []string{"file line 2, column 11", "file line 2, column 13"}},
		{"long", "header\n" + strings.Repeat(" ", 100000) + "end", " missing", nil},
		{"NBSP", "header\r\na\u00a0b\r\nc\td\r\n", "a b\nc d", []string{"horizontal whitespace", "file line 2, column 2", "U+00A0"}},
		{"code points", "header\na🐱\n", "a🐶", []string{"file line 2, column 2", "U+1F436", "U+1F431"}},
		{"prefix", "tail\n", "xyz", []string{"No matching prefix"}},
		{"end", "tail\n", "tail\nmissing", []string{"end of text"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newEditFixture(t, tc.original)
			f.read(0, 1)
			edits := []any{changeAll(tc.old, "changed")}
			if tc.name == "alignment" {
				edits = []any{change("header", "changed"), change(tc.old, "")}
			}
			res := f.edit(edits...)
			if !res.IsError || !strings.Contains(res.Output, "not found in file") || tc.name == "ambiguous" && strings.Contains(res.Output, "file line 4") {
				t.Fatal(res.Output)
			}
			for _, part := range tc.want {
				if !strings.Contains(res.Output, part) {
					t.Errorf("missing %q in %q", part, res.Output)
				}
			}
			f.expect(tc.original)
		})
	}
}

func TestEditFilePartialReads(t *testing.T) {
	header := strings.Repeat("// header\n", 14)
	block := mailbox + strings.Repeat("// aligned field  Int      @default(0)\n", 63)
	footer := "model Repository {\n  id String @id\n}\n"
	f := newEditFixture(t, header+block+footer)
	var numbered []string
	for i, line := range strings.Split(strings.TrimSuffix(block, "\n"), "\n") {
		numbered = append(numbered, fmt.Sprintf("%d\t%s", 15+i, line))
	}
	want := strings.Join(numbered, "\n")
	if !strings.Contains(f.read(0, 100), want) || f.read(14, 69) != want+"\n[4 more lines in file. Use offset=83 to continue.]" {
		t.Fatal("misaligned numbered block")
	}
	if res := f.edit(change(block, "")); res.IsError {
		t.Fatal(res.Output)
	}
	f.expect(header + footer)
	for _, escaped := range []bool{false, true} {
		t.Run(fmt.Sprintf("escaped=%t", escaped), func(t *testing.T) {
			const list = "1. 显式规则 (deny / ask)\n2. 应用权限模式"
			const suffix = "\n\n## Permission modes\n"
			f := newEditFixture(t, header+list+suffix)
			f.read(0, 100)
			f.read(10, 30)
			updated := list + "\n3. 添加新的权限模式"
			raw, err := json.Marshal(map[string]any{"file_path": f.path, "edits": []any{change(list, updated), change("## Permission modes", "## Permission modes explained")}})
			if err != nil {
				t.Fatal(err)
			}
			if escaped {
				var b strings.Builder
				for _, r := range string(raw) {
					if r >= 128 && r <= 0xffff {
						fmt.Fprintf(&b, "\\u%04x", r)
					} else {
						b.WriteRune(r)
					}
				}
				raw = []byte(b.String())
			}
			var args map[string]any
			if err := json.Unmarshal(raw, &args); err != nil {
				t.Fatal(err)
			}
			if res := (&EditFileTool{}).Execute(f.ctx, args); res.IsError {
				t.Fatal(res.Output)
			}
			f.expect(header + updated + "\n\n## Permission modes explained\n")
		})
	}
}

func TestFileStateGate(t *testing.T) {
	for _, tool := range []Tool{&WriteFileTool{}, &EditFileTool{}} {
		for _, stale := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/stale=%t", tool.Name(), stale), func(t *testing.T) {
				f := newEditFixture(t, "hello world")
				original, reason := "hello world", FileNotReadError
				if stale {
					f.read(0, 100)
					original, reason = "hello from editor", FileModifiedError
					fixtureFile(t, filepath.Dir(f.path), "file.txt", original)
					now := time.Now().Add(10 * time.Second)
					if err := os.Chtimes(f.path, now, now); err != nil {
						t.Fatal(err)
					}
				}
				args := map[string]any{"file_path": f.path, "content": "updated"}
				if tool.Name() == "EditFile" {
					args = map[string]any{"file_path": f.path, "edits": []any{change("hello", "goodbye")}}
				}
				if res := tool.Execute(f.ctx, args); !res.IsError || res.Output != reason {
					t.Fatal(res)
				}
				f.expect(original)
				if f.cache.Has(f.path) != stale {
					t.Fatal("blocked write updated cache")
				}
				f.read(0, 1)
				if tool.Name() == "EditFile" {
					if res := f.edit(change("missing", "other")); !res.IsError || !strings.Contains(res.Output, "not found") {
						t.Fatal(res)
					}
					f.expect(original)
				}
				if res := tool.Execute(f.ctx, args); res.IsError {
					t.Fatal(res)
				}
				if ok, msg := f.cache.Check(f.path); !ok {
					t.Fatal(msg)
				}
				if tool.Name() == "EditFile" {
					f.expect(strings.Replace(original, "hello", "goodbye", 1))
					if res := f.edit(change("goodbye", "hi")); res.IsError {
						t.Fatal(res)
					}
					f.expect(strings.Replace(original, "hello", "hi", 1))
				} else {
					f.expect("updated")
				}
			})
		}
	}
}

func TestQueuedWriteCancellation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "queued.txt")
	synctest.Test(t, func(t *testing.T) {
		cache := NewFileStateCache()
		ctx, cancel := context.WithCancel(WithExecutionContext(t.Context(), ExecutionContext{WorkDir: dir, FileStateCache: cache, IsAgentRuntime: true}))
		defer cancel()
		release, err := fileMutations.acquire(ctx, normalizePath(path))
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		result := make(chan ToolResult, 1)
		go func() { result <- (&WriteFileTool{}).Execute(ctx, map[string]any{"file_path": path, "content": "bad"}) }()
		synctest.Wait()
		cancel()
		if res := <-result; !res.IsError || res.Output != OperationInterruptedError {
			t.Fatal(res)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) || cache.Has(path) {
			t.Fatal("cancelled write leaked file state")
		}
	})
}

func BenchmarkFileEdits(b *testing.B) {
	for name, ending := range map[string]string{"lf": "\n", "crlf": "\r\n"} {
		b.Run(name, func(b *testing.B) {
			content := strings.Repeat("line of text 你好"+ending, 50000) + "before" + ending + "after" + ending
			edits := []fileEdit{{old: "before\nafter", replacement: "updated\ntext"}}
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := applyFileEdits(content, edits); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
