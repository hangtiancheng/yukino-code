package session

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

const (
	maxRecordBytes         = 12 << 20
	maxStreamBytes         = 64 << 20
	maxRecords             = 50000
	maxArtifactBytes       = 8 << 20
	maxArtifactTotalBytes  = 32 << 20
	maxArtifacts           = 1024
	maxJSONDepth           = 64
	maxJSONReferences      = 200000
	maxSessionBytes        = 64 << 20
	maxStringBytes         = 1 << 20
	maxMetadataText        = 256
	maxSessionDepth        = 4096
	sessionFormat          = "yukino-session-tree"
	artifactURIPrefix      = "artifact://"
	spillDirName           = "tool-results"
	spillFileExtension     = ".txt"
	fileHistoryDirName     = "file-history"
	mcpResourceArtifactDir = "mcp-resources"
	transcriptFileName     = "transcript"
)

var (
	invalidRecord      = errors.New("invalid session record")
	ErrSessionNotFound = errors.New("Session does not exist.")
	errUnsupportedFmt  = errors.New("Unsupported session format. Linear/older transcripts are not supported; the original file has been preserved.")
	mimeTypeRe         = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9!#$&^_.+-]*/[a-z0-9][a-z0-9!#$&^_.+-]*$`)
	base64Re           = regexp.MustCompile(`^[A-Za-z0-9+/]*={0,2}$`)
	sha256Re           = regexp.MustCompile(`^[a-f0-9]{64}$`)
	identityRe         = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
)

// ConflictError reports a stale expected revision, mirroring SessionConflictError.
type ConflictError struct{ Expected, Actual int }

func (e *ConflictError) Error() string {
	return "Session revision conflict; refresh before retrying."
}

type record struct {
	Type                               string
	Revision                           int
	SessionID, Format                  string
	Version                            int
	EntryID, ParentID, LeafID          string
	Message                            Message
	Metadata                           *MetadataUpdate
	ArtifactID, MimeType, Data, SHA256 string
	Length                             int
	decoded                            []byte
}
type document struct {
	order      []string
	remaining  int
	state      pathState
	generation string
	metadata   Metadata
	revision   int
	entries    map[string]*record
	path       []string
	artifacts  map[string]*record
}

func transcriptKey(path string) (string, error) {
	if path == "" {
		return "", errors.New(storage.InvalidSessionIDError)
	}
	dir, err := utils.CanonicalPath(filepath.Dir(path), 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(path)), nil
}

func transcriptID(key string) string {
	if filepath.Base(key) == "transcript" && filepath.Base(filepath.Dir(filepath.Dir(key))) == storage.ArtifactsDirName {
		return filepath.Base(filepath.Dir(key))
	}
	return filepath.Base(key)
}

