package file_history

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/parallel"

	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

const (
	FileHistoryDirName    = "file-history"
	SnapshotsFileName     = "snapshots"
	PersistedStateVersion = 3

	MaxSnapshots         = 10000
	MaxSummaryTextLength = 60
)

var log = logger.CreateChildLogger("file-history")

// Backup is the discriminated per-file backup state of a snapshot.
type Backup struct {
	State      string `json:"state"` // existing | absent | unavailable
	BackupPath string `json:"backupPath,omitempty"`
	Time       string `json:"time"`
}

type Snapshot struct {
	ID        string            `json:"id"`
	EntryID   string            `json:"entryId"`
	UserText  string            `json:"userText"`
	Backups   map[string]Backup `json:"backups"`
	Timestamp string            `json:"timestamp"`
}

// FileBaseline captures the file state immediately before its first edit in
// this history branch.
type FileBaseline struct {
	State      string `json:"state"` // existing | absent | unavailable
	BackupPath string `json:"backupPath,omitempty"`
}

type PersistedState struct {
	Version         int                     `json:"version"`
	TrackedFiles    []string                `json:"trackedFiles"`
	Snapshots       []Snapshot              `json:"snapshots"`
	Baselines       map[string]FileBaseline `json:"baselines"`
	NextSnapshotSeq int                     `json:"nextSnapshotSeq"`
}

// FileHistoryDir is the single source of truth for a session's file-history
// directory layout.
func FileHistoryDir(sessionID string) (string, error) {
	return storage.SessionPath(sessionID, FileHistoryDirName)
}

func filePathHash(filePath string) string {
	sum := sha256.Sum256([]byte(filePath))
	return fmt.Sprintf("%x", sum[:])[:16]
}

func getBackupName(filePath string, snapshotIndex int) string {
	return fmt.Sprintf("%s@s%d", filePathHash(filePath), snapshotIndex)
}

func getBaselineBackupName(filePath string) string {
	return filePathHash(filePath) + "@baseline"
}

func isoNow() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000") + "Z"
}

// History mirrors FileHistory: every operation reloads the persisted state
// under the file lock, so concurrent processes observe each other.
type History struct {
	sessionID    string
	maxSnapshots int
	sessionDir   string
	statePath    string

	trackedFiles    map[string]bool
	baselines       map[string]FileBaseline
	snapshots       []Snapshot
	nextSnapshotSeq int
}

// New mirrors the reference constructor: an invalid session ID throws, so
// callers never receive a half-initialized history.
func New(sessionID string) *History {
	dir, err := FileHistoryDir(sessionID)
	if err != nil {
		panic(err)
	}
	if err := storage.MkdirPrivateSync(dir); err != nil {
		panic(err)
	}
	return &History{
		sessionDir: dir, sessionID: sessionID, maxSnapshots: MaxSnapshots,
		statePath: filepath.Join(dir, SnapshotsFileName),
	}
}

// TrackEdit registers a file immediately before its first edit. Its original
// content, absence, or an unavailable read is captured once so rewind can
// safely cross the point where tracking began.
func (h *History) TrackEdit(path string) {
	err := storage.WithFileSyncLock(h.statePath, func() error {
		if err := h.loadUnlocked(); err != nil {
			return err
		}
		filePath := path
		if abs, err := filepath.Abs(path); err == nil {
			filePath = abs
		}
		if h.trackedFiles[filePath] {
			return nil
		}

		h.baselines[filePath] = h.captureBaseline(filePath)
		h.trackedFiles[filePath] = true
		return h.saveUnlocked()
	})
	if err != nil {
		log.Error(map[string]any{"err": err}, "file-history tracking failed")
	}
}

func (h *History) captureBaseline(filePath string) FileBaseline {
	content, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return FileBaseline{State: "absent"}
		}
		return FileBaseline{State: "unavailable"}
	}
	backupPath := filepath.Join(h.sessionDir, getBaselineBackupName(filePath))
	if err := storage.WritePrivateFileSync(backupPath, content, os.O_WRONLY|os.O_CREATE|os.O_TRUNC); err != nil {
		log.Error(map[string]any{"err": err}, "file-history baseline capture failed")
		return FileBaseline{State: "unavailable"}
	}
	return FileBaseline{State: "existing", BackupPath: backupPath}
}

