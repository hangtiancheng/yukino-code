package session

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/process_info"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

const (
	sessionLeaseVersion = 1
	leaseSuffix         = ".leases"
	leaseMaxBytes       = 4096
	leaseFileExtension  = ".json"
	maintenanceSuffix   = ".maintenance-"
	maintenanceMaxFiles = 10000
	maintenanceMaxBytes = 256 << 20
)

var (
	sessionStorageUnsafe  = errors.New("Session storage refuses links, hardlinks, foreign owners, special files, or path escape.")
	sessionStorageChanged = errors.New("Session storage source was replaced or changed.")
	sessionLeaseInvalid   = errors.New("Session lease ownership cannot be verified.")
	sessionLeaseActive    = errors.New("Session has an active process lease.")
	maintenanceConfirmErr = errors.New("Session maintenance requires explicit confirmation of this exact plan.")
	maintenanceStaleErr   = errors.New("Session maintenance plan is stale or altered.")
	maintenanceUnknownErr = errors.New("Session maintenance cannot prove exclusive ownership or complete references.")
	maintenanceReferenced = errors.New("Session or artifacts are referenced by another session; sources are preserved.")
	maintenanceLimitErr   = errors.New("Session maintenance inspection limit exceeded.")
	leaseTokenRe          = sha256Re
	leasePendingRe        = regexp.MustCompile(`^([1-9][0-9]*)-([a-f0-9]{64})\.pending$`)
	validLeaseKinds       = map[string]bool{"foreground": true, "background": true, "vm": true, "warming": true}
)

type StorageTarget struct {
	Cwd       string
	SessionID string
}

type StorageIdentity struct {
	Cwd            string
	SessionID      string
	StorageRoot    string
	ProjectKey     string
	TranscriptPath string
}

type StorageFingerprint struct {
	Path     string  `json:"path"`
	Kind     string  `json:"kind"`
	Device   string  `json:"device"`
	Inode    string  `json:"inode"`
	Size     int64   `json:"size"`
	Modified string  `json:"modified"`
	Born     string  `json:"born"`
	SHA256   *string `json:"sha256"`
}

func SessionStorageIdentity(target StorageTarget) (StorageIdentity, error) {
	cwd, err := utils.CanonicalPath(target.Cwd, 0)
	if err != nil {
		return StorageIdentity{}, err
	}
	if !storage.SessionIDRe.MatchString(target.SessionID) || len(target.SessionID) > 128 {
		return StorageIdentity{}, errors.New(storage.InvalidSessionIDError)
	}
	lockPath := SessionFilePath(cwd, target.SessionID)
	if lockPath == "" {
		return StorageIdentity{}, errors.New(storage.InvalidSessionIDError)
	}
	rawRoot := storage.GetYukinoDir()
	rel, err := filepath.Rel(rawRoot, lockPath)
	if err != nil {
		return StorageIdentity{}, err
	}
	projectKey, err := storage.ProjectKey(cwd)
	if err != nil {
		return StorageIdentity{}, err
	}
	storageRoot := canonicalStorageRoot()
	return StorageIdentity{
		Cwd:            cwd,
		SessionID:      target.SessionID,
		StorageRoot:    storageRoot,
		ProjectKey:     projectKey,
		TranscriptPath: filepath.Join(storageRoot, rel),
	}, nil
}

func ownedStat(info os.FileInfo, d statDetails) error {
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() && !info.IsDir() ||
		info.Mode().IsRegular() && d.nlink != 1 || enforceOwner && d.uid != uint32(os.Getuid()) {
		return sessionStorageUnsafe
	}
	return nil
}

func AssertSessionStoragePath(root, path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !utils.IsPathWithin(root, path) {
		return sessionStorageUnsafe
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return sessionStorageUnsafe
	}
	var parts []string
	for _, p := range strings.Split(rel, string(filepath.Separator)) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	current := root
	for i := -1; i < len(parts); i++ {
		if i >= 0 {
			current = filepath.Join(current, parts[i])
		}
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := ownedStat(info, detailsOf(info)); err != nil {
			return err
		}
		if i < len(parts)-1 && !info.IsDir() {
			return sessionStorageUnsafe
		}
	}
	return nil
}

func fingerprintOf(path string, info os.FileInfo, sha *string) StorageFingerprint {
	d := detailsOf(info)
	kind := "file"
	size := info.Size()
	modified := strconv.FormatInt(d.mtimeNs, 10)
	if info.IsDir() {
		kind = "directory"
		size = 0
		modified = ""
	}
	return StorageFingerprint{
		Path:     path,
		Kind:     kind,
		Device:   strconv.FormatUint(d.dev, 10),
		Inode:    strconv.FormatUint(d.ino, 10),
		Size:     size,
		Modified: modified,
		Born:     strconv.FormatInt(d.birthNs, 10),
		SHA256:   sha,
	}
}