func readDocument(tx *sql.Tx, key string) (*document, error) {
	var id string
	var size int
	doc := &document{entries: map[string]*record{}, artifacts: map[string]*record{}}
	err := tx.QueryRow("SELECT generation,revision,size,sessionId FROM sessions WHERE key=?", key).Scan(&doc.generation, &doc.revision, &size, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if size > maxStreamBytes || doc.revision >= maxRecords || id != transcriptID(key) {
		return nil, invalidRecord
	}
	var leaf string
	next, total, artifactBytes := 0, 0, 0
	err = storage.Query(tx, "SELECT revision,CASE WHEN length(payload)<? THEN payload END FROM session_records WHERE key=? ORDER BY revision", func(rows *sql.Rows) error {
		var rev int
		var payload sql.RawBytes
		if err := rows.Scan(&rev, &payload); err != nil {
			return err
		}
		total += len(payload) + 1
		if rev != next || total > size || len(payload) == 0 || !utf8.Valid(payload) {
			return invalidRecord
		}
		next++
		var r record
		wire := struct {
			*record
			Message map[string]any `json:"message"`
		}{record: &r}
		if err := json.Unmarshal(payload, &wire); err != nil {
			return err
		}
		if r.Revision != rev {
			return invalidRecord
		}
		if rev == 0 {
			if r.Type != "session_header" || r.Format != "yukino-session-tree" || r.Version != 1 || r.SessionID != id {
				return invalidRecord
			}
			return nil
		}
		switch r.Type {
		case "message":
			message, err := messageFromFields(wire.Message, false)
			if err != nil {
				return err
			}
			r.Message = message
			if r.EntryID == "" || doc.entries[r.EntryID] != nil || r.ParentID != "" && doc.entries[r.ParentID] == nil || r.Message.Role == "" {
				return invalidRecord
			}
			doc.entries[r.EntryID] = &r
			doc.order = append(doc.order, r.EntryID)
		case "active_leaf":
			if r.LeafID != "" && doc.entries[r.LeafID] == nil {
				return invalidRecord
			}
			leaf = r.LeafID
		case "metadata":
			if r.Metadata == nil || r.Metadata.validate() != nil {
				return invalidRecord
			}
			if r.Metadata.Name != nil {
				doc.metadata.Name = *r.Metadata.Name
			}
			if r.Metadata.Tags != nil {
				doc.metadata.Tags = r.Metadata.Tags
			}
			if r.Metadata.Archived != nil {
				doc.metadata.Archived = *r.Metadata.Archived
			}
		case "label":
			if doc.entries[r.EntryID] == nil {
				return invalidRecord
			}
		case "artifact":
			raw, err := base64.StdEncoding.DecodeString(r.Data)
			artifactBytes += len(raw)
			if err != nil || len(doc.artifacts) >= 1024 || artifactBytes > 32<<20 || !storage.SessionIDRe.MatchString(r.ArtifactID) || len(r.ArtifactID) > 128 || len(raw) != r.Length || len(raw) > 8<<20 || fmt.Sprintf("%x", sha256.Sum256(raw)) != r.SHA256 || doc.artifacts[r.ArtifactID] != nil {
				return invalidRecord
			}
			r.decoded = raw
			doc.artifacts[r.ArtifactID] = &r
		default:
			return invalidRecord
		}
		return nil
	}, maxRecordBytes, key)
	if err != nil {
		return nil, err
	}
	if next != doc.revision+1 || total != size {
		return nil, invalidRecord
	}
	doc.state, err = doc.selectPath(leaf)
	return doc, err
}

func loadDocument(path string) (*document, error) {
	key, err := transcriptKey(path)
	if err != nil {
		return nil, err
	}
	var doc *document
	err = storage.Read(func(tx *sql.Tx) error {
		var err error
		doc, err = readDocument(tx, key)
		return err
	})
	return doc, err
}

type Entry struct {
	EntryID, ParentID string
	Revision          int
	Message           Message
}

// LoadSessionEntries returns messages from all branches in revision order.
func LoadSessionEntries(cwd, sessionID string) ([]Entry, error) {
	doc, err := loadDocument(SessionFilePath(cwd, sessionID))
	if err != nil || doc == nil {
		return nil, err
	}
	entries := make([]Entry, len(doc.order))
	for i, id := range doc.order {
		r := doc.entries[id]
		entries[i] = Entry{EntryID: id, ParentID: r.ParentID, Revision: r.Revision, Message: r.Message}
	}
	return entries, nil
}

func LoadTranscript(path string) ([]Message, error) {
	doc, err := loadDocument(path)
	if err != nil || doc == nil {
		return nil, err
	}
	doc.remaining = 32 << 20
	messages := make([]Message, 0, len(doc.path))
	for _, id := range doc.path {
		msg := doc.entries[id].Message
		if err := doc.hydrate(&msg); err != nil {
			return nil, err
		}
		messages = append(messages, msg)
	}
	return messages, nil
}

func CurrentRevision(cwd, id string) (int, error) {
	key, err := transcriptKey(SessionFilePath(cwd, id))
	if err != nil {
		return 0, err
	}
	var revision int
	err = storage.Read(func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT revision FROM sessions WHERE key=?", key).Scan(&revision)
	})
	return revision, err
}

func ActiveLeaf(path string) (string, error) {
	key, err := transcriptKey(path)
	if err != nil {
		return "", err
	}
	var id *string
	err = storage.Read(func(tx *sql.Tx) error {
		var err error
		id, err = lastLeaf(tx, key)
		return err
	})
	if id == nil {
		return "", err
	}
	return *id, err
}

func lastLeaf(tx *sql.Tx, key string) (*string, error) {
	var leaf *string
	err := tx.QueryRow("SELECT json_extract(CAST(payload AS TEXT),'$.leafId') FROM session_records WHERE key=? AND json_extract(CAST(payload AS TEXT),'$.type')='active_leaf' ORDER BY revision DESC LIMIT 1", key).Scan(&leaf)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return leaf, err
}

func (m *Manager) SelectLeaf(entryID string) error {
	return appendRecordExpected(SessionFilePath(m.Cwd, m.ID), m.Cwd, nil, &entryID, nil, m.Revision())
}

func SelectLeaf(path, entryID string) error { return appendRecord(path, "", nil, &entryID, nil) }

// Rewinds append a leaf selection. The old branch remains immutable.
func appendRecord(path, cwd string, messages []Message, rewind *string, metadata *MetadataUpdate) error {
	return appendRecordExpected(path, cwd, messages, rewind, metadata, -1)
}