func (h *History) MakeSnapshot(entryID, userText string) error {
	return storage.WithFileSyncLock(h.statePath, func() error {
		if err := h.loadUnlocked(); err != nil {
			return err
		}
		if entryID == "" {
			return errors.New("checkpoint requires a session entry ID")
		}
		if slices.ContainsFunc(h.snapshots, func(s Snapshot) bool { return s.EntryID == entryID }) {
			return nil
		}
		if len(h.snapshots) >= h.maxSnapshots {
			return errors.New("file history checkpoint limit reached")
		}
		text := userText
		if runes := []rune(text); len(runes) > MaxSummaryTextLength {
			text = string(runes[:MaxSummaryTextLength]) + "..."
		}
		now := isoNow()
		snapshotIndex := h.nextSnapshotSeq
		h.nextSnapshotSeq++
		paths := make([]string, 0, len(h.trackedFiles))
		for path := range h.trackedFiles {
			paths = append(paths, path)
		}
		captures := make([]Backup, len(paths))
		parallel.For(len(paths), func(i int) {
			path := paths[i]
			backupPath := filepath.Join(h.sessionDir, getBackupName(path, snapshotIndex))
			captures[i] = Backup{State: "unavailable", Time: now}
			data, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				captures[i].State = "absent"
				return
			}
			if err == nil {
				err = storage.WritePrivateFileSync(backupPath, data, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
			}
			if err != nil {
				log.Error(map[string]any{"err": err}, "file-history backup failed")
				return
			}
			captures[i] = Backup{State: "existing", BackupPath: backupPath, Time: now}
		})
		backups := make(map[string]Backup, len(paths))
		for i, path := range paths {
			backups[path] = captures[i]
		}
		snapshot := Snapshot{
			ID:        uuid.NewString(),
			EntryID:   entryID,
			UserText:  text,
			Backups:   backups,
			Timestamp: now,
		}
		h.snapshots = append(h.snapshots, snapshot)

		return h.saveUnlocked()
	})
}

