package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"modernc.org/sqlite"
)

const DatabaseName = "yukino.db"
const schemaVersion = 2
const busyTimeout = 5 * time.Second
const walRetryInterval = 25 * time.Millisecond
const sqliteBusy = 5

//go:embed schema.sql
var schema string

var database struct {
	sync.Mutex
	path   string
	file   os.FileInfo
	pool   *sql.DB
	memory bool
}
var writer sync.Mutex

func CloseDatabase() error {
	database.Lock()
	defer database.Unlock()
	if database.pool == nil {
		return nil
	}
	err := database.pool.Close()
	database.pool = nil
	database.memory = false
	return err
}

// UseMemoryDatabase isolates a standalone CLI invocation until CloseDatabase.
func UseMemoryDatabase() error {
	database.Lock()
	defer database.Unlock()
	if database.pool != nil {
		return errors.New("SQLite storage is already open")
	}
	pool, err := sql.Open("sqlite", ":memory:?_pragma=foreign_keys(ON)&_pragma=trusted_schema(OFF)")
	if err != nil {
		return err
	}
	pool.SetMaxOpenConns(1)
	if err := initializeSchema(pool); err != nil {
		pool.Close()
		return err
	}
	database.pool, database.memory = pool, true
	return nil
}

func checkFile(path string, dir bool) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if dir != info.IsDir() || !dir && !info.Mode().IsRegular() || !privateOwner(info) {
		return nil, fmt.Errorf("unsafe SQLite storage path %q", path)
	}
	mode := os.FileMode(PrivateFileMode)
	if dir {
		mode = PrivateDirMode
	}
	if info.Mode().Perm() != mode && runtime.GOOS != "windows" {
		if err := os.Chmod(path, mode); err != nil {
			return nil, err
		}
	}
	return info, nil
}

func openDatabase(create bool) (*sql.DB, error) {
	database.Lock()
	defer database.Unlock()
	if database.memory {
		return database.pool, nil
	}
	path := YukinoPath(DatabaseName)
	if database.pool != nil && database.path != path {
		database.pool.Close()
		database.pool = nil
	}
	if _, err := checkFile(filepath.Dir(path), true); err != nil {
		return nil, err
	}
	info, err := checkFile(path, false)
	if err != nil {
		return nil, err
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if _, err := checkFile(path+suffix, false); err != nil {
			return nil, err
		}
	}
	if database.pool != nil {
		if info == nil || !os.SameFile(info, database.file) || info.Size() < 100 {
			return nil, errors.New("SQLite database was replaced or truncated while open")
		}
		return database.pool, nil
	}
	if info == nil {
		if !create {
			return nil, nil
		}
		f, err := OpenPrivateFile(path, os.O_CREATE|os.O_RDWR)
		if err != nil {
			return nil, err
		}
		info, err = f.Stat()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if runtime.GOOS == "windows" {
		uri.Path = "/" + uri.Path
	}
	pool, err := sql.Open("sqlite", uri.String()+fmt.Sprintf("?mode=rw&_txlock=immediate&_pragma=busy_timeout(%d)&_pragma=trusted_schema(OFF)&_pragma=foreign_keys(ON)&_pragma=synchronous(FULL)", busyTimeout.Milliseconds()))
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(8)
	pool.SetMaxIdleConns(4)
	if err = initialize(pool); err != nil {
		pool.Close()
		return nil, err
	}
	database.path, database.file, database.pool = path, info, pool
	return pool, nil
}

func initialize(pool *sql.DB) error {
	if err := switchToWAL(pool); err != nil {
		return err
	}
	return initializeSchema(pool)
}

func switchToWAL(pool *sql.DB) error {
	deadline := time.Now().Add(busyTimeout)
	ctx := context.Background()
	conn, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	// Some lock upgrades bypass SQLite's busy handler. Use one deadline for all locks.
	if _, err := conn.ExecContext(ctx, "PRAGMA busy_timeout=0"); err != nil {
		return err
	}
	for {
		var mode string
		err := conn.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&mode)
		if err == nil {
			if mode != "wal" {
				return errors.New("SQLite WAL unavailable")
			}
			_, err = conn.ExecContext(ctx, fmt.Sprintf("PRAGMA busy_timeout=%d", busyTimeout.Milliseconds()))
			return err
		}
		var sqliteErr *sqlite.Error
		if !errors.As(err, &sqliteErr) || sqliteErr.Code()&0xff != sqliteBusy {
			return err
		}
		time.Sleep(min(walRetryInterval, time.Until(deadline)))
		if !time.Now().Before(deadline) {
			return err
		}
	}
}

func initializeSchema(pool *sql.DB) error {
	var current int
	if err := pool.QueryRow("PRAGMA user_version").Scan(&current); err != nil {
		return err
	}
	if current == schemaVersion {
		return nil
	}
	tx, err := pool.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err := tx.Exec(schema); err != nil {
			return err
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", schemaVersion)); err != nil {
			return err
		}
	case schemaVersion:
	default:
		return fmt.Errorf("unsupported SQLite storage schema %d", version)
	}
	return tx.Commit()
}

// Read uses a consistent WAL snapshot. An absent database represents empty state.
func Read(fn func(*sql.Tx) error) error { return transaction(false, false, fn) }
func Write(fn func(*sql.Tx) error) error {
	writer.Lock()
	defer writer.Unlock()
	return transaction(true, true, fn)
}

// Update changes existing state without creating a database.
func Update(fn func(*sql.Tx) error) error {
	writer.Lock()
	defer writer.Unlock()
	return transaction(true, false, fn)
}
func transaction(write, create bool, fn func(*sql.Tx) error) error {
	pool, err := openDatabase(create)
	if err != nil || pool == nil {
		return err
	}
	tx, err := pool.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: !write})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func Query(tx *sql.Tx, query string, scan func(*sql.Rows) error, args ...any) error {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
