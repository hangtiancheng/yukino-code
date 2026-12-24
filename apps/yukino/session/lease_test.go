package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func TestAcquireReleaseLease(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "lease-session"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hi", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	target := StorageTarget{Cwd: cwd, SessionID: id}
	handle, err := AcquireRunLease(target, "foreground")
	if err != nil {
		t.Fatal(err)
	}
	if handle.Lease.Kind != "foreground" || handle.Lease.PID != os.Getpid() {
		t.Fatalf("bad lease: %+v", handle.Lease)
	}
	active, err := InspectRunLeases(target)
	if err != nil || len(active) != 1 {
		t.Fatalf("expected one active lease, got %d (%v)", len(active), err)
	}
	if err := handle.Release(); err != nil {
		t.Fatal(err)
	}
	if err := handle.Release(); err != nil {
		t.Fatal(err)
	}
	active, err = InspectRunLeases(target)
	if err != nil || len(active) != 0 {
		t.Fatalf("expected no leases after release, got %d (%v)", len(active), err)
	}
}

func TestLeaseRequiresExistingSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	if _, err := AcquireRunLease(StorageTarget{Cwd: t.TempDir(), SessionID: "absent"}, "vm"); err == nil {
		t.Fatal("acquired lease for a nonexistent session")
	}
}

const deadPID = 2147483647

func writeDeadLease(t *testing.T, target StorageTarget, pending bool, pid int) {
	t.Helper()
	identity, err := SessionStorageIdentity(target)
	if err != nil {
		t.Fatal(err)
	}
	dir := leaseDirectory(identity)
	if err := storage.MkdirPrivateSync(dir); err != nil {
		t.Fatal(err)
	}
	token := randomToken()
	lease := RunLease{Version: 1, Cwd: identity.Cwd, ProjectKey: identity.ProjectKey, SessionID: identity.SessionID, OwnerToken: token, PID: pid, Kind: "background", CreatedAt: time.Now().UnixMilli()}
	blob, err := json.Marshal(lease)
	if err != nil {
		t.Fatal(err)
	}
	name := token + leaseFileExtension
	if pending {
		name = strconv.Itoa(pid) + "-" + token + ".pending"
	}
	if err := os.WriteFile(filepath.Join(dir, name), blob, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReapDeadLeaseAndPending(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "reap-session"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hi", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	target := StorageTarget{Cwd: cwd, SessionID: id}
	identity, err := SessionStorageIdentity(target)
	if err != nil {
		t.Fatal(err)
	}
	writeDeadLease(t, target, false, deadPID)
	writeDeadLease(t, target, true, deadPID)
	active, err := InspectRunLeases(target)
	if err != nil || len(active) != 0 {
		t.Fatalf("dead leases not reaped: %d (%v)", len(active), err)
	}
	entries, err := os.ReadDir(leaseDirectory(identity))
	if err != nil || len(entries) != 0 {
		t.Fatalf("lease files not removed: %d (%v)", len(entries), err)
	}
}

func TestActiveLeaseBlocksMaintenance(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "locked-session"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hi", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	target := StorageTarget{Cwd: cwd, SessionID: id}
	handle, err := AcquireRunLease(target, "background")
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Release()
	if _, err := PlanMaintenance(target, "cleanup"); err == nil {
		t.Fatal("maintenance planned despite an active lease")
	}
}

func TestAssertStoragePathRejectsSymlink(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "symlink-session"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hi", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	identity, err := SessionStorageIdentity(StorageTarget{Cwd: cwd, SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(identity.StorageRoot, "evil")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if err := AssertSessionStoragePath(identity.StorageRoot, filepath.Join(link, "child")); err == nil {
		t.Fatal("accepted a symlinked storage path")
	}
	if err := AssertSessionStoragePath(identity.StorageRoot, filepath.Join(identity.StorageRoot, "..", "escape")); err == nil {
		t.Fatal("accepted a path escaping the storage root")
	}
}