func (h *History) Rewind(snapshotID string) ([]string, error) {
	var changed []string
	err := storage.WithFileSyncLock(h.statePath, func() error {
		if err := h.loadUnlocked(); err != nil {
			return err
		}
		index := slices.IndexFunc(h.snapshots, func(s Snapshot) bool { return s.ID == snapshotID })
		if index < 0 {
			return fmt.Errorf("unknown checkpoint snapshot: %s", snapshotID)
		}
		var rewindErr error
		changed, rewindErr = h.rewindUnlocked(h.snapshots[index])
		return rewindErr
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}

func (h *History) rewindUnlocked(target Snapshot) ([]string, error) {
	var changed []string
	for filePath := range h.trackedFiles {
		backup, ok := target.Backups[filePath]
		if !ok {
			base := h.baselines[filePath]
			backup = Backup{State: base.State, BackupPath: base.BackupPath}
		}
		restored, err := restoreBackup(filePath, backup)
		if err != nil {
			log.Error(map[string]any{"err": err}, "file-history restore failed")
			continue
		}
		if restored {
			changed = append(changed, filePath)
		}
	}
	sort.Strings(changed)
	return changed, nil
}

func restoreBackup(path string, b Backup) (bool, error) {
	switch b.State {
	case "absent":
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil || info.IsDir() {
			return false, err
		}
		err = os.Remove(path)
		return err == nil, err
	case "existing":
		data, err := storage.ReadPrivateFileSync(b.BackupPath)
		if err != nil {
			return false, err
		}
		current, err := os.ReadFile(path)
		if err == nil && bytes.Equal(current, data) {
			return false, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return false, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return false, err
		}
		err = os.WriteFile(path, data, 0644)
		return err == nil, err
	default:
		return false, nil
	}
}

func (h *History) GetSnapshots() []Snapshot {
	var out []Snapshot
	_ = storage.WithFileSyncLock(h.statePath, func() error {
		if err := h.loadUnlocked(); err != nil {
			return err
		}
		out = append([]Snapshot(nil), h.snapshots...)
		return nil
	})
	return out
}

func (h *History) HasSnapshots() bool {
	has := false
	_ = storage.WithFileSyncLock(h.statePath, func() error {
		if err := h.loadUnlocked(); err != nil {
			return err
		}
		has = len(h.snapshots) > 0
		return nil
	})
	return has
}

func (h *History) saveUnlocked() error {
	state := PersistedState{
		Version:         PersistedStateVersion,
		TrackedFiles:    make([]string, 0, len(h.trackedFiles)),
		Snapshots:       h.snapshots,
		Baselines:       h.baselines,
		NextSnapshotSeq: h.nextSnapshotSeq,
	}
	for filePath := range h.trackedFiles {
		state.TrackedFiles = append(state.TrackedFiles, filePath)
	}
	sort.Strings(state.TrackedFiles)
	if state.Snapshots == nil {
		state.Snapshots = []Snapshot{}
	}
	encoded, err := json.Marshal(state)
	if err == nil {
		err = storage.Write(func(tx *sql.Tx) error {
			_, err := tx.Exec("INSERT INTO file_history(sessionId,payload) VALUES(?,?) ON CONFLICT(sessionId) DO UPDATE SET payload=excluded.payload", h.sessionID, string(encoded))
			return err
		})
	}
	return err
}

func (h *History) loadUnlocked() error {
	h.trackedFiles = map[string]bool{}
	h.baselines = map[string]FileBaseline{}
	h.snapshots = nil
	h.nextSnapshotSeq = 0
	var raw []byte
	err := storage.Read(func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT payload FROM file_history WHERE sessionId=?", h.sessionID).Scan(&raw)
	})
	if errors.Is(err, sql.ErrNoRows) || err == nil && raw == nil {
		return nil
	}
	if err != nil {
		return err
	}
	var state PersistedState
	if err := json.Unmarshal(raw, &state); err != nil {
		return err
	}
	if state.Version != PersistedStateVersion || state.TrackedFiles == nil || state.Baselines == nil || state.Snapshots == nil || len(state.Snapshots) > MaxSnapshots || state.NextSnapshotSeq < len(state.Snapshots) {
		return errors.New("invalid file history")
	}
	seen := map[string]bool{}
	seenIDs := map[string]bool{}
	for index, snapshot := range state.Snapshots {
		_, err := time.Parse(time.RFC3339Nano, snapshot.Timestamp)
		if seen[snapshot.EntryID] || snapshot.EntryID == "" || seenIDs[snapshot.ID] || uuid.Validate(snapshot.ID) != nil || err != nil || snapshot.Backups == nil {
			return errors.New("invalid file history")
		}
		seen[snapshot.EntryID] = true
		seenIDs[snapshot.ID] = true
		for path, backup := range snapshot.Backups {
			if backup.State == "existing" && backup.BackupPath != filepath.Join(h.sessionDir, getBackupName(path, index)) {
				return errors.New("invalid file history backup")
			}
			switch backup.State {
			case "existing", "absent", "unavailable":
			default:
				return errors.New("invalid file history")
			}
		}
	}
	h.snapshots = state.Snapshots
	h.nextSnapshotSeq = state.NextSnapshotSeq
	for filePath, baseline := range state.Baselines {
		if baseline.State == "existing" && baseline.BackupPath != filepath.Join(h.sessionDir, getBaselineBackupName(filePath)) {
			return errors.New("invalid file history baseline")
		}
		switch baseline.State {
		case "existing", "absent", "unavailable":
			h.baselines[filePath] = baseline
		default:
			return errors.New("invalid file history")
		}
	}
	for _, path := range state.TrackedFiles {
		h.trackedFiles[path] = true
	}
	return nil
}
