package session

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkListSessions(b *testing.B) {
	b.Setenv("HOME", b.TempDir())
	dir := b.TempDir()
	body := strings.Repeat("a", 2048)
	for i := range 32 {
		id := fmt.Sprintf("session-%d", i)
		for range 64 {
			for _, msg := range []Message{{Role: "user", Content: "hello", Timestamp: 1}, {Role: "assistant", Content: body, Timestamp: 2}} {
				if err := SaveMessage(dir, id, msg); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	for _, cold := range []bool{true, false} {
		name := "cached"
		if cold {
			name = "uncached"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if cold {
					clear(summaryCache.values)
				}
				if sessions := ListSessions(dir); len(sessions) != 32 || sessions[0].MessageCount != 128 {
					b.Fatal("missing messages")
				}
			}
		})
	}
}

func BenchmarkSessionNavigation(b *testing.B) {
	const size = 3000
	records := make([]map[string]any, 0, size+1)
	var parent any
	for i := 1; i <= size; i++ {
		id := NewID()
		records = append(records, map[string]any{"type": "message", "revision": i, "entryId": id, "parentId": parent, "timestamp": float64(1), "message": map[string]any{"role": "user", "content": "hello", "timestamp": float64(1)}})
		parent = id
	}
	records = append(records, map[string]any{"type": "active_leaf", "revision": size + 1, "leafId": parent})
	header := newHeader("")
	doc, err := validateRecords(header, records, true)
	if err != nil {
		b.Fatal(err)
	}
	tree := BuildTree(doc)
	b.Run("validate", func(b *testing.B) {
		for b.Loop() {
			if _, err := validateRecords(header, records, true); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("path", func(b *testing.B) {
		for b.Loop() {
			if path, err := doc.PathTo(doc.Entries[2].EntryID); err != nil || len(path) != 3 {
				b.Fatal(err)
			}
		}
	})
	b.Run("tree", func(b *testing.B) {
		for b.Loop() {
			if rows, err := TreeRows(tree, doc.LeafID, "", TreeOptions{}); err != nil || len(rows) != size {
				b.Fatal(err)
			}
		}
	})
}
