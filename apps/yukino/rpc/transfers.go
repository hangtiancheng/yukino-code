package rpc

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

type ExportOptions struct {
	Scope  string
	Format string
	Redact bool
}

// TransferSession is the session surface bounded transfers need. ExportStream
// produces the portable export bytes; ImportStream consumes a verified import.
type TransferSession interface {
	SessionID() string
	Cwd() string
	Revision() int
	IsDisposed() bool
	ExportStream(opts ExportOptions, ctx context.Context) (io.ReadCloser, error)
	ImportStream(r io.Reader, cwd string, ctx context.Context) error
}

type transfer struct {
	id                string
	sessionID         string
	revision          int
	kind              string
	cwd               string
	size              int
	offset            int
	sha256            string
	hash              hash.Hash
	directory         string
	directoryIdentity fileIdentity
	path              string
	file              *os.File
	identity          fileIdentity
	cancel            context.CancelFunc
	ctx               context.Context
	expiresAt         int64
	timer             *time.Timer
	operation         sync.Mutex
	closed            bool
}

// Transfers is host-owned pull/push storage for >1 MiB session export/import.
// No client path is ever used for temporary files or cleanup.
type Transfers struct {
	session   TransferSession
	ctx       context.Context
	mu        sync.Mutex
	transfers map[string]*transfer
	closing   bool
}

func NewTransfers(session TransferSession, ctx context.Context) *Transfers {
	return &Transfers{session: session, ctx: ctx, transfers: map[string]*transfer{}}
}

func checksum(bytes []byte) string {
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:])
}

func (t *Transfers) create(kind string, size int, sha string, cwd string) (*transfer, error) {
	if err := t.ctx.Err(); err != nil {
		return nil, err
	}
	if t.closing || t.session.IsDisposed() {
		return nil, errors.New("RPC transfers closed")
	}
	if len(t.transfers) >= TransferLimit {
		return nil, errors.New("RPC concurrent transfer limit exceeded")
	}
	tmpRoot, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return nil, err
	}
	directory, err := os.MkdirTemp(tmpRoot, TransferTempPrefix)
	if err != nil {
		return nil, err
	}
	directoryIdentity, err := statIdentity(directory)
	if err != nil {
		_ = os.Remove(directory)
		return nil, err
	}
	id := uuid.NewString()
	path := filepath.Join(directory, id)
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL|noFollowFlag, 0o600)
	if err != nil {
		_ = os.Remove(directory)
		return nil, err
	}
	identity, err := fdIdentity(file)
	if err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		_ = os.Remove(directory)
		return nil, err
	}
	ctx, cancel := context.WithCancel(t.ctx)
	tr := &transfer{
		id: id, kind: kind, size: size, sha256: sha, cwd: cwd,
		sessionID: t.session.SessionID(), revision: t.session.Revision(),
		hash: sha256.New(), directory: directory, directoryIdentity: directoryIdentity,
		path: path, file: file, identity: identity, ctx: ctx, cancel: cancel,
		expiresAt: time.Now().UnixMilli() + TransferTTLMs,
	}
	tr.timer = time.AfterFunc(TransferTTLMs*time.Millisecond, func() { _ = t.cancelOwned(tr) })
	t.transfers[id] = tr
	return tr, nil
}

func (t *Transfers) descriptor(tr *transfer) map[string]any {
	return map[string]any{
		"transferId": tr.id, "sessionId": tr.sessionID, "revision": tr.revision,
		"size": tr.size, "sha256": tr.sha256, "chunkBytes": TransferChunkBytes, "expiresAt": tr.expiresAt,
	}
}

func (t *Transfers) assertFile(tr *transfer) error {
	dirInfo, err := os.Lstat(tr.directory)
	if err != nil {
		return err
	}
	dirID, err := statIdentity(tr.directory)
	if err != nil {
		return err
	}
	realDir, err := filepath.EvalSymlinks(tr.directory)
	if err != nil {
		return err
	}
	namedInfo, err := os.Lstat(tr.path)
	if err != nil {
		return err
	}
	namedID, err := statIdentity(tr.path)
	if err != nil {
		return err
	}
	openedID, err := fdIdentity(tr.file)
	if err != nil {
		return err
	}
	if !dirInfo.IsDir() || dirInfo.Mode()&os.ModeSymlink != 0 || !sameIdentity(dirID, tr.directoryIdentity) || realDir != tr.directory ||
		!namedInfo.Mode().IsRegular() || namedInfo.Mode()&os.ModeSymlink != 0 || namedID != tr.identity || openedID != tr.identity {
		return errors.New("Unsafe RPC transfer file replacement or modification")
	}
	return nil
}

