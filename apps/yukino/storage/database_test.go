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

func TestWALSwitchRetriesWhileReaderHoldsLock(t *testing.T) {
	isolatedDB(t)
	path := YukinoPath(DatabaseName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", "file:"+path+"?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec("CREATE TABLE probe(x INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	holder, err := sql.Open("sqlite", "file:"+path+"?mode=rw")
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	tx, err := holder.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow("SELECT count(*) FROM probe").Scan(&count); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		pool, err := openDatabase(true)
		if err == nil && pool == nil {
			err = errors.New("no pool")
		}
		done <- err
	}()
	time.Sleep(150 * time.Millisecond)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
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
