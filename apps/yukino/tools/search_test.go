package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func fixtureFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSearchTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root := t.TempDir()
	for name, text := range map[string]string{
		"main.js":                   "console.log('entry');\n",
		"src/js/promise.js":         "class PromiseV2 {}\nconst PENDING = 'pending';\n",
		"src/js/curry.js":           "function curry(fn) {}\n",
		"src/md/notes.md":           "function notes() {}\n",
		"node_modules/pkg/index.js": "function hidden() {}\n",
		"unicode.txt":               "中文注释\nemoji 😁 line\n全角数字１２３\nmixed 变量名abc end\nplain ascii only\n",
		"legacy.txt":                "match foo{ here\n",
		"bin.dat":                   "BINARY_NEEDLE\x00\x01\x02binary junk",
	} {
		fixtureFile(t, root, name, text)
	}
	ctx := WithExecutionContext(t.Context(), ExecutionContext{WorkDir: root})
	const (
		curry   = "src/js/curry.js:1:function curry(fn) {}"
		promise = "src/js/promise.js:1:class PromiseV2 {}"
		main    = "main.js:1:console.log('entry');"
		han     = "unicode.txt:1:中文注释"
		mixed   = "unicode.txt:4:mixed 变量名abc end"
	)
	for _, tc := range []struct {
		pattern, include, path string
		want                   []string
	}{
		{"^(function|class|const|async function) ", "src/js/*.js", "", []string{curry, promise, "src/js/promise.js:2:const PENDING = 'pending';"}},
		{"const", "src/js/promise.js", "", []string{"src/js/promise.js:2:const PENDING = 'pending';"}},
		{"function|console", "*.js", "", []string{curry, main}},
		{"function", "*.{js,md}", "", []string{curry, "src/md/notes.md:1:function notes() {}"}},
		{"CLASS PROMISEV2", "*.js", "", []string{promise}},
		{"curry", "", "src/js", []string{curry}},
		{"注释", "*.txt", "", []string{han}},
		{"^\\p{Script=Han}+$", "*.txt", "", []string{han}},
		{"[😀-😜]", "*.txt", "", []string{"unicode.txt:2:emoji 😁 line"}},
		{"^mixed \\w+ end$", "*.txt", "", []string{mixed}},
		{"\\b变量名", "*.txt", "", []string{mixed}},
		{"数字\\d{3}", "*.txt", "", []string{"unicode.txt:3:全角数字１２３"}},
		{"[\\x{4e00}-\\x{9fff}]", "*.txt", "", []string{han, "unicode.txt:3:全角数字１２３", mixed}},
		{"foo\\{", "*.txt", "", []string{"legacy.txt:1:match foo{ here"}},
		{"BINARY_NEEDLE", "", "", []string{"No matches found."}},
	} {
		t.Run("grep/"+tc.pattern, func(t *testing.T) {
			res := (&GrepTool{}).Execute(ctx, map[string]any{"pattern": tc.pattern, "include": tc.include, "path": tc.path})
			lines := strings.Split(filepath.ToSlash(res.Output), "\n")
			slices.Sort(lines)
			slices.Sort(tc.want)
			if res.IsError || !slices.Equal(lines, tc.want) {
				t.Fatal(res.Output)
			}
		})
	}
	for _, pattern := range []string{"\\x{110000}", "(unclosed", "(?=abc)", `(abc)\1`, "foo{", "a{,2}", `\n`, "\n", `\x00`, `\x{a}`} {
		t.Run("syntax/"+pattern, func(t *testing.T) {
			res := (&GrepTool{}).Execute(ctx, map[string]any{"pattern": pattern, "include": "*.absent"})
			if !res.IsError || !strings.Contains(res.Output, "regex parse error") {
				t.Fatal(res.Output)
			}
		})
	}
	for pattern, want := range map[string][]string{
		"src/js/*.js": {"src/js/curry.js", "src/js/promise.js"},
		"**/*.js":     {"main.js", "src/js/curry.js", "src/js/promise.js"},
		"*.{js,md}":   {"main.js", "src/js/curry.js", "src/js/promise.js", "src/md/notes.md"},
		"*.rs":        {"No files matched the pattern."},
	} {
		t.Run("glob/"+pattern, func(t *testing.T) {
			res := (&GlobTool{}).Execute(ctx, map[string]any{"pattern": pattern})
			lines := strings.Split(filepath.ToSlash(res.Output), "\n")
			slices.Sort(lines)
			if res.IsError || !slices.Equal(lines, want) {
				t.Fatal(res.Output)
			}
		})
	}
	for limit, want := range map[GrepTraversalLimits]string{{1, 25}: "search truncated after visiting 1 entries", {100, 1}: "directories deeper than 1 levels were skipped"} {
		t.Run(want, func(t *testing.T) {
			res := (&GrepTool{&limit}).Execute(ctx, map[string]any{"pattern": "curry"})
			if res.IsError || strings.Contains(res.Output, "curry") || !strings.Contains(res.Output, want) {
				t.Fatal(res.Output)
			}
		})
	}
}

