package tools

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type FileStateCache struct {
	mu      sync.Mutex
	entries map[string]time.Time
}

func NewFileStateCache() *FileStateCache {
	return &FileStateCache{
		entries: make(map[string]time.Time),
	}
}

func (c *FileStateCache) Record(filePath string, mtime time.Time) {
	abs := normalizePath(filePath)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[abs] = mtime
}

func (c *FileStateCache) Check(filePath string) (bool, string) {
	abs := normalizePath(filePath)
	c.mu.Lock()
	cachedMtime, exists := c.entries[abs]
	c.mu.Unlock()

	if !exists {
		return false, FileNotReadError
	}

	info, err := os.Stat(abs)
	if err != nil {
		return false, FileDeletedError
	}
	if !info.ModTime().Equal(cachedMtime) {
		return false, FileModifiedError
	}

	return true, ""
}

func (c *FileStateCache) Update(filePath string) {
	abs := normalizePath(filePath)
	info, err := os.Stat(abs)
	if err != nil {
		c.Delete(abs)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[abs] = info.ModTime()
}

func normalizePath(p string) string {
	if canonical, err := utils.CanonicalPath(p, 0); err == nil {
		return canonical
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

func (c *FileStateCache) Has(path string) bool {
	path = normalizePath(path)
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.entries[path]
	return ok
}

func (c *FileStateCache) Delete(path string) {
	path = normalizePath(path)
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, path)
}

func (c *FileStateCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}
