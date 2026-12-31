package session

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func makeSpill(t *testing.T, sessionID, name, content string) string {
	t.Helper()
	owner, err := storage.SessionPath(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(owner, spillDirName)
	if err := storage.MkdirPrivateSync(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+spillFileExtension)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func countRows(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	err := storage.Read(func(tx *sql.Tx) error {
		return tx.QueryRow(query, args...).Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMaintenanceDeleteCascade(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "maint-del"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	makeSpill(t, id, "call-1", "full output")
	key, err := storage.ProjectKey(cwd)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.Write(func(tx *sql.Tx) error {
		for _, statement := range []struct {
			query string
			args  []any
		}{
			{"INSERT INTO contexts(projectKey,id,sessionId) VALUES(?,?,?)", []any{key, "ctx-1", id}},
			{"INSERT INTO task_board(sessionId,payload) VALUES(?,?)", []any{id, "{}"}},
			{"INSERT INTO file_history(sessionId,payload) VALUES(?,?)", []any{id, "{}"}},
			{"INSERT INTO background_tasks(sessionId,id,payload) VALUES(?,?,?)", []any{id, "bg-1", "{}"}},
		} {
			if _, err := tx.Exec(statement.query, statement.args...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	target := StorageTarget{Cwd: cwd, SessionID: id}
	identity, err := SessionStorageIdentity(target)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanMaintenance(target, "delete")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Operation != "delete" || plan.PlanID == "" || len(plan.Paths) == 0 || plan.TranscriptBytes == 0 {
		t.Fatalf("bad delete plan: %+v", plan)
	}
	result, err := ExecuteMaintenance(target, plan, MaintenanceConfirmation{Confirmed: true, PlanID: plan.PlanID})
	if err != nil {
		t.Fatal(err)
	}
	if result.DeletedBytes == 0 || len(result.DeletedPaths) == 0 {
		t.Fatalf("bad result: %+v", result)
	}
	if n := countRows(t, "SELECT COUNT(*) FROM sessions WHERE key=?", identity.TranscriptPath); n != 0 {
		t.Fatal("sessions row not deleted")
	}
	if n := countRows(t, "SELECT COUNT(*) FROM session_records WHERE key=?", identity.TranscriptPath); n != 0 {
		t.Fatal("session_records not cascaded")
	}
	if n := countRows(t, "SELECT COUNT(*) FROM contexts WHERE projectKey=? AND sessionId=?", key, id); n != 0 {
		t.Fatal("contexts not deleted")
	}
	for _, table := range []string{"task_board", "file_history", "background_tasks"} {
		if n := countRows(t, "SELECT COUNT(*) FROM "+table+" WHERE sessionId=?", id); n != 0 {
			t.Fatalf("%s not deleted", table)
		}
	}
	owner, _ := storage.SessionPath(id)
	if _, err := os.Stat(owner); !os.IsNotExist(err) {
		t.Fatal("artifact owner directory not removed")
	}
}

func TestMaintenanceConfirmationRequired(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "maint-confirm"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	target := StorageTarget{Cwd: cwd, SessionID: id}
	plan, err := PlanMaintenance(target, "delete")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ExecuteMaintenance(target, plan, MaintenanceConfirmation{Confirmed: false, PlanID: plan.PlanID}); err == nil {
		t.Fatal("executed without confirmation")
	}
	if _, err := ExecuteMaintenance(target, plan, MaintenanceConfirmation{Confirmed: true, PlanID: "wrong"}); err == nil {
		t.Fatal("executed with a mismatched plan id")
	}
}

func TestMaintenancePlanDigestStable(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "maint-stable"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	makeSpill(t, id, "call-1", "output")
	target := StorageTarget{Cwd: cwd, SessionID: id}
	first, err := PlanMaintenance(target, "cleanup")
	if err != nil {
		t.Fatal(err)
	}
	second, err := PlanMaintenance(target, "cleanup")
	if err != nil {
		t.Fatal(err)
	}
	if first.PlanID != second.PlanID {
		t.Fatalf("plan digest unstable: %s vs %s", first.PlanID, second.PlanID)
	}
}

func TestMaintenanceStalePlanRejected(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "maint-stale"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	target := StorageTarget{Cwd: cwd, SessionID: id}
	plan, err := PlanMaintenance(target, "delete")
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveMessage(cwd, id, Message{Role: "assistant", Content: "changed", Timestamp: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := ExecuteMaintenance(target, plan, MaintenanceConfirmation{Confirmed: true, PlanID: plan.PlanID}); err == nil {
		t.Fatal("executed a stale plan after the source revision changed")
	}
}

func TestMaintenanceReferencedSessionPreserved(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	targetID := "maint-target"
	if err := SaveMessage(cwd, targetID, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	makeSpill(t, targetID, "call-1", "output")
	if err := SaveMessage(cwd, "maint-other", Message{Role: "user", Content: "references " + targetID, Timestamp: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanMaintenance(StorageTarget{Cwd: cwd, SessionID: targetID}, "delete"); err == nil {
		t.Fatal("planned deletion of a referenced session")
	}
}

func TestMaintenanceCleanupUnreferencedSpills(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "maint-cleanup"
	referenced := makeSpill(t, id, "call-kept", "kept output")
	unreferenced := makeSpill(t, id, "call-orphan", "orphan output")
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "see " + referenced, Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	target := StorageTarget{Cwd: cwd, SessionID: id}
	plan, err := PlanMaintenance(target, "cleanup")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range plan.Paths {
		if path.Path == referenced {
			t.Fatal("cleanup selected a referenced spill")
		}
	}
	result, err := ExecuteMaintenance(target, plan, MaintenanceConfirmation{Confirmed: true, PlanID: plan.PlanID})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.DeletedPaths) == 0 {
		t.Fatal("cleanup removed nothing")
	}
	if _, err := os.Stat(unreferenced); !os.IsNotExist(err) {
		t.Fatal("unreferenced spill not removed")
	}
	if _, err := os.Stat(referenced); err != nil {
		t.Fatal("referenced spill was removed")
	}
	if n := countRows(t, "SELECT COUNT(*) FROM sessions WHERE sessionId=?", id); n != 1 {
		t.Fatal("cleanup deleted the session row")
	}
}

func TestMaintenanceDeleteWithForeignArtifactDir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	targetID := "maint-foreign-target"
	otherID := "maint-foreign-other"
	if err := SaveMessage(cwd, targetID, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	makeSpill(t, targetID, "call-1", "target output")
	if err := SaveMessage(cwd, otherID, Message{Role: "user", Content: "unrelated", Timestamp: 2}); err != nil {
		t.Fatal(err)
	}
	makeSpill(t, otherID, "call-2", "other output")
	target := StorageTarget{Cwd: cwd, SessionID: targetID}
	plan, err := PlanMaintenance(target, "delete")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ExecuteMaintenance(target, plan, MaintenanceConfirmation{Confirmed: true, PlanID: plan.PlanID}); err != nil {
		t.Fatalf("execute with a foreign artifact dir failed: %v", err)
	}
	otherOwner, _ := storage.SessionPath(otherID)
	if _, err := os.Stat(otherOwner); err != nil {
		t.Fatal("foreign artifact dir was removed")
	}
	if n := countRows(t, "SELECT COUNT(*) FROM sessions WHERE sessionId=?", otherID); n != 1 {
		t.Fatal("foreign session row was removed")
	}
}

func TestArchiveUnarchiveRevisionConflict(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "archive-conflict"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	m, err := Open(cwd, id)
	if err != nil {
		t.Fatal(err)
	}
	revision := m.Revision()
	metadata, err := ArchiveSession(cwd, id, revision)
	if err != nil || !metadata.Archived {
		t.Fatalf("archive failed: %+v (%v)", metadata, err)
	}
	if _, err := ArchiveSession(cwd, id, revision); err == nil {
		t.Fatal("archive with a stale expected revision succeeded")
	}
	metadata, err = UnarchiveSession(cwd, id, revision+1)
	if err != nil || metadata.Archived {
		t.Fatalf("unarchive failed: %+v (%v)", metadata, err)
	}
}