func TestGrepCumulativeLimits(t *testing.T) {
	for _, tc := range []struct {
		name, line, notice string
		count              int
	}{
		{"matches", "a", "truncated at 500 matches", 10},
		{"bytes", strings.Repeat("a", 1200), "truncated at 50KB", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for i := range 64 {
				fixtureFile(t, root, fmt.Sprintf("f%02d", i), strings.Repeat(tc.line+"\n", tc.count))
			}
			ctx := WithExecutionContext(t.Context(), ExecutionContext{WorkDir: root})
			res := (&GrepTool{}).Execute(ctx, map[string]any{"pattern": "a"})
			body, notice, ok := strings.Cut(res.Output, "\n\n")
			if res.IsError || !ok || !strings.Contains(notice, tc.notice) || len(body) > MaxSearchOutputBytes {
				t.Fatalf("size %d, notice %q", len(body), notice)
			}
			want := min(MaxSearchResults, (MaxSearchOutputBytes+1)/(len(tc.line)+len("f00:1:\n")))
			if got := strings.Count(body, "\n") + 1; got != want {
				t.Fatalf("got %d, want %d", got, want)
			}
		})
	}
}

func TestGrepFileAdmission(t *testing.T) {
	root := t.TempDir()
	path := fixtureFile(t, root, "links/target.txt", "PRIVATE_NEEDLE")
	fixtureFile(t, root, "allowed.txt", "PUBLIC_NEEDLE")
	alias := filepath.Join(root, "links/alias.txt")
	for name, target := range map[string]string{alias: path, filepath.Join(root, "links/loop"): root} {
		if err := os.Symlink(target, name); err != nil {
			t.Skip(err)
		}
	}
	for _, pattern := range []string{"PRIVATE_NEEDLE", "normal|PRIVATE_NEEDLE"} {
		t.Run(pattern, func(t *testing.T) {
			res := (&GrepTool{}).Execute(WithExecutionContext(t.Context(), ExecutionContext{WorkDir: root}), map[string]any{"pattern": pattern})
			out := filepath.ToSlash(res.Output)
			if res.IsError || !strings.Contains(out, "links/target.txt:1:PRIVATE_NEEDLE") || !strings.Contains(out, "links/alias.txt:1:PRIVATE_NEEDLE") || strings.Contains(out, "loop/") {
				t.Fatal(res.Output)
			}
		})
	}
	denied, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithExecutionContext(t.Context(), ExecutionContext{WorkDir: root, CanReadSearchPath: func(p string) bool { real, err := filepath.EvalSymlinks(p); return err == nil && real != denied }})
	for _, p := range []string{root, path, alias} {
		t.Run(filepath.Base(p), func(t *testing.T) {
			res := (&GrepTool{}).Execute(ctx, map[string]any{"pattern": "NEEDLE", "path": p})
			want := "No matches found."
			if p == root {
				want = "allowed.txt:1:PUBLIC_NEEDLE"
			}
			if res.IsError || res.Output != want {
				t.Fatal(res.Output)
			}
		})
	}
}

func TestSearchLimits(t *testing.T) {
	root := t.TempDir()
	ctx := WithExecutionContext(t.Context(), ExecutionContext{WorkDir: root})
	for _, tc := range []struct{ name, content, pattern, want string }{
		{"utf8", strings.Repeat("needle "+strings.Repeat("汉字🙂", 400)+"\n", 500), "needle", "results truncated at 50KB"},
		{"exact", strings.Repeat("needle\n", 500), "needle", ""},
		{"overflow", strings.Repeat("needle\n", 501), "needle", "truncated at 500 matches"},
		{"stop", strings.Repeat("a\n", 501) + strings.Repeat("a", 32) + "!\n", "(a+)+$", "truncated at 500 matches"},
		{"nested", strings.Repeat("a", 32) + "!\nnormal aaa line\n", "(a+)+$", "No matches found."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := fixtureFile(t, root, "large.txt", tc.content)
			start := time.Now()
			res := (&GrepTool{}).Execute(ctx, map[string]any{"pattern": tc.pattern, "path": file})
			body, _, _ := strings.Cut(res.Output, "\n\n")
			if res.IsError || len(body) > MaxSearchOutputBytes || !strings.Contains(res.Output, tc.want) || time.Since(start) > 8*time.Second {
				t.Fatalf("%.150s", res.Output)
			}
			if tc.name == "exact" && (strings.Count(res.Output, "\n") != 499 || strings.Contains(res.Output, "truncated")) {
				t.Fatal("incorrect cap")
			}
			if tc.name == "utf8" && (!utf8.ValidString(body) || !strings.Contains(body, "large.txt:1:needle") || !strings.Contains(body, "…") || strings.Contains(body, "�") || !strings.Contains(res.Output, "long matching line(s) shortened")) {
				t.Fatal("bad UTF-8 truncation")
			}
		})
	}
	t.Run("long paths", func(t *testing.T) {
		for i := range 300 {
			fixtureFile(t, root, fmt.Sprintf("%s-%d.txt", strings.Repeat("a", 200), i), "")
		}
		res := (&GlobTool{}).Execute(ctx, map[string]any{"pattern": "*.txt"})
		body, _, _ := strings.Cut(res.Output, "\n(")
		if res.IsError || len(body) > MaxSearchOutputBytes || !strings.Contains(res.Output, "Results limited to 50KB") {
			t.Fatal(len(res.Output))
		}
	})
}

func TestSearchCancellation(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "file.txt", strings.Repeat("needle\n", 1000))
	for _, tool := range []Tool{&GrepTool{}, &GlobTool{}} {
		for _, before := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/before=%t", tool.Name(), before), func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if before {
					cancel()
				}
				ctx = WithExecutionContext(ctx, ExecutionContext{WorkDir: root, CanReadSearchPath: func(string) bool { cancel(); return false }})
				res := tool.Execute(ctx, map[string]any{"pattern": "needle"})
				if !res.IsError || res.Output != OperationInterruptedError {
					t.Fatal(res.Output)
				}
			})
		}
	}
}
