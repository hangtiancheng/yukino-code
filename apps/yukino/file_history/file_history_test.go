package file_history

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func newTestHistory(t *testing.T) (*History, string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	return New("session-fh"), project
}

func TestBaselineRestoresPreEditContent(t *testing.T) {
	h, project := newTestHistory(t)
	existing := filepath.Join(project, "file.txt")
	if err := os.WriteFile(existing, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.MakeSnapshot("entry-0", "before tracking")

	// First edit after the target snapshot: the baseline must restore the
	// original content, not delete the file.
	h.TrackEdit(existing)
	if err := os.WriteFile(existing, []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := h.Rewind(h.GetSnapshots()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original" {
		t.Errorf("content = %q, want original", data)
	}
	if len(changed) != 1 || changed[0] != existing {
		t.Errorf("changed = %v", changed)
	}
}

func TestStatePersistsAcrossInstances(t *testing.T) {
	h, project := newTestHistory(t)
	file := filepath.Join(project, "a.txt")
	h.TrackEdit(file)
	if err := os.WriteFile(file, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.MakeSnapshot("entry-7", "snapshot text")

	reloaded := New("session-fh")
	if !reloaded.HasSnapshots() {
		t.Fatal("snapshots must persist")
	}
	snapshots := reloaded.GetSnapshots()
	if len(snapshots) != 1 {
		t.Fatalf("snapshots = %d", len(snapshots))
	}
	snapshot := snapshots[0]
	if snapshot.ID == "" || snapshot.EntryID != "entry-7" || snapshot.UserText != "snapshot text" {
		t.Errorf("snapshot = %+v", snapshot)
	}

	backup := snapshot.Backups[file]
	if backup.State != "existing" || backup.BackupPath == "" {
		t.Errorf("backup = %+v", backup)
	}
	if _, err := time.Parse("2006-01-02T15:04:05.000Z", snapshot.Timestamp); err != nil {
		t.Errorf("timestamp %q not ISO: %v", snapshot.Timestamp, err)
	}
	var raw []byte
	err := storage.Read(func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT payload FROM file_history WHERE sessionId=?", h.sessionID).Scan(&raw)
	})
	if err != nil {
		t.Fatal(err)
	}
	var state PersistedState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	if state.Version != PersistedStateVersion || state.NextSnapshotSeq != 1 {
		t.Errorf("state = version %d seq %d", state.Version, state.NextSnapshotSeq)
	}
	if len(state.TrackedFiles) != 1 || len(state.Baselines) != 1 {
		t.Errorf("tracked = %v baselines = %v", state.TrackedFiles, state.Baselines)
	}
}

func TestUserTextTruncation(t *testing.T) {
	h, _ := newTestHistory(t)
	long := strings.Repeat("x", 100)
	h.MakeSnapshot("entry-0", long)
	snapshots := h.GetSnapshots()
	if snapshots[0].UserText != strings.Repeat("x", MaxSummaryTextLength)+"..." {
		t.Errorf("userText = %q", snapshots[0].UserText)
	}
}

func TestRewindPreservesBranches(t *testing.T) {
	h, project := newTestHistory(t)
	h.maxSnapshots = 2
	file := filepath.Join(project, "a")
	h.TrackEdit(file)
	for i := range 2 {
		if err := os.WriteFile(file, []byte(fmt.Sprint(i)), 0600); err != nil {
			t.Fatal(err)
		}
		if err := h.MakeSnapshot(fmt.Sprint(i), "test"); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.MakeSnapshot("more", "test"); err == nil {
		t.Fatal("checkpoint limit ignored")
	}
	if _, err := h.Rewind("unknown"); err == nil {
		t.Fatal("unknown checkpoint accepted")
	}
	for i, snap := range h.GetSnapshots() {
		if _, err := h.Rewind(snap.ID); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(file); err != nil || string(data) != fmt.Sprint(i) {
			t.Fatal(string(data), err)
		}
	}
	if len(h.GetSnapshots()) != 2 {
		t.Fatal("rewind discarded checkpoints")
	}
}

func TestAbsentBackupDeletesOnRewind(t *testing.T) {
	h, project := newTestHistory(t)
	file := filepath.Join(project, "gone.txt")
	// Track while the file exists, snapshot after it disappears.
	h.TrackEdit(file)
	if err := os.WriteFile(file, []byte("here"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.MakeSnapshot("entry-0", "with file")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	h.MakeSnapshot("entry-1", "without file")
	if err := os.WriteFile(file, []byte("recreated"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Rewind to the snapshot where the file was absent.
	changed, err := h.Rewind(h.GetSnapshots()[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("absent backup must delete the recreated file")
	}
	if len(changed) != 1 {
		t.Errorf("changed = %v", changed)
	}
}
