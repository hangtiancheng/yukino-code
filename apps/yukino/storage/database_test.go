package storage

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"
)

func isolatedDB(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Cleanup(func() {
		if err := CloseDatabase(); err != nil {
			t.Error(err)
		}
	})
}

func holdWALWriter(t *testing.T, delay time.Duration) *sql.DB {
	t.Helper()
	isolatedDB(t)
	path := YukinoPath(DatabaseName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	holder, err := sql.Open("sqlite", "file:"+path+"?mode=rwc&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { holder.Close() })
	if _, err := holder.Exec("CREATE TABLE probe(x INTEGER)"); err != nil {
		t.Fatal(err)
	}
	tx, err := holder.Begin()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		time.Sleep(delay)
		done <- tx.Rollback()
	}()
	t.Cleanup(func() {
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return holder
}

func checkWALConnection(t *testing.T) {
	t.Helper()
	pool, err := openDatabase(true)
	if err != nil {
		t.Fatal(err)
	}
	var mode string
	if err := pool.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, err = %v", mode, err)
	}
	var timeout int64
	if err := pool.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != busyTimeout.Milliseconds() {
		t.Fatalf("busy_timeout = %d, err = %v", timeout, err)
	}
}

func TestWALSwitchRetriesWhileWriterHoldsLock(t *testing.T) {
	holdWALWriter(t, 150*time.Millisecond)
	checkWALConnection(t)
}

func TestWALSwitchSharesTimeoutAcrossWriterAndReader(t *testing.T) {
	holder := holdWALWriter(t, busyTimeout/4)
	reader, err := holder.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Rollback() })
	if _, err := reader.Exec("SELECT * FROM probe"); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_, err = openDatabase(true)
	elapsed := time.Since(start)
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) || sqliteErr.Code()&0xff != sqliteBusy {
		t.Fatalf("expected SQLITE_BUSY, got %v", err)
	}
	if elapsed < busyTimeout || elapsed > busyTimeout+time.Second {
		t.Fatalf("WAL switch took %v, expected %v", elapsed, busyTimeout)
	}
	if err := reader.Rollback(); err != nil {
		t.Fatal(err)
	}
	checkWALConnection(t)
}

func TestWALSwitchRejectsUnchangedJournalMode(t *testing.T) {
	pool, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := switchToWAL(pool); err == nil || err.Error() != "SQLite WAL unavailable" {
		t.Fatalf("expected WAL to be unavailable, got %v", err)
	}
}

func TestSchemaMatchesTypeScript(t *testing.T) {
	src, err := os.ReadFile("../../../packages/yukino/src/storage/migrations.ts")
	if os.IsNotExist(err) {
		t.Skip("standalone module")
	}
	if err != nil {
		t.Fatal(err)
	}
	var ddl strings.Builder
	for _, m := range regexp.MustCompile("sql`([^`]+)`").FindAllSubmatch(src, -1) {
		ddl.Write(m[1])
		ddl.WriteString(";\n")
	}
	if strings.Join(strings.Fields(ddl.String()), " ") != strings.Join(strings.Fields(schema), " ") {
		t.Fatal("storage/schema.sql differs from the TypeScript migrations")
	}
}

func TestWALSnapshotAndRollback(t *testing.T) {
	isolatedDB(t)
	for _, op := range []func(func(*sql.Tx) error) error{Read, Update} {
		if err := op(func(*sql.Tx) error { return errors.New("unexpected creation") }); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(YukinoPath(DatabaseName)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := Write(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO contexts VALUES('project','context','before')")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	read := func(tx *sql.Tx, want string) error {
		var value string
		if err := tx.QueryRow("SELECT sessionId FROM contexts").Scan(&value); err != nil {
			return err
		}
		if value != want {
			return errors.New("unexpected snapshot: " + value)
		}
		return nil
	}
	if err := Read(func(tx *sql.Tx) error {
		if err := read(tx, "before"); err != nil {
			return err
		}
		if err := Write(func(w *sql.Tx) error { _, err := w.Exec("UPDATE contexts SET sessionId='after'"); return err }); err != nil {
			return err
		}
		return read(tx, "before")
	}); err != nil {
		t.Fatal(err)
	}
	aborted := errors.New("rollback")
	if err := Write(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM contexts"); err != nil {
			return err
		}
		return aborted
	}); !errors.Is(err, aborted) {
		t.Fatal(err)
	}
	if err := Read(func(tx *sql.Tx) error { return read(tx, "after") }); err != nil {
		t.Fatal(err)
	}
}

func TestRejectUnsafeDatabase(t *testing.T) {
	isolatedDB(t)
	if err := Write(func(tx *sql.Tx) error { _, err := tx.Exec("PRAGMA user_version=999"); return err }); err != nil {
		t.Fatal(err)
	}
	if err := CloseDatabase(); err != nil {
		t.Fatal(err)
	}
	noop := func(*sql.Tx) error { return nil }
	if err := Write(noop); err == nil || !strings.Contains(err.Error(), "schema 999") {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return
	}
	if err := os.Link(YukinoPath(DatabaseName), YukinoPath("duplicate")); err != nil {
		t.Fatal(err)
	}
	if err := Read(noop); err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatal(err)
	}
}