// appendRecordExpected guards the append with an optimistic revision check when
// expected >= 0; -1 appends unconditionally.
func appendRecordExpected(path, cwd string, messages []Message, rewind *string, metadata *MetadataUpdate, expected int, artifacts ...*Artifact) error {
	key, err := transcriptKey(path)
	if err != nil {
		return err
	}
	id := transcriptID(key)
	if !storage.SessionIDRe.MatchString(id) || len(id) > 128 {
		return errors.New(storage.InvalidSessionIDError)
	}
	return storage.Write(func(tx *sql.Tx) error {
		now := time.Now().UnixMilli()
		var revision, size int
		var generation string
		var leaf *string
		var state pathState
		current, hit := cursors[key]
		delete(cursors, key)
		err := tx.QueryRow("SELECT revision,size,generation FROM sessions WHERE key=?", key).Scan(&revision, &size, &generation)
		if expected >= 0 {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrSessionNotFound
			}
			if err == nil && revision != expected {
				return &ConflictError{Expected: expected, Actual: revision}
			}
		}
		insert := func(v any) error {
			payload, err := json.Marshal(v)
			if err != nil {
				return err
			}
			size += len(payload) + 1
			if size > maxStreamBytes || len(payload) >= maxRecordBytes || revision >= maxRecords {
				return invalidRecord
			}
			_, err = tx.Exec("INSERT INTO session_records(key,revision,payload) VALUES(?,?,?)", key, revision, payload)
			return err
		}
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if rewind != nil {
				return sql.ErrNoRows
			}
			if cwd != "" {
				canonical, err := utils.CanonicalPath(cwd, 0)
				if err != nil {
					return err
				}
				if err := history.InsertProject(tx, canonical); err != nil {
					return err
				}
			}
			generation = uuid.NewString()
			if _, err := tx.Exec("INSERT INTO sessions(key,directory,sessionId,generation,revision,size,modifiedAt) VALUES(?,?,?,?,0,1,?)", key, filepath.Dir(key), id, generation, now); err != nil {
				return err
			}
			if err := insert(map[string]any{"type": "session_header", "format": "yukino-session-tree", "version": 1, "sessionId": id, "createdAt": now, "revision": 0}); err != nil {
				return err
			}
		case err != nil:
			return err
		case rewind == nil && hit && current.revision == revision && current.size == size && current.generation == generation:
			leaf, state = current.leaf, current.state
		default:
			doc, err := readDocument(tx, key)
			if err != nil {
				return err
			}
			state = doc.state
			if rewind != nil {
				state, err = doc.selectPath(*rewind)
				if err != nil || len(state.pending) != 0 {
					return invalidRecord
				}
			}
			if len(doc.path) > 0 {
				id := doc.path[len(doc.path)-1]
				leaf = &id
			}
		}
		for _, artifact := range artifacts {
			revision++
			if err := insert(artifactToRaw(artifact, revision, nil)); err != nil {
				return err
			}
		}
		for _, msg := range messages {
			if err := state.advance(msg); err != nil {
				return err
			}
			entry := uuid.NewString()
			revision++
			if err := insert(map[string]any{"type": "message", "revision": revision, "entryId": entry, "parentId": leaf, "timestamp": now, "message": msg}); err != nil {
				return err
			}
			leaf = &entry
		}
		revision++
		if metadata != nil {
			if err := insert(map[string]any{"type": "metadata", "revision": revision, "metadata": metadata}); err != nil {
				return err
			}
		} else if err := insert(map[string]any{"type": "active_leaf", "revision": revision, "leafId": leaf}); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE sessions SET revision=?,size=?,modifiedAt=? WHERE key=?", revision, size, now, key)
		if err == nil {
			if len(cursors) >= 128 {
				clear(cursors)
			}
			cursors[key] = cursor{generation: generation, revision: revision, size: size, leaf: leaf, state: state}
		}
		return err
	})
}

// HeaderProvenance records the source identity of a forked/cloned/imported session.
type HeaderProvenance struct {
	Operation string  `json:"operation"`
	SessionID string  `json:"sessionId"`
	LeafID    *string `json:"leafId"`
}

type EntryProvenance struct {
	SessionID string `json:"sessionId"`
	EntryID   string `json:"entryId"`
}

type ArtifactProvenance struct {
	SessionID  string `json:"sessionId"`
	ArtifactID string `json:"artifactId"`
}

type Header struct {
	Type       string            `json:"type"`
	Format     string            `json:"format"`
	Version    int               `json:"version"`
	SessionID  string            `json:"sessionId"`
	CreatedAt  int64             `json:"createdAt"`
	Revision   int               `json:"revision"`
	Provenance *HeaderProvenance `json:"provenance,omitempty"`
}

type Artifact struct {
	ArtifactID string
	MimeType   string
	Length     int
	SHA256     string
	Data       string
	Decoded    []byte
}

// Document is the portable session-tree model shared by transfer, restoration
// and maintenance. Records holds the raw JSON objects in revision order.
type entryIndex struct {
	position, depth int
	pending         bool
	child           string
	branched        bool
}

// Document is a validated snapshot. Treat its entries and records as read-only.
type Document struct {
	index     map[string]entryIndex
	Header    Header
	Records   []map[string]any
	Entries   []Entry
	LeafID    string
	Revision  int
	Metadata  Metadata
	Labels    map[string]string
	Artifacts map[string]*Artifact
}

func newHeader(sessionID string) Header {
	if sessionID == "" {
		sessionID = NewID()
	}
	return Header{Type: "session_header", Format: sessionFormat, Version: 1, SessionID: sessionID, CreatedAt: time.Now().UnixMilli(), Revision: 0}
}

