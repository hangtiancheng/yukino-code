package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func BenchmarkProjectSearch(b *testing.B) {
	root := b.TempDir()
	data := []byte(strings.Repeat("const value = getValue(input) // 你好\n", 1024) + "export const needle = 1\n")
	for i := range 128 {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("source%d.ts", i)), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
	ctx := WithExecutionContext(b.Context(), ExecutionContext{WorkDir: root})
	for _, tt := range []struct {
		tool Tool
		args map[string]any
	}{
		{&GrepTool{}, map[string]any{"pattern": "needle", "include": "**/*.@(ts|tsx)"}},
		{&GlobTool{}, map[string]any{"pattern": "**/*.@(ts|tsx)"}},
	} {
		b.Run(tt.tool.Name(), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				result := tt.tool.Execute(ctx, tt.args)
				if result.IsError || strings.Count(result.Output, "\n") != 127 {
					b.Fatal(result.Output)
				}
			}
		})
	}
}

func TestParallelGrepOrderAndFiltering(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("binary", "match\n"+strings.Repeat("x", 9000)+"\x00")
	write("private", "match")
	write("long", "match"+strings.Repeat("a", 3000))
	var want []string
	for i := range 65 {
		name := fmt.Sprintf("file%02d", i)
		write(name, "start\r\nmatch\r\n")
		want = append(want, name+":2:match")
	}
	ctx := WithExecutionContext(t.Context(), ExecutionContext{WorkDir: root, CanReadSearchPath: func(path string) bool { return filepath.Base(path) != "private" }})
	grep := &GrepTool{}
	var previous string
	for range 3 {
		res := grep.Execute(ctx, map[string]any{"pattern": "match"})
		if previous != "" && previous != res.Output {
			t.Fatal("unstable order")
		}
		previous = res.Output
		hits, _, _ := strings.Cut(res.Output, "\n\n")
		lines := strings.Split(hits, "\n")
		slices.Sort(lines)
		if res.IsError || len(lines) != len(want)+1 || !slices.Equal(lines[:len(want)], want) || !strings.HasPrefix(lines[len(want)], "long:1:match") || !strings.Contains(res.Output, "1 long matching line") || strings.Contains(res.Output, "private") {
			t.Fatal(res.Output)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if res := grep.Execute(ctx, map[string]any{"pattern": "match"}); !res.IsError || res.Output != OperationInterruptedError {
		t.Fatal(res)
	}
}
