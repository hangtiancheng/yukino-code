package project

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkProjectDiscovery(b *testing.B) {
	cwd := b.TempDir()
	dir := filepath.Join(cwd, DirName, PromptsDir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		b.Fatal(err)
	}
	for i := range 256 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%03d.md", i)), make([]byte, 4096), 0600); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		result, err := DiscoverProject(cwd, false)
		if err != nil || len(result.Manifest) != 256 {
			b.Fatal(err)
		}
	}
}