func inspectStoragePath(root, path string, maxBytes int64) (*StorageFingerprint, []byte, error) {
	if err := AssertSessionStoragePath(root, path); err != nil {
		return nil, nil, err
	}
	named, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if named.IsDir() {
		fp := fingerprintOf(path, named, nil)
		return &fp, nil, nil
	}
	if named.Size() > maxBytes {
		return nil, nil, sessionStorageUnsafe
	}
	f, err := openNoFollow(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	beforeInfo, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	before := detailsOf(beforeInfo)
	if err := ownedStat(beforeInfo, before); err != nil {
		return nil, nil, err
	}
	if !beforeInfo.Mode().IsRegular() || beforeInfo.Size() > maxBytes {
		return nil, nil, sessionStorageUnsafe
	}
	data := make([]byte, beforeInfo.Size())
	if _, err := readFull(f, data); err != nil {
		return nil, nil, sessionStorageChanged
	}
	afterInfo, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	after := detailsOf(afterInfo)
	current, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if err := AssertSessionStoragePath(root, path); err != nil {
		return nil, nil, err
	}
	namedDetails := detailsOf(named)
	currentDetails := detailsOf(current)
	if before.dev != namedDetails.dev || before.ino != namedDetails.ino ||
		before.dev != currentDetails.dev || before.ino != currentDetails.ino ||
		beforeInfo.Size() != afterInfo.Size() || before.mtimeNs != after.mtimeNs || before.ctimeNs != after.ctimeNs ||
		after.nlink != 1 || currentDetails.nlink != 1 || current.Mode()&os.ModeSymlink != 0 || int64(len(data)) != beforeInfo.Size() {
		return nil, nil, sessionStorageChanged
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	fp := fingerprintOf(path, afterInfo, &sha)
	return &fp, data, nil
}

func WithSessionStorageLock(target StorageTarget, fn func(StorageIdentity) error) error {
	identity, err := SessionStorageIdentity(target)
	if err != nil {
		return err
	}
	if err := AssertSessionStoragePath(identity.StorageRoot, identity.TranscriptPath); err != nil {
		return err
	}
	if err := AssertSessionStoragePath(identity.StorageRoot, identity.TranscriptPath+".lock"); err != nil {
		return err
	}
	return storage.WithFileSyncLock(identity.TranscriptPath, func() error {
		if err := AssertSessionStoragePath(identity.StorageRoot, identity.TranscriptPath); err != nil {
			return err
		}
		return fn(identity)
	})
}

type RunLease struct {
	Version    int    `json:"version"`
	Cwd        string `json:"cwd"`
	ProjectKey string `json:"projectKey"`
	SessionID  string `json:"sessionId"`
	OwnerToken string `json:"ownerToken"`
	PID        int    `json:"pid"`
	Kind       string `json:"kind"`
	CreatedAt  int64  `json:"createdAt"`
}

func (l RunLease) validate() error {
	if l.Version != sessionLeaseVersion || l.Cwd == "" || !sha256Re.MatchString(l.ProjectKey) ||
		!storage.SessionIDRe.MatchString(l.SessionID) || len(l.SessionID) > 128 ||
		!leaseTokenRe.MatchString(l.OwnerToken) || l.PID <= 0 || !validLeaseKinds[l.Kind] || l.CreatedAt < 0 {
		return sessionLeaseInvalid
	}
	return nil
}

func processAlive(pid int) bool {
	_, err := process_info.Probe(pid)
	return !errors.Is(err, os.ErrProcessDone)
}

func leaseDirectory(identity StorageIdentity) string {
	return identity.TranscriptPath + leaseSuffix
}

func readLease(identity StorageIdentity, path string) (RunLease, error) {
	fp, data, err := inspectStoragePath(identity.StorageRoot, path, leaseMaxBytes)
	if err != nil {
		return RunLease{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return RunLease{}, err
	}
	if fp == nil || data == nil || !info.Mode().IsRegular() || enforceOwner && info.Mode().Perm()&0o077 != 0 {
		return RunLease{}, sessionLeaseInvalid
	}
	var lease RunLease
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&lease) != nil || lease.validate() != nil {
		return RunLease{}, sessionLeaseInvalid
	}
	if lease.Cwd != identity.Cwd || lease.ProjectKey != identity.ProjectKey || lease.SessionID != identity.SessionID ||
		filepath.Base(path) != lease.OwnerToken+leaseFileExtension {
		return RunLease{}, sessionLeaseInvalid
	}
	return lease, nil
}

func fingerprintEqual(a, b *StorageFingerprint) bool {
	if a == nil || b == nil {
		return a == b
	}
	ab, err := json.Marshal(a)
	if err != nil {
		return false
	}
	bb, err := json.Marshal(b)
	if err != nil {
		return false
	}
	return bytes.Equal(ab, bb)
}

func inspectRunLeasesUnderLock(identity StorageIdentity) ([]RunLease, error) {
	directory := leaseDirectory(identity)
	if err := AssertSessionStoragePath(identity.StorageRoot, directory); err != nil {
		return nil, err
	}
	info, err := os.Lstat(directory)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || enforceOwner && info.Mode().Perm()&0o077 != 0 {
		return nil, sessionLeaseInvalid
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	var active []RunLease
	for _, name := range names {
		path := filepath.Join(directory, name)
		if pending := leasePendingRe.FindStringSubmatch(name); pending != nil {
			fp, data, err := inspectStoragePath(identity.StorageRoot, path, leaseMaxBytes)
			if err != nil {
				return nil, err
			}
			pid, convErr := strconv.Atoi(pending[1])
			if fp == nil || data == nil || convErr != nil {
				return nil, sessionLeaseInvalid
			}
			if processAlive(pid) {
				return nil, sessionLeaseActive
			}
			current, _, err := inspectStoragePath(identity.StorageRoot, path, leaseMaxBytes)
			if err != nil {
				return nil, err
			}
			if !fingerprintEqual(fp, current) || processAlive(pid) {
				return nil, sessionLeaseInvalid
			}
			if err := os.Remove(path); err != nil {
				return nil, err
			}
			continue
		}
		lease, err := readLease(identity, path)
		if err != nil {
			return nil, err
		}
		if processAlive(lease.PID) {
			active = append(active, lease)
			continue
		}
		current, err := readLease(identity, path)
		if err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(current, lease) || processAlive(current.PID) {
			return nil, sessionLeaseInvalid
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	return active, nil
}

func assertNoRunLeasesUnderLock(identity StorageIdentity) error {
	active, err := inspectRunLeasesUnderLock(identity)
	if err != nil {
		return err
	}
	if len(active) > 0 {
		return sessionLeaseActive
	}
	return nil
}

func InspectRunLeases(target StorageTarget) ([]RunLease, error) {
	var active []RunLease
	err := WithSessionStorageLock(target, func(identity StorageIdentity) error {
		var err error
		active, err = inspectRunLeasesUnderLock(identity)
		return err
	})
	return active, err
}

func AssertNoRunLeases(target StorageTarget) error {
	active, err := InspectRunLeases(target)
	if err != nil {
		return err
	}
	if len(active) > 0 {
		return sessionLeaseActive
	}
	return nil
}

type LeaseHandle struct {
	Lease    RunLease
	identity StorageIdentity
	path     string
	mu       sync.Mutex
	released bool
}

func randomToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

func AcquireRunLease(target StorageTarget, kind string) (*LeaseHandle, error) {
	if !validLeaseKinds[kind] {
		return nil, sessionLeaseInvalid
	}
	var handle *LeaseHandle
	err := WithSessionStorageLock(target, func(identity StorageIdentity) error {
		var sessionID string
		err := storage.Read(func(tx *sql.Tx) error {
			err := tx.QueryRow("SELECT sessionId FROM sessions WHERE key=?", identity.TranscriptPath).Scan(&sessionID)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrSessionNotFound
			}
			return err
		})
		if err != nil {
			return err
		}
		if sessionID != identity.SessionID {
			return ErrSessionNotFound
		}
		if _, err := inspectRunLeasesUnderLock(identity); err != nil {
			return err
		}
		lease := RunLease{
			Version:    sessionLeaseVersion,
			Cwd:        identity.Cwd,
			ProjectKey: identity.ProjectKey,
			SessionID:  identity.SessionID,
			OwnerToken: randomToken(),
			PID:        os.Getpid(),
			Kind:       kind,
			CreatedAt:  time.Now().UnixMilli(),
		}
		directory := leaseDirectory(identity)
		if err := storage.MkdirPrivateSync(directory); err != nil {
			return err
		}
		if err := AssertSessionStoragePath(identity.StorageRoot, directory); err != nil {
			return err
		}
		path := filepath.Join(directory, lease.OwnerToken+leaseFileExtension)
		pending := filepath.Join(directory, fmt.Sprintf("%d-%s.pending", os.Getpid(), lease.OwnerToken))
		blob, err := json.Marshal(lease)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(pending, os.O_WRONLY|os.O_CREATE|os.O_EXCL|noFollowFlag, 0o600)
		if err != nil {
			return err
		}
		_, writeErr := f.Write(blob)
		syncErr := f.Sync()
		closeErr := f.Close()
		if writeErr != nil || syncErr != nil || closeErr != nil {
			_ = os.Remove(pending)
			return errors.Join(writeErr, syncErr, closeErr)
		}
		if err := os.Rename(pending, path); err != nil {
			if AssertSessionStoragePath(identity.StorageRoot, pending) == nil {
				_ = os.Remove(pending)
			}
			return err
		}
		handle = &LeaseHandle{Lease: lease, identity: identity, path: path}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return handle, nil
}

func (h *LeaseHandle) Release() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.released {
		return nil
	}
	err := WithSessionStorageLock(StorageTarget{Cwd: h.identity.Cwd, SessionID: h.identity.SessionID}, func(current StorageIdentity) error {
		if err := AssertSessionStoragePath(current.StorageRoot, h.path); err != nil {
			return err
		}
		if _, err := os.Lstat(h.path); os.IsNotExist(err) {
			return nil
		} else if err != nil {
			return err
		}
		recorded, err := readLease(current, h.path)
		if err != nil {
			return err
		}
		if recorded.OwnerToken != h.Lease.OwnerToken || recorded.PID != os.Getpid() {
			return sessionLeaseInvalid
		}
		return os.Remove(h.path)
	})
	if err != nil {
		return err
	}
	h.released = true
	return nil
}
