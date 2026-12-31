package docs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/logger"
	_ "modernc.org/sqlite"
)

const schemaVersion = "1"

const schemaSQL = `
CREATE TABLE IF NOT EXISTS meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
) STRICT;

CREATE TABLE IF NOT EXISTS sources (
  source TEXT PRIMARY KEY,
  hash   TEXT NOT NULL
) STRICT;

CREATE TABLE IF NOT EXISTS chunks (
  id         TEXT PRIMARY KEY,
  source     TEXT NOT NULL,
  content    TEXT NOT NULL,
  metadata   TEXT NOT NULL,
  created_at TEXT NOT NULL,
  vector     BLOB NOT NULL
) STRICT;

CREATE INDEX IF NOT EXISTS chunks_source_idx ON chunks(source);
`

// VectorCache is the in-memory matrix used for cosine retrieval.
type VectorCache struct {
	Revision string
	Dim      int
	IDs      []string
	Matrix   []float32
}

// Context is the open index plus the embedding client.
type Context struct {
	DB       *sql.DB
	Embedder Embedder
	DBPath   string
	Cache    *VectorCache
	cacheMu  sync.Mutex
}

func (store *Context) invalidateCache() {
	store.cacheMu.Lock()
	store.Cache = nil
	store.cacheMu.Unlock()
}

// LockConflictError means another process holds the write lock.
type LockConflictError struct {
	Source string
}

func (e *LockConflictError) Error() string {
	return fmt.Sprintf("another process is writing %q to the index", e.Source)
}

// IsBusyError reports a SQLite busy or locked failure.
func IsBusyError(err error) bool {
	if err == nil {
		return false
	}
	var coder interface{ Code() int }
	if errors.As(err, &coder) && coder.Code() == 5 {
		return true
	}
	text := err.Error()
	return strings.Contains(text, "SQLITE_BUSY") || strings.Contains(text, "database is locked")
}

func prepareDatabaseFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	unsafeFile := errors.New("SQLite storage requires a regular, unlinked file owned by the current user")
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		info, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !privateOwner(info) {
			return unsafeFile
		}
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|openNoFollow, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !privateOwner(info) {
		return unsafeFile
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		return file.Chmod(0o600)
	}
	return nil
}

func databaseURI(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// OpenStore opens the same private SQLite file used by the harness.
func OpenStore(index config.IndexConfig) (*sql.DB, error) {
	dsn := ":memory:"
	if index.DBPath != ":memory:" {
		path, err := filepath.Abs(index.DBPath)
		if err != nil {
			return nil, err
		}
		if err := prepareDatabaseFile(path); err != nil {
			return nil, err
		}
		dsn = databaseURI(path)
	}
	dsn += "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=trusted_schema(OFF)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// CloseStore closes the index, ignoring a nil or already-closed database.
func CloseStore(db *sql.DB) {
	if db == nil {
		return
	}
	_ = db.Close()
}

// EnsureSchema probes the embedding dimension and rebuilds the index when it
// does not match the stored schema.
func EnsureSchema(ctx context.Context, store *Context) error {
	vector, err := store.Embedder.EmbedText(ctx, "dimension probe")
	if err != nil {
		return err
	}
	if len(vector) == 0 {
		return errors.New("embedding provider returned an empty vector")
	}
	dim := fmt.Sprint(len(vector))
	current := func(db metadataReader) (bool, error) {
		var match bool
		err := db.QueryRowContext(ctx, `SELECT
  EXISTS(SELECT 1 FROM meta WHERE key='schema_version' AND value=?) AND
  EXISTS(SELECT 1 FROM meta WHERE key='dim' AND value=?)`, schemaVersion, dim).Scan(&match)
		return match, err
	}
	if ok, err := current(store.DB); err != nil || ok {
		return err
	}
	err = transact(ctx, store.DB, "schema", func(conn *sql.Conn) error {
		if ok, err := current(conn); err != nil || ok {
			return err
		}
		storedDim, err := readMeta(ctx, conn, "dim")
		if err != nil {
			return err
		}
		if storedDim != "" && storedDim != dim {
			logger.Warn("index dimension mismatch, wiping and rebuilding the index", "storedDim", storedDim, "dim", dim)
		}
		if _, err := conn.ExecContext(ctx, `DELETE FROM chunks; DELETE FROM sources`); err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES ('schema_version',?),('dim',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, schemaVersion, dim)
		return err
	})
	if err != nil {
		return err
	}
	store.invalidateCache()
	logger.Info("vector index ready", "dim", dim, "path", store.DBPath)
	return nil
}

type metadataReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readMeta(ctx context.Context, db metadataReader, key string) (string, error) {
	var value string
	err := db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}