func (t *Transfers) assertCurrent(tr *transfer) error {
	if err := t.ctx.Err(); err != nil {
		return err
	}
	if err := tr.ctx.Err(); err != nil {
		return err
	}
	if tr.closed || t.session.IsDisposed() || time.Now().UnixMilli() >= tr.expiresAt ||
		t.session.SessionID() != tr.sessionID || t.session.Revision() != tr.revision {
		return errors.New("RPC transfer expired or session revision changed")
	}
	return t.assertFile(tr)
}

func (t *Transfers) lookup(binding map[string]any) (*transfer, error) {
	id, _ := binding["transferId"].(string)
	sessionID, _ := binding["sessionId"].(string)
	revision := int(binding["revision"].(float64))
	t.mu.Lock()
	tr := t.transfers[id]
	t.mu.Unlock()
	if tr == nil || tr.sessionID != sessionID || tr.revision != revision {
		return nil, errors.New("Unknown or incorrectly bound RPC transfer")
	}
	return tr, nil
}

func (t *Transfers) run(tr *transfer, work func() (any, error)) (any, error) {
	if !tr.operation.TryLock() {
		return nil, errors.New("RPC transfer operation already pending")
	}
	defer tr.operation.Unlock()
	if err := t.assertCurrent(tr); err != nil {
		t.cleanup(tr)
		return nil, err
	}
	return work()
}

func (t *Transfers) write(tr *transfer, bytes []byte, offset int) error {
	if err := t.assertFile(tr); err != nil {
		return err
	}
	if _, err := tr.file.WriteAt(bytes, int64(offset)); err != nil {
		return err
	}
	identity, err := fdIdentity(tr.file)
	if err != nil {
		return err
	}
	tr.identity = identity
	tr.hash.Write(bytes)
	return nil
}

func (t *Transfers) BeginExport(args map[string]any) (any, error) {
	opts := ExportOptions{Scope: strDefault(args["scope"], "active"), Format: strDefault(args["format"], "jsonl"), Redact: args["redact"] != false}
	t.mu.Lock()
	tr, err := t.create("export", 0, "", t.session.Cwd())
	t.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return t.run(tr, func() (any, error) {
		stream, err := t.session.ExportStream(opts, tr.ctx)
		if err != nil {
			t.cleanup(tr)
			return nil, err
		}
		defer stream.Close()
		buf := make([]byte, TransferChunkBytes)
		for {
			if err := t.assertCurrent(tr); err != nil {
				t.cleanup(tr)
				return nil, err
			}
			n, readErr := stream.Read(buf)
			if n > 0 {
				if n > TransferChunkBytes || tr.size+n > TransferMaxBytes {
					t.cleanup(tr)
					return nil, errors.New("RPC transfer byte quota exceeded")
				}
				chunk := buf[:n]
				if err := t.write(tr, chunk, tr.size); err != nil {
					t.cleanup(tr)
					return nil, err
				}
				tr.size += n
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				t.cleanup(tr)
				return nil, readErr
			}
		}
		if err := tr.file.Sync(); err != nil {
			t.cleanup(tr)
			return nil, err
		}
		identity, err := fdIdentity(tr.file)
		if err != nil {
			t.cleanup(tr)
			return nil, err
		}
		tr.identity = identity
		tr.sha256 = hex.EncodeToString(tr.hash.Sum(nil))
		if err := t.assertCurrent(tr); err != nil {
			t.cleanup(tr)
			return nil, err
		}
		return t.descriptor(tr), nil
	})
}

