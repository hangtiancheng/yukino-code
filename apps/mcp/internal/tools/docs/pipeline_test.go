package docs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
)

func TestSyncUnicodeFailureRecoveryDeletionAndConcurrentCache(t *testing.T) {
	var fail, wrongDim atomic.Bool
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if fail.Load() {
			http.Error(w, "bad embedding", http.StatusBadRequest)
			return
		}
		var input struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
			t.Error(err)
			return
		}
		data := make([]any, len(input.Input))
		for i := range data {
			vector := []float64{0.1, 0.2, 0.3}
			if wrongDim.Load() {
				vector = vector[:2]
			}
			data[i] = map[string]any{"object": "embedding", "index": i, "embedding": vector}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "model": "test", "data": data, "usage": map[string]any{"prompt_tokens": 1, "total_tokens": 1}})
	}))
	defer endpoint.Close()
	dir := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "index.sqlite")
	previous := config.Load()
	t.Cleanup(func() { config.Set(previous) })
	cfg := config.Defaults()
	cfg.DocsDir = dir
	config.Set(cfg)
	db, err := OpenStore(config.IndexConfig{DBPath: dbPath})
	if err != nil {
		t.Fatal(err)
	}
	defer CloseStore(db)
	store := &Context{DB: db, DBPath: dbPath, Embedder: NewEmbedder(config.EmbeddingConfig{BaseURL: endpoint.URL, APIKey: "test", Model: "test"})}
	ctx := context.Background()
	if err := EnsureSchema(ctx, store); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "中文.md")
	if err := os.WriteFile(path, []byte(strings.Repeat("中", 1000)), 0600); err != nil {
		t.Fatal(err)
	}
	stats, err := runSync(ctx, store)
	if err != nil || stats.Indexed != 1 || stats.Chunks != 1 {
		t.Fatalf("initial sync: %+v %v", stats, err)
	}
	found, err := Retrieve(ctx, store, "query", 3)
	if err != nil || len(found) != 1 || len([]rune(found[0].Content)) != 1000 {
		t.Fatalf("retrieval: %+v %v", found, err)
	}
	if err := os.WriteFile(path, []byte("# Changed\nnew document"), 0600); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	stats, err = runSync(ctx, store)
	if err != nil || stats.Failed != 1 {
		t.Fatalf("failure not reported: %+v %v", stats, err)
	}
	fail.Store(false)
	wrongDim.Store(true)
	stats, err = runSync(ctx, store)
	if err != nil || stats.Failed != 1 {
		t.Fatalf("dimension mismatch: %+v %v", stats, err)
	}
	wrongDim.Store(false)
	found, err = Retrieve(ctx, store, "query", 3)
	if err != nil || len(found) != 1 || !strings.HasPrefix(found[0].Content, "中") {
		t.Fatalf("failed update destroyed old source: %+v %v", found, err)
	}
	if _, err := db.Exec("INSERT INTO chunks SELECT 'second',source,'second',metadata,created_at,vector FROM chunks; UPDATE meta SET value=CAST(value AS INTEGER)+1 WHERE key='vector_revision'"); err != nil {
		t.Fatal(err)
	}
	found, err = Retrieve(ctx, store, "query", 1)
	if err != nil || len(found) != 1 || found[0].Content == "second" {
		t.Fatal("unstable score tie", found, err)
	}
	var readers sync.WaitGroup
	for i := 0; i < 8; i++ {
		readers.Go(func() {
			for j := 0; j < 10; j++ {
				if _, err := Retrieve(ctx, store, "query", 3); err != nil {
					t.Error(err)
				}
			}
		})
	}
	stats, err = runSync(ctx, store)
	readers.Wait()
	if err != nil || stats.Indexed != 1 {
		t.Fatalf("retry: %+v %v", stats, err)
	}
	found, err = Retrieve(ctx, store, "query", 3)
	if err != nil || len(found) != 1 || found[0].Metadata["title"] != "Changed" {
		t.Fatalf("cache did not refresh: %+v %v", found, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	stats, err = runSync(ctx, store)
	if err != nil || stats.Removed != 1 {
		t.Fatalf("deletion: %+v %v", stats, err)
	}
	found, err = Retrieve(ctx, store, "query", 3)
	if err != nil || len(found) != 0 {
		t.Fatalf("deleted source still retrieved: %+v %v", found, err)
	}
}

func TestScannerFollowsConfiguredRootButSkipsSymlinkEntries(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".md"), []byte("ignored"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file.MD"), []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "docs")
	if err := os.Symlink(dir, root); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(dir, "file.MD"), filepath.Join(dir, "duplicate.md")); err != nil {
		t.Fatal(err)
	}
	docs, err := ScanDocsDir(root)
	if err != nil || len(docs) != 1 || docs[0].Source != "file.MD" {
		t.Fatalf("symlink root: %+v %v", docs, err)
	}
}

func TestSharedIndexRevisionAndRollback(t *testing.T) {
	ctx := t.Context()
	index := config.IndexConfig{DBPath: filepath.Join(t.TempDir(), "shared #1.db")}
	db, err := OpenStore(index)
	if err != nil {
		t.Fatal(err)
	}
	defer CloseStore(db)
	if info, err := os.Stat(index.DBPath); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("private file", err)
	}
	other, err := OpenStore(index)
	if err != nil {
		t.Fatal(err)
	}
	defer CloseStore(other)
	reader := &Context{DB: other}
	load := func() (*VectorCache, error) {
		tx, err := other.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		return ensureCache(ctx, reader, tx)
	}
	before, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE session_fixture(id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if cache, err := load(); err != nil || cache != before {
		t.Fatal("unrelated write invalidated cache", err)
	}
	if err := DeleteBySource(ctx, &Context{DB: db}, "doc"); err != nil {
		t.Fatal(err)
	}
	after, err := load()
	if err != nil || after == before || after.Revision != "1" {
		t.Fatal("missing committed revision", err)
	}
	aborted := errors.New("abort")
	err = transact(ctx, db, "test", func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(ctx, "DELETE FROM meta"); err != nil {
			return err
		}
		return aborted
	})
	if !errors.Is(err, aborted) {
		t.Fatal(err)
	}
	if cache, err := load(); err != nil || cache != after {
		t.Fatal("rollback changed revision", err)
	}
}

func TestRejectLinkedIndex(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-journal", "-shm"} {
		path := filepath.Join(t.TempDir(), "db")
		if err := os.Symlink(target, path+suffix); err != nil {
			t.Skip(err)
		}
		if db, err := OpenStore(config.IndexConfig{DBPath: path}); err == nil {
			CloseStore(db)
			t.Fatal("accepted linked file", suffix)
		}
	}
}

func TestDatabaseURI(t *testing.T) {
	for path, want := range map[string]string{
		"C:/Users/Me #1/.yukino/yukino.db": "file:///C:/Users/Me%20%231/.yukino/yukino.db",
		"/tmp/Me #1/yukino.db":             "file:///tmp/Me%20%231/yukino.db",
	} {
		if got := databaseURI(path); got != want {
			t.Errorf("databaseURI(%q) = %q, want %q", path, got, want)
		}
	}
}