func validateHeader(h Header) error {
	if h.Type != "session_header" || h.Format != sessionFormat || h.Version != 1 || h.Revision != 0 ||
		!identityRe.MatchString(h.SessionID) || h.CreatedAt < 0 || h.CreatedAt > 8640000000000000 {
		return invalidRecord
	}
	if p := h.Provenance; p != nil {
		if p.Operation != "fork" && p.Operation != "clone" && p.Operation != "import" || !identityRe.MatchString(p.SessionID) || p.LeafID != nil && !identityRe.MatchString(*p.LeafID) {
			return invalidRecord
		}
	}
	return nil
}

func (d *Document) ActivePath() ([]Entry, error) { return d.PathTo(d.LeafID) }
func (d *Document) entry(id string) *Entry {
	idx, ok := d.index[id]
	if !ok || idx.position >= len(d.Entries) || d.Entries[idx.position].EntryID != id {
		return nil
	}
	return &d.Entries[idx.position]
}

func (d *Document) PathTo(leaf string) ([]Entry, error) {
	if d.index == nil {
		return nil, invalidRecord
	}
	path := make([]Entry, d.index[leaf].depth)
	for i := len(path) - 1; i >= 0; i-- {
		e := d.entry(leaf)
		if e == nil {
			return nil, invalidRecord
		}
		path[i] = *e
		leaf = e.ParentID
	}
	if leaf != "" {
		return nil, invalidRecord
	}
	return path, nil
}

func (d *Document) rawEntry(id string) map[string]any {
	e := d.entry(id)
	if e == nil || e.Revision < 1 || e.Revision > len(d.Records) {
		return nil
	}
	return d.Records[e.Revision-1]
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func boundedJSON(value any) error {
	type frame struct {
		value any
		depth int
	}
	stack := []frame{{value, 0}}
	references, bytes := 0, 0
	for len(stack) > 0 {
		item := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		references++
		if references > maxJSONReferences || item.depth > maxJSONDepth {
			return fmt.Errorf("%w: JSON limits exceeded", invalidRecord)
		}
		switch v := item.value.(type) {
		case string:
			bytes += len(v)
		case map[string]any:
			for key, child := range v {
				if key == "__proto__" || key == "constructor" || key == "prototype" {
					return fmt.Errorf("%w: unsafe JSON key", invalidRecord)
				}
				bytes += len(key)
				stack = append(stack, frame{child, item.depth + 1})
			}
		case []any:
			for _, child := range v {
				stack = append(stack, frame{child, item.depth + 1})
			}
		case nil, bool, float64, json.Number:
		default:
			return fmt.Errorf("%w: non-JSON value", invalidRecord)
		}
		if bytes > maxSessionBytes {
			return fmt.Errorf("%w: byte limit exceeded", invalidRecord)
		}
	}
	return nil
}

func walkJSON(value any, depth int, fn func(any) error) error {
	if depth > maxJSONDepth {
		return fmt.Errorf("%w: JSON limits exceeded", invalidRecord)
	}
	switch v := value.(type) {
	case map[string]any:
		for _, child := range v {
			if err := walkJSON(child, depth+1, fn); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range v {
			if err := walkJSON(child, depth+1, fn); err != nil {
				return err
			}
		}
	}
	return fn(value)
}

func mapJSON(value any, depth int, fn func(any) (any, error)) (any, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("%w: JSON limits exceeded", invalidRecord)
	}
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, child := range v {
			mapped, err := mapJSON(child, depth+1, fn)
			if err != nil {
				return nil, err
			}
			out[key] = mapped
		}
		return fn(out)
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			mapped, err := mapJSON(child, depth+1, fn)
			if err != nil {
				return nil, err
			}
			out[i] = mapped
		}
		return fn(out)
	}
	return fn(value)
}

