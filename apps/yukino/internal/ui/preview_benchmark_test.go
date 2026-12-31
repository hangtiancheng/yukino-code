package ui

import (
	"strings"
	"testing"
)

func BenchmarkToolPreview(b *testing.B) {
	for _, name := range []string{"Bash", "ReadFile", "EditFile"} {
		b.Run(name, func(b *testing.B) {
			text := strings.Repeat("+ 123 file name and more output\n- 124 previous value\n", 2000)
			b.SetBytes(int64(len(text)))
			for b.Loop() {
				formatToolOutputPreview(name, text, 78, false)
			}
		})
	}
}

func BenchmarkExpandTabs(b *testing.B) {
	text := strings.Repeat("雪\tabc\t", 512)
	for b.Loop() {
		expandTabs(text)
	}
}