func (t *Transfers) BeginImport(args map[string]any) (any, error) {
	size := int(args["size"].(float64))
	sha, _ := args["sha256"].(string)
	cwd := t.session.Cwd()
	if c, ok := args["cwd"].(string); ok && c != "" {
		cwd = c
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	tr, err := t.create("import", size, sha, cwd)
	if err != nil {
		return nil, err
	}
	return t.descriptor(tr), nil
}

func (t *Transfers) Read(args map[string]any) (any, error) {
	tr, err := t.lookup(args)
	if err != nil {
		return nil, err
	}
	offset := int(args["offset"].(float64))
	length := int(args["length"].(float64))
	return t.run(tr, func() (any, error) {
		if tr.kind != "export" || offset != tr.offset || tr.offset >= tr.size {
			return nil, errors.New("RPC transfer read kind or offset mismatch")
		}
		if length > tr.size-tr.offset {
			length = tr.size - tr.offset
		}
		buf := make([]byte, length)
		n, err := tr.file.ReadAt(buf, int64(tr.offset))
		if err != nil && err != io.EOF {
			return nil, err
		}
		if n != length {
			return nil, errors.New("Incomplete RPC transfer file")
		}
		if err := t.assertCurrent(tr); err != nil {
			return nil, err
		}
		tr.offset += n
		return map[string]any{
			"offset": offset, "length": n, "data": base64.StdEncoding.EncodeToString(buf),
			"sha256": checksum(buf), "eof": tr.offset == tr.size,
		}, nil
	})
}

func (t *Transfers) WriteChunk(args map[string]any) (any, error) {
	tr, err := t.lookup(args)
	if err != nil {
		return nil, err
	}
	offset := int(args["offset"].(float64))
	length := int(args["length"].(float64))
	data, _ := args["data"].(string)
	sha, _ := args["sha256"].(string)
	return t.run(tr, func() (any, error) {
		if tr.kind != "import" || offset != tr.offset || tr.offset+length > tr.size {
			return nil, errors.New("RPC transfer write kind, offset or quota mismatch")
		}
		bytes, err := base64.StdEncoding.DecodeString(data)
		if err != nil || len(bytes) != length || base64.StdEncoding.EncodeToString(bytes) != data || checksum(bytes) != sha {
			return nil, errors.New("RPC transfer chunk encoding or checksum mismatch")
		}
		if err := t.write(tr, bytes, tr.offset); err != nil {
			return nil, err
		}
		tr.offset += len(bytes)
		return map[string]any{"offset": tr.offset}, nil
	})
}

func (t *Transfers) Finish(args map[string]any) (any, error) {
	tr, err := t.lookup(args)
	if err != nil {
		return nil, err
	}
	return t.run(tr, func() (any, error) {
		defer t.cleanup(tr)
		if tr.offset != tr.size {
			return nil, errors.New("RPC transfer is incomplete")
		}
		if tr.kind == "import" {
			if hex.EncodeToString(tr.hash.Sum(nil)) != tr.sha256 {
				return nil, errors.New("RPC transfer checksum mismatch")
			}
			if err := tr.file.Sync(); err != nil {
				return nil, err
			}
			if _, err := tr.file.Seek(0, io.SeekStart); err != nil {
				return nil, err
			}
			if err := t.session.ImportStream(io.LimitReader(tr.file, int64(tr.size)), tr.cwd, tr.ctx); err != nil {
				return nil, err
			}
		}
		return map[string]any{"completed": true, "sessionId": t.session.SessionID()}, nil
	})
}

func (t *Transfers) Cancel(args map[string]any) (any, error) {
	id, _ := args["transferId"].(string)
	sessionID, _ := args["sessionId"].(string)
	revision := int(args["revision"].(float64))
	t.mu.Lock()
	tr := t.transfers[id]
	t.mu.Unlock()
	if tr == nil || tr.sessionID != sessionID || tr.revision != revision {
		return nil, errors.New("Unknown or incorrectly bound RPC transfer")
	}
	if err := t.cancelOwned(tr); err != nil {
		return nil, err
	}
	return map[string]any{"cancelled": true}, nil
}

func (t *Transfers) cleanup(tr *transfer) {
	if tr.closed {
		return
	}
	tr.closed = true
	tr.cancel()
	tr.timer.Stop()
	t.mu.Lock()
	delete(t.transfers, tr.id)
	t.mu.Unlock()
	if err := t.assertFile(tr); err == nil {
		_ = os.Remove(tr.path)
		_ = os.Remove(tr.directory)
	}
	_ = tr.file.Close()
}

func (t *Transfers) cancelOwned(tr *transfer) error {
	tr.cancel()
	tr.operation.Lock()
	defer tr.operation.Unlock()
	t.cleanup(tr)
	return nil
}

func (t *Transfers) Invalidate() {
	t.mu.Lock()
	all := make([]*transfer, 0, len(t.transfers))
	for _, tr := range t.transfers {
		all = append(all, tr)
	}
	t.mu.Unlock()
	for _, tr := range all {
		_ = t.cancelOwned(tr)
	}
}

func (t *Transfers) Dispose() {
	t.mu.Lock()
	t.closing = true
	t.mu.Unlock()
	t.Invalidate()
}

func strDefault(value any, def string) string {
	if s, ok := value.(string); ok && s != "" {
		return s
	}
	return def
}