func decodeInlineBase64(data string) ([]byte, error) {
	if len(data) > ((maxArtifactBytes+2)/3)*4 || !base64Re.MatchString(data) {
		return nil, fmt.Errorf("%w: invalid artifact base64/size", invalidRecord)
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(raw) > maxArtifactBytes || base64.StdEncoding.EncodeToString(raw) != data {
		return nil, fmt.Errorf("%w: invalid artifact base64/length", invalidRecord)
	}
	return raw, nil
}

func decodeArtifactRecord(raw map[string]any) (*Artifact, error) {
	id, _ := raw["artifactId"].(string)
	mime, _ := raw["mimeType"].(string)
	data, _ := raw["data"].(string)
	hash, _ := raw["sha256"].(string)
	length, ok := asFloat(raw["length"])
	if !identityRe.MatchString(id) || !mimeTypeRe.MatchString(mime) || !sha256Re.MatchString(hash) || !ok || length < 0 || length != float64(int(length)) {
		return nil, invalidRecord
	}
	decoded, err := decodeInlineBase64(data)
	if err != nil || len(decoded) != int(length) || fmt.Sprintf("%x", sha256.Sum256(decoded)) != hash {
		return nil, fmt.Errorf("%w: artifact length/hash mismatch", invalidRecord)
	}
	return &Artifact{ArtifactID: id, MimeType: mime, Length: int(length), SHA256: hash, Data: data, Decoded: decoded}, nil
}

func artifactToRaw(a *Artifact, revision int, provenance *ArtifactProvenance) map[string]any {
	raw := map[string]any{"type": "artifact", "revision": revision, "artifactId": a.ArtifactID, "mimeType": a.MimeType, "length": a.Length, "sha256": a.SHA256, "data": a.Data}
	if provenance != nil {
		raw["provenance"] = provenance
	}
	return raw
}

type PendingArtifacts struct{ entries []*Artifact }

func (b *PendingArtifacts) Add(data []byte, mime string) (string, error) {
	artifact, err := makeArtifact(data, mime)
	if err != nil {
		return "", err
	}
	b.entries = append(b.entries, artifact)
	return artifact.ArtifactID, nil
}

func (b *PendingArtifacts) SaveMessage(cwd, sessionID string, msg Message) error {
	return appendRecordExpected(SessionFilePath(cwd, sessionID), cwd, []Message{msg}, nil, nil, -1, b.entries...)
}

func makeArtifact(raw []byte, mime string) (*Artifact, error) {
	if len(raw) > maxArtifactBytes || !mimeTypeRe.MatchString(mime) {
		return nil, fmt.Errorf("%w: artifact size limit exceeded", invalidRecord)
	}
	return &Artifact{ArtifactID: uuid.NewString(), MimeType: mime, Length: len(raw), SHA256: fmt.Sprintf("%x", sha256.Sum256(raw)), Data: base64.StdEncoding.EncodeToString(raw), Decoded: raw}, nil
}

type referenceBudget struct{ bytes, references int }

func validateArtifactReferences(value any, artifacts map[string]*Artifact, budget *referenceBudget, active map[string]bool) error {
	var payload any
	if msg, ok := value.(map[string]any); ok {
		if p := structuredPayload(msg); p != nil {
			payload = p
			base := make(map[string]any, len(msg))
			for k, v := range msg {
				base[k] = v
			}
			base["content"] = ""
			value = base
		}
	}
	err := walkJSON(value, 0, func(item any) error {
		budget.references++
		if budget.references > maxJSONReferences {
			return fmt.Errorf("%w: reference budget exceeded", invalidRecord)
		}
		obj, ok := item.(map[string]any)
		if ok {
			if obj["type"] == "artifact" {
				id, valid := obj["artifactId"].(string)
				if !valid || artifacts[id] == nil || len(obj) != 2 {
					return fmt.Errorf("%w: invalid artifact reference", invalidRecord)
				}
				budget.bytes += artifacts[id].Length
			}
			if ref, exists := obj["artifact"]; exists && ref != nil {
				reference, err := decodeToolArtifact(ref)
				if err != nil {
					return err
				}
				if reference.Path == "" {
					artifact := artifacts[reference.ID]
					if artifact == nil {
						return fmt.Errorf("%w: unknown reference %s", invalidRecord, reference.ID)
					}
					if reference.MimeType != "" && reference.MimeType != artifact.MimeType || reference.Size != nil && *reference.Size != artifact.Length || reference.Hash != "" && reference.Hash != artifact.SHA256 {
						return fmt.Errorf("%w: metadata mismatch", invalidRecord)
					}
					budget.bytes += artifact.Length
					if active[artifact.ArtifactID] || len(active) >= maxJSONDepth {
						return fmt.Errorf("%w: cyclic/deep payload", invalidRecord)
					}
					active[artifact.ArtifactID] = true
					err := validateArtifactReferences(toolArtifactPayload(artifact), artifacts, budget, active)
					delete(active, artifact.ArtifactID)
					if err != nil {
						return err
					}
				}
			}
		}
		if text, ok := item.(string); ok {
			for _, match := range artifactURI.FindAllStringSubmatch(text, -1) {
				artifact := artifacts[match[1]]
				if artifact == nil {
					return fmt.Errorf("%w: unknown artifact URI", invalidRecord)
				}
				budget.bytes += artifact.Length
			}
		}
		if budget.bytes > maxArtifactTotalBytes {
			return fmt.Errorf("%w: artifact expansion budget exceeded", invalidRecord)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if payload != nil {
		return validateArtifactReferences(payload, artifacts, budget, active)
	}
	return nil
}

func validateRichContent(raw map[string]any) error {
	if err := walkJSON(raw, 0, func(item any) error {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil
		}
		if mime, exists := obj["mimeType"].(string); exists {
			if !mimeTypeRe.MatchString(mime) {
				return fmt.Errorf("%w: invalid artifact MIME type", invalidRecord)
			}
			for _, field := range []string{"data", "blob"} {
				if data, ok := obj[field].(string); ok {
					if _, err := decodeInlineBase64(data); err != nil {
						return err
					}
				}
			}
		}
		if obj["type"] == "image" || obj["type"] == "document" {
			if source, ok := obj["source"].(map[string]any); ok {
				if source["type"] == "base64" {
					data, ok := source["data"].(string)
					if !ok {
						return fmt.Errorf("%w: invalid inline artifact base64", invalidRecord)
					}
					if _, err := decodeInlineBase64(data); err != nil {
						return err
					}
					media, ok := source["media_type"].(string)
					if !ok || !mimeTypeRe.MatchString(media) {
						return fmt.Errorf("%w: invalid inline artifact MIME type", invalidRecord)
					}
				}
				switch source["type"] {
				case "artifact", "base64", "url", "text", "content":
				default:
					return fmt.Errorf("%w: unsupported attachment source", invalidRecord)
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if results, ok := raw["tool_results"].([]any); ok {
		for _, result := range results {
			obj, _ := result.(map[string]any)
			blocks, _ := obj["content_blocks"].([]any)
			for _, block := range blocks {
				if isArtifactSourceBlock(block) || conversation.NormalizeToolResultContentBlock(block) != nil {
					continue
				}
				return fmt.Errorf("%w: invalid rich tool content", invalidRecord)
			}
		}
	}
	switch raw["type"] {
	case TypeCompactBoundary:
		var boundary CompactBoundary
		if json.Unmarshal([]byte(contentString(raw)), &boundary) != nil {
			return invalidRecord
		}
		for _, kept := range boundary.Keep {
			keptRaw, err := json.Marshal(kept)
			if err != nil {
				return err
			}
			var fields map[string]any
			if json.Unmarshal(keptRaw, &fields) != nil {
				return invalidRecord
			}
			if err := validateRichContent(fields); err != nil {
				return err
			}
		}
	case CodeModeRecovery:
		if _, err := recoveredResult(Message{Role: "system", Content: contentString(raw)}); err != nil {
			return err
		}
	}
	return nil
}

func isArtifactSourceBlock(value any) bool {
	obj, ok := value.(map[string]any)
	if !ok {
		return false
	}
	source, ok := obj["source"].(map[string]any)
	return ok && source["type"] == "artifact"
}

func contentString(raw map[string]any) string {
	text, _ := raw["content"].(string)
	return text
}

// structuredPayload mirrors readStructuredPayload: a system message with a type
// whose content parses as JSON, except branch summaries (opaque provenance).
func structuredPayload(raw map[string]any) any {
	if raw["role"] != "system" || raw["type"] == nil || raw["type"] == "" || raw["type"] == "branch_summary" {
		return nil
	}
	text, ok := raw["content"].(string)
	if !ok {
		return nil
	}
	var value any
	if json.Unmarshal([]byte(text), &value) != nil {
		return nil
	}
	if err := boundedJSON(value); err != nil {
		return nil
	}
	return value
}

func decodeToolArtifact(value any) (*conversation.ToolArtifact, error) {
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: invalid tool artifact", invalidRecord)
	}
	a := &conversation.ToolArtifact{}
	if a.ID, ok = fields["id"].(string); !ok || a.ID == "" || len(a.ID) > maxMetadataText {
		return nil, fmt.Errorf("%w: invalid tool artifact", invalidRecord)
	}
	if v, exists := fields["path"]; exists {
		if a.Path, ok = v.(string); !ok || a.Path == "" {
			return nil, fmt.Errorf("%w: invalid tool artifact", invalidRecord)
		}
	}
	if v, exists := fields["mimeType"]; exists {
		if a.MimeType, ok = v.(string); !ok || !mimeTypeRe.MatchString(a.MimeType) {
			return nil, fmt.Errorf("%w: invalid tool artifact", invalidRecord)
		}
	}
	if v, exists := fields["hash"]; exists {
		if a.Hash, ok = v.(string); !ok || !sha256Re.MatchString(a.Hash) {
			return nil, fmt.Errorf("%w: invalid tool artifact", invalidRecord)
		}
	}
	if v, exists := fields["size"]; exists {
		size, ok := asFloat(v)
		if !ok || size < 0 || size > maxArtifactBytes || size != float64(int(size)) {
			return nil, fmt.Errorf("%w: invalid tool artifact", invalidRecord)
		}
		a.Size = new(int(size))
	}
	for key := range fields {
		switch key {
		case "id", "path", "mimeType", "size", "hash":
		default:
			return nil, fmt.Errorf("%w: invalid tool artifact", invalidRecord)
		}
	}
	return a, nil
}

func toolArtifactPayload(a *Artifact) any {
	if a.MimeType != "application/json" {
		return map[string]any{"output": string(a.Decoded)}
	}
	var value any
	if json.Unmarshal(a.Decoded, &value) != nil {
		return map[string]any{"output": string(a.Decoded)}
	}
	return value
}

func validateRecords(header Header, records []map[string]any, completeTools bool) (*Document, error) {
	if err := validateHeader(header); err != nil {
		return nil, err
	}
	if len(records)+1 > maxRecords {
		return nil, fmt.Errorf("%w: record limit exceeded", invalidRecord)
	}
	doc := &Document{Header: header, Records: records, Labels: map[string]string{}, Artifacts: map[string]*Artifact{}}
	states := map[string]pathState{}
	doc.index = make(map[string]entryIndex)
	lastChild := map[string]int{}
	for i, raw := range records {
		if id, ok := raw["parentId"].(string); ok && raw["type"] == "message" {
			lastChild[id] = i
		}
	}
	doc.Entries = make([]Entry, 0, min(len(records), 4096))
	artifactBytes := 0
	hasLeaf := false
	for i, raw := range records {
		revision, ok := asFloat(raw["revision"])
		if !ok || revision != float64(i+1) {
			return nil, fmt.Errorf("%w: non-contiguous revision", invalidRecord)
		}
		switch raw["type"] {
		case "message":
			entryID, _ := raw["entryId"].(string)
			if !identityRe.MatchString(entryID) {
				return nil, fmt.Errorf("%w: duplicate entry ID", invalidRecord)
			}
			if _, exists := doc.index[entryID]; exists {
				return nil, fmt.Errorf("%w: duplicate entry ID", invalidRecord)
			}
			parentID := ""
			if v, exists := raw["parentId"]; exists && v != nil {
				parentID, _ = v.(string)
				if _, ok := doc.index[parentID]; !ok {
					return nil, fmt.Errorf("%w: missing/forward/cyclic parent", invalidRecord)
				}
			}
			if ts, ok := asFloat(raw["timestamp"]); !ok || ts < 0 || ts > 8640000000000000 {
				return nil, invalidRecord
			}
			fields, ok := raw["message"].(map[string]any)
			if !ok {
				return nil, invalidRecord
			}
			message, err := messageFromFields(fields, false)
			if err != nil {
				return nil, err
			}
			state := states[parentID]
			if parentID != "" {
				parent := doc.index[parentID]
				parent.branched = parent.child != ""
				parent.child = entryID
				doc.index[parentID] = parent
				// Transfer map ownership along linear paths. Only siblings need independent copies.
				if lastChild[parentID] == i {
					delete(states, parentID)
				} else {
					state.seen = maps.Clone(state.seen)
					state.pending = maps.Clone(state.pending)
				}
			}
			if err := state.advance(message); err != nil {
				return nil, err
			}
			if err := validateRichContent(fields); err != nil {
				return nil, err
			}
			if _, ok := lastChild[entryID]; ok {
				states[entryID] = state
			}
			entry := Entry{EntryID: entryID, ParentID: parentID, Revision: i + 1, Message: message}
			doc.Entries = append(doc.Entries, entry)
			doc.index[entryID] = entryIndex{position: len(doc.Entries) - 1, depth: state.depth, pending: len(state.pending) > 0}
		case "active_leaf":
			leafID := ""
			if v, exists := raw["leafId"]; exists && v != nil {
				leafID, _ = v.(string)
				if _, ok := doc.index[leafID]; !ok {
					return nil, fmt.Errorf("%w: unknown active leaf", invalidRecord)
				}
			}
			if leafID != "" && doc.index[leafID].pending {
				previous := i > 0 && records[i-1]["type"] == "message" && records[i-1]["entryId"] == leafID
				if !previous {
					return nil, fmt.Errorf("%w: active leaf splits a tool batch", invalidRecord)
				}
			}
			doc.LeafID = leafID
			hasLeaf = true
		case "metadata":
			blob, err := json.Marshal(raw["metadata"])
			if err != nil {
				return nil, err
			}
			var update MetadataUpdate
			if json.Unmarshal(blob, &update) != nil || update.validate() != nil {
				return nil, invalidRecord
			}
			if update.Name != nil {
				doc.Metadata.Name = *update.Name
			}
			if update.Tags != nil {
				doc.Metadata.Tags = update.Tags
			}
			if update.Archived != nil {
				doc.Metadata.Archived = *update.Archived
			}
		case "label":
			entryID, _ := raw["entryId"].(string)
			if _, ok := doc.index[entryID]; !ok {
				return nil, fmt.Errorf("%w: unknown label entry", invalidRecord)
			}
			if raw["label"] == nil {
				delete(doc.Labels, entryID)
			} else {
				label, ok := raw["label"].(string)
				if !ok || label == "" || !validMetadataText(label) {
					return nil, invalidRecord
				}
				doc.Labels[entryID] = label
			}
		case "artifact":
			artifact, err := decodeArtifactRecord(raw)
			if err != nil {
				return nil, err
			}
			if doc.Artifacts[artifact.ArtifactID] != nil {
				return nil, fmt.Errorf("%w: duplicate artifact ID", invalidRecord)
			}
			artifactBytes += artifact.Length
			if artifactBytes > maxArtifactTotalBytes || len(doc.Artifacts) >= maxArtifacts {
				return nil, fmt.Errorf("%w: artifact budget exceeded", invalidRecord)
			}
			doc.Artifacts[artifact.ArtifactID] = artifact
		default:
			return nil, invalidRecord
		}
	}
	if len(doc.Entries) > 0 && !hasLeaf {
		return nil, fmt.Errorf("%w: missing active leaf control", invalidRecord)
	}
	doc.Revision = len(records)
	budget := &referenceBudget{}
	for _, entry := range doc.Entries {
		raw := doc.rawEntry(entry.EntryID)
		if err := validateArtifactReferences(raw["message"], doc.Artifacts, budget, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	if completeTools {
		for id, idx := range doc.index {
			if (idx.child == "" || id == doc.LeafID) && idx.pending {
				return nil, fmt.Errorf("%w: incomplete tool batch", invalidRecord)
			}
		}
	}
	return doc, nil
}

func headerFromRaw(raw map[string]any) (Header, error) {
	blob, err := json.Marshal(raw)
	if err != nil {
		return Header{}, err
	}
	var header Header
	if json.Unmarshal(blob, &header) != nil {
		return Header{}, errUnsupportedFmt
	}
	if raw["type"] != "session_header" {
		return Header{}, errUnsupportedFmt
	}
	if err := validateHeader(header); err != nil {
		return Header{}, errUnsupportedFmt
	}
	return header, nil
}

// readDocumentRaw loads the full portable document (raw records) for transfer,
// restoration and maintenance. It shares the byte/revision budgets of readDocument.
func readDocumentRaw(tx *sql.Tx, key string) (*Document, error) {
	var id string
	var size, revision int
	err := tx.QueryRow("SELECT revision,size,sessionId FROM sessions WHERE key=?", key).Scan(&revision, &size, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if size > maxStreamBytes || revision >= maxRecords || id != transcriptID(key) {
		return nil, invalidRecord
	}
	var header Header
	var records []map[string]any
	next, total := 0, 0
	err = storage.Query(tx, "SELECT revision,CASE WHEN length(payload)<? THEN payload END FROM session_records WHERE key=? ORDER BY revision", func(rows *sql.Rows) error {
		var rev int
		var payload sql.RawBytes
		if err := rows.Scan(&rev, &payload); err != nil {
			return err
		}
		total += len(payload) + 1
		if rev != next || total > size || len(payload) == 0 || !utf8.Valid(payload) {
			return invalidRecord
		}
		next++
		var raw map[string]any
		if err := json.Unmarshal(payload, &raw); err != nil {
			return err
		}
		if err := boundedJSON(raw); err != nil {
			return err
		}
		if rev == 0 {
			header, err = headerFromRaw(raw)
			return err
		}
		records = append(records, raw)
		return nil
	}, maxRecordBytes, key)
	if err != nil {
		return nil, err
	}
	if next != revision+1 || total != size || header.SessionID != id {
		return nil, invalidRecord
	}
	return validateRecords(header, records, false)
}

func loadFullDocument(path string) (*Document, error) {
	key, err := transcriptKey(path)
	if err != nil {
		return nil, err
	}
	var doc *Document
	err = storage.Read(func(tx *sql.Tx) error {
		var err error
		doc, err = readDocumentRaw(tx, key)
		return err
	})
	return doc, err
}

// publishDocument writes a whole validated document atomically: the sessions row,
// the revision-0 header and every remapped record, registering the project.
func publishDocument(cwd string, doc *Document) error {
	if err := validateHeader(doc.Header); err != nil {
		return err
	}
	path := SessionFilePath(cwd, doc.Header.SessionID)
	if path == "" {
		return errors.New(storage.InvalidSessionIDError)
	}
	key, err := transcriptKey(path)
	if err != nil {
		return err
	}
	canonical, err := utils.CanonicalPath(cwd, 0)
	if err != nil {
		return err
	}
	headerBlob, err := json.Marshal(doc.Header)
	if err != nil {
		return err
	}
	payloads := [][]byte{headerBlob}
	size := len(headerBlob) + 1
	for _, raw := range doc.Records {
		blob, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		if len(blob) >= maxRecordBytes {
			return invalidRecord
		}
		size += len(blob) + 1
		payloads = append(payloads, blob)
	}
	if size > maxStreamBytes || len(payloads) > maxRecords {
		return invalidRecord
	}
	return storage.WithFileSyncLock(path, func() error {
		return storage.Write(func(tx *sql.Tx) error {
			var existing int
			if err := tx.QueryRow("SELECT COUNT(*) FROM sessions WHERE key=?", key).Scan(&existing); err != nil {
				return err
			}
			if existing > 0 {
				return &ConflictError{Expected: -1, Actual: doc.Revision}
			}
			if err := history.InsertProject(tx, canonical); err != nil {
				return err
			}
			now := time.Now().UnixMilli()
			if _, err := tx.Exec("INSERT INTO sessions(key,directory,sessionId,generation,revision,size,modifiedAt) VALUES(?,?,?,?,?,?,?)", key, filepath.Dir(key), doc.Header.SessionID, uuid.NewString(), doc.Revision, size, now); err != nil {
				return err
			}
			for revision, blob := range payloads {
				if _, err := tx.Exec("INSERT INTO session_records(key,revision,payload) VALUES(?,?,?)", key, revision, blob); err != nil {
					return err
				}
			}
			delete(cursors, key)
			return nil
		})
	})
}
