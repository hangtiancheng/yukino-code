package session

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/parallel"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type ReferencePreview struct {
	Path       *string  `json:"path"`
	ArtifactID *string  `json:"artifactId"`
	Bytes      int64    `json:"bytes"`
	SHA256     string   `json:"sha256"`
	SessionIDs []string `json:"sessionIds"`
}

type MaintenancePlan struct {
	Version          int                  `json:"version"`
	Cwd              string               `json:"cwd"`
	StorageRoot      string               `json:"storageRoot"`
	ProjectKey       string               `json:"projectKey"`
	SessionID        string               `json:"sessionId"`
	Revision         int                  `json:"revision"`
	Operation        string               `json:"operation"`
	TranscriptBytes  int64                `json:"transcriptBytes"`
	Roots            []string             `json:"roots"`
	Paths            []StorageFingerprint `json:"paths"`
	ReferencePreview []ReferencePreview   `json:"referencePreview"`
	ReferenceProof   string               `json:"referenceProof"`
	PlanID           string               `json:"planId,omitempty"`
}

type MaintenanceConfirmation struct {
	Confirmed bool   `json:"confirmed"`
	PlanID    string `json:"planId"`
}

type MaintenanceResult struct {
	Operation    string   `json:"operation"`
	SessionID    string   `json:"sessionId"`
	DeletedPaths []string `json:"deletedPaths"`
	DeletedBytes int64    `json:"deletedBytes"`
}

func digest(value any) string {
	blob, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(blob)
	return hex.EncodeToString(sum[:])
}

func planDigest(p *MaintenancePlan, withID bool) string {
	body := *p
	if !withID {
		body.PlanID = ""
	}
	return digest(body)
}

func (p MaintenancePlan) validate() error {
	if p.Version != 1 || p.Cwd == "" || p.StorageRoot == "" || !sha256Re.MatchString(p.ProjectKey) ||
		!storage.SessionIDRe.MatchString(p.SessionID) || len(p.SessionID) > 128 || p.Revision < 0 ||
		p.Operation != "delete" && p.Operation != "cleanup" || p.TranscriptBytes < 0 ||
		!sha256Re.MatchString(p.ReferenceProof) || !sha256Re.MatchString(p.PlanID) ||
		len(p.Roots) > maintenanceMaxFiles || len(p.Paths) > maintenanceMaxFiles || len(p.ReferencePreview) > maintenanceMaxFiles {
		return maintenanceStaleErr
	}
	for _, fp := range p.Paths {
		if fp.Path == "" || fp.Kind != "file" && fp.Kind != "directory" || fp.Size < 0 {
			return maintenanceStaleErr
		}
	}
	return nil
}

func artifactOwner(identity StorageIdentity) string {
	dir, err := storage.SessionPath(identity.SessionID)
	if err != nil {
		return filepath.Join(identity.StorageRoot, storage.SessionsDirName, storage.ArtifactsDirName, identity.SessionID)
	}
	rel, err := filepath.Rel(storage.GetYukinoDir(), dir)
	if err != nil {
		return dir
	}
	return filepath.Join(identity.StorageRoot, rel)
}

type inspection struct {
	paths    []StorageFingerprint
	contents map[string][]byte
	bytes    int64
}

func newInspection() *inspection { return &inspection{contents: map[string][]byte{}} }

func inspectTree(identity StorageIdentity, path string, insp *inspection) error {
	fp, data, err := inspectStoragePath(identity.StorageRoot, path, maxStreamBytes*2)
	if err != nil {
		return err
	}
	if fp == nil {
		return nil
	}
	insp.paths = append(insp.paths, *fp)
	insp.bytes += fp.Size
	if len(insp.paths) > maintenanceMaxFiles || insp.bytes > maintenanceMaxBytes {
		return maintenanceLimitErr
	}
	if data != nil {
		insp.contents[path] = data
		return nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		if err := inspectTree(identity, filepath.Join(path, name), insp); err != nil {
			return err
		}
	}
	return nil
}

func documentAt(identity StorageIdentity, path string, tx *sql.Tx) (*Document, error) {
	if err := AssertSessionStoragePath(identity.StorageRoot, path); err != nil {
		return nil, err
	}
	key, err := transcriptKey(path)
	if err != nil {
		return nil, err
	}
	read := func(t *sql.Tx) (*Document, error) {
		doc, err := readDocumentRaw(t, key)
		if err != nil {
			return nil, err
		}
		if doc == nil {
			return nil, ErrSessionNotFound
		}
		return doc, nil
	}
	if tx != nil {
		return read(tx)
	}
	var doc *Document
	err = storage.Read(func(t *sql.Tx) error {
		var e error
		doc, e = read(t)
		return e
	})
	return doc, err
}

func stringsIn(value any) ([]string, error) {
	type frame struct {
		value any
		depth int
	}
	stack := []frame{{value, 0}}
	var out []string
	references := 0
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		references++
		if references > utils.MaxJSONReferences || cur.depth > utils.MaxJSONDepth {
			return nil, maintenanceLimitErr
		}
		switch v := cur.value.(type) {
		case string:
			out = append(out, v)
			if filepath.IsAbs(v) {
				out = append(out, filepath.Clean(v))
			}
			var decoded any
			if json.Unmarshal([]byte(v), &decoded) == nil && isJSONObject(decoded) {
				stack = append(stack, frame{decoded, cur.depth + 1})
			}
		case []any:
			for _, child := range v {
				stack = append(stack, frame{child, cur.depth + 1})
			}
		case map[string]any:
			for key, child := range v {
				stack = append(stack, frame{key, cur.depth + 1})
				stack = append(stack, frame{child, cur.depth + 1})
			}
		}
	}
	return out, nil
}

func documentStrings(doc *Document) ([]string, error) {
	headerBlob, err := json.Marshal(doc.Header)
	if err != nil {
		return nil, err
	}
	var headerMap map[string]any
	if err := json.Unmarshal(headerBlob, &headerMap); err != nil {
		return nil, err
	}
	values := []any{headerMap}
	for _, raw := range doc.Records {
		values = append(values, raw)
	}
	for _, raw := range doc.Records {
		if raw["type"] == "artifact" {
			if a := doc.Artifacts[raw["artifactId"].(string)]; a != nil {
				values = append(values, string(a.Decoded))
			}
		}
	}
	return stringsIn(values)
}

func referencesPath(text, path string) bool {
	rawRoot := storage.GetYukinoDir()
	root := canonicalStorageRoot()
	aliases := []string{path}
	if utils.IsPathWithin(root, path) {
		if rel, err := filepath.Rel(root, path); err == nil {
			aliases = append(aliases, filepath.Join(rawRoot, rel))
		}
	}
	for _, alias := range aliases {
		if strings.Contains(text, alias) {
			return true
		}
		if blob, err := json.Marshal(alias); err == nil && strings.Contains(text, string(blob[1:len(blob)-1])) {
			return true
		}
	}
	return false
}

func assertKnownOwner(identity StorageIdentity, owner string) error {
	if err := AssertSessionStoragePath(identity.StorageRoot, owner); err != nil {
		return err
	}
	if _, err := os.Lstat(owner); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	entries, err := os.ReadDir(owner)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name != spillDirName && name != fileHistoryDirName && name != mcpResourceArtifactDir && name != transcriptFileName+".lock" {
			return maintenanceUnknownErr
		}
		child := filepath.Join(owner, name)
		if err := AssertSessionStoragePath(identity.StorageRoot, child); err != nil {
			return err
		}
		if info, err := os.Lstat(child); err != nil || !info.IsDir() {
			return maintenanceUnknownErr
		}
	}
	return nil
}

func artifactStrings(insp *inspection) ([]string, error) {
	values := make([]any, 0, len(insp.contents))
	for _, data := range insp.contents {
		values = append(values, string(data))
	}
	return stringsIn(values)
}

func statePayloads(tx *sql.Tx, sessionID string) ([]string, error) {
	var payloads []string
	for _, query := range []string{
		"SELECT payload FROM task_board WHERE sessionId=?",
		"SELECT payload FROM background_tasks WHERE sessionId=?",
		"SELECT payload FROM file_history WHERE sessionId=?",
	} {
		err := storage.Query(tx, query, func(rows *sql.Rows) error {
			var payload string
			if err := rows.Scan(&payload); err != nil {
				return err
			}
			payloads = append(payloads, payload)
			return nil
		}, sessionID)
		if err != nil {
			return nil, err
		}
	}
	return payloads, nil
}

type catalogRow struct {
	Key        string `json:"key"`
	Directory  string `json:"directory"`
	SessionID  string `json:"sessionId"`
	Generation string `json:"generation"`
	Revision   int    `json:"revision"`
	Size       int64  `json:"size"`
	ModifiedAt int64  `json:"modifiedAt"`
}

func referenceCatalog(identity StorageIdentity, tx *sql.Tx, collectReferences bool) (string, map[string][]string, error) {
	root := filepath.Join(identity.StorageRoot, storage.SessionsDirName)
	artifacts := filepath.Join(root, storage.ArtifactsDirName)
	if err := AssertSessionStoragePath(identity.StorageRoot, artifacts); err != nil {
		return "", nil, err
	}
	var rows []catalogRow
	err := storage.Query(tx, "SELECT key,directory,sessionId,generation,revision,size,modifiedAt FROM sessions ORDER BY key", func(r *sql.Rows) error {
		var row catalogRow
		if err := r.Scan(&row.Key, &row.Directory, &row.SessionID, &row.Generation, &row.Revision, &row.Size, &row.ModifiedAt); err != nil {
			return err
		}
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	insp := newInspection()
	owners := map[string][]string{}
	var ownerOrder []string
	var rowKeys []struct{ key, sessionID string }
	var catalog []any
	type pendingDoc struct {
		sessionID string
		doc       *Document
	}
	var pending []pendingDoc
	checkLimits := func() error {
		if len(catalog)+len(insp.paths) > maintenanceMaxFiles || insp.bytes > maintenanceMaxBytes {
			return maintenanceLimitErr
		}
		return nil
	}
	owner := artifactOwner(identity)
	for _, row := range rows {
		project := filepath.Dir(row.Directory) == root && sha256Re.MatchString(filepath.Base(row.Directory))
		child := filepath.Dir(row.Directory) == artifacts && filepath.Base(row.Key) == transcriptFileName
		if !project && !child {
			continue
		}
		catalog = append(catalog, row)
		own := row.Key == identity.TranscriptPath || child && row.Directory == owner
		if own {
			continue
		}
		insp.bytes += row.Size
		if err := checkLimits(); err != nil {
			return "", nil, err
		}
		if _, seen := owners[row.SessionID]; !seen {
			owners[row.SessionID] = []string{}
			ownerOrder = append(ownerOrder, row.SessionID)
		}
		rowKeys = append(rowKeys, struct{ key, sessionID string }{row.Key, row.SessionID})
		if collectReferences {
			doc, err := documentAt(identity, row.Key, tx)
			if err != nil {
				return "", nil, err
			}
			if doc.Header.SessionID == identity.SessionID {
				return "", nil, maintenanceReferenced
			}
			pending = append(pending, pendingDoc{row.SessionID, doc})
		}
	}
	if collectReferences && len(pending) > 0 {
		docStrings := make([][]string, len(pending))
		var firstErr error
		var errMu sync.Mutex
		parallel.For(len(pending), func(i int) {
			texts, err := documentStrings(pending[i].doc)
			if err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
				return
			}
			docStrings[i] = texts
		})
		if firstErr != nil {
			return "", nil, firstErr
		}
		for i, p := range pending {
			owners[p.sessionID] = append(owners[p.sessionID], docStrings[i]...)
		}
	}
	if info, err := os.Lstat(artifacts); err == nil && info.IsDir() {
		entries, err := os.ReadDir(artifacts)
		if err != nil {
			return "", nil, err
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		sort.Strings(names)
		for _, id := range names {
			if !storage.SessionIDRe.MatchString(id) {
				return "", nil, maintenanceUnknownErr
			}
			if id == identity.SessionID {
				continue
			}
			if _, ok := owners[id]; !ok {
				return "", nil, maintenanceUnknownErr
			}
			otherOwner := filepath.Join(artifacts, id)
			if err := assertKnownOwner(identity, otherOwner); err != nil {
				return "", nil, err
			}
			other := newInspection()
			if err := inspectTree(identity, otherOwner, other); err != nil {
				return "", nil, err
			}
			insp.paths = append(insp.paths, other.paths...)
			insp.bytes += other.bytes
			if err := checkLimits(); err != nil {
				return "", nil, err
			}
			if collectReferences {
				texts, err := artifactStrings(other)
				if err != nil {
					return "", nil, err
				}
				owners[id] = append(owners[id], texts...)
			}
		}
	} else if err != nil && !os.IsNotExist(err) {
		return "", nil, err
	}
	for _, id := range ownerOrder {
		payloads, err := statePayloads(tx, id)
		if err != nil {
			return "", nil, err
		}
		catalog = append(catalog, []any{id, digest(payloads)})
		for _, payload := range payloads {
			insp.bytes += int64(len(payload))
		}
		if err := checkLimits(); err != nil {
			return "", nil, err
		}
		if collectReferences {
			texts, err := stringsIn(payloads)
			if err != nil {
				return "", nil, err
			}
			owners[id] = append(owners[id], texts...)
		}
	}
	references := map[string][]string{}
	for _, rk := range rowKeys {
		references[rk.key] = owners[rk.sessionID]
	}
	return digest([]any{catalog, insp.paths}), references, nil
}

func remapPaths(paths []StorageFingerprint, from, to string) []StorageFingerprint {
	out := make([]StorageFingerprint, len(paths))
	for i, fp := range paths {
		rel, err := filepath.Rel(from, fp.Path)
		if err != nil {
			rel = filepath.Base(fp.Path)
		}
		fp.Path = filepath.Join(to, rel)
		out[i] = fp
	}
	return out
}

func buildPlan(identity StorageIdentity, operation string, tx *sql.Tx) (*MaintenancePlan, error) {
	if err := assertNoRunLeasesUnderLock(identity); err != nil {
		return nil, err
	}
	doc, err := documentAt(identity, identity.TranscriptPath, tx)
	if err != nil {
		return nil, err
	}
	owner := artifactOwner(identity)
	if err := assertKnownOwner(identity, owner); err != nil {
		return nil, err
	}
	insp := newInspection()
	if err := inspectTree(identity, owner, insp); err != nil {
		return nil, err
	}
	proof, references, err := referenceCatalog(identity, tx, true)
	if err != nil {
		return nil, err
	}
	for _, texts := range references {
		for _, text := range texts {
			if strings.Contains(text, identity.SessionID) || referencesPath(text, owner) || referencesPath(text, identity.TranscriptPath) {
				return nil, maintenanceReferenced
			}
		}
	}
	ownStrings, err := documentStrings(doc)
	if err != nil {
		return nil, err
	}
	childKey, err := transcriptKey(filepath.Join(owner, transcriptFileName))
	if err == nil {
		child, err := readDocumentRaw(tx, childKey)
		if err != nil {
			return nil, err
		}
		if child != nil {
			texts, err := documentStrings(child)
			if err != nil {
				return nil, err
			}
			ownStrings = append(ownStrings, texts...)
		}
	}
	artifactTexts, err := artifactStrings(insp)
	if err != nil {
		return nil, err
	}
	ownStrings = append(ownStrings, artifactTexts...)
	ownPayloads, err := statePayloads(tx, identity.SessionID)
	if err != nil {
		return nil, err
	}
	payloadTexts, err := stringsIn(ownPayloads)
	if err != nil {
		return nil, err
	}
	ownStrings = append(ownStrings, payloadTexts...)

	referencedByOwn := func(path string) bool {
		for _, text := range ownStrings {
			if referencesPath(text, path) {
				return true
			}
		}
		return false
	}
	preview := []ReferencePreview{}
	for _, entry := range insp.paths {
		if entry.Kind != "file" || entry.SHA256 == nil {
			continue
		}
		sessionIDs := []string{}
		if referencedByOwn(entry.Path) {
			sessionIDs = []string{identity.SessionID}
		}
		path := entry.Path
		preview = append(preview, ReferencePreview{Path: &path, Bytes: entry.Size, SHA256: *entry.SHA256, SessionIDs: sessionIDs})
	}
	for _, raw := range doc.Records {
		if raw["type"] != "artifact" {
			continue
		}
		a := doc.Artifacts[raw["artifactId"].(string)]
		if a == nil {
			continue
		}
		id := a.ArtifactID
		preview = append(preview, ReferencePreview{ArtifactID: &id, Bytes: int64(a.Length), SHA256: a.SHA256, SessionIDs: []string{identity.SessionID}})
	}

	selectedPaths := append([]StorageFingerprint{}, insp.paths...)
	selectedRoots := []string{}
	for _, root := range []string{owner} {
		for _, entry := range insp.paths {
			if entry.Path == root {
				selectedRoots = append(selectedRoots, root)
				break
			}
		}
	}
	if operation == "cleanup" {
		spills := filepath.Join(owner, spillDirName)
		selectedPaths = []StorageFingerprint{}
		for _, entry := range insp.paths {
			if utils.IsPathWithin(spills, entry.Path) {
				selectedPaths = append(selectedPaths, entry)
			}
		}
		selectedRoots = []string{}
		if len(selectedPaths) > 0 {
			selectedRoots = []string{spills}
		}
		anyReferenced := false
		for _, entry := range selectedPaths {
			if entry.Kind == "file" && referencedByOwn(entry.Path) {
				anyReferenced = true
				break
			}
		}
		if anyReferenced {
			kept := []StorageFingerprint{}
			for _, entry := range selectedPaths {
				if entry.Kind == "file" && !referencedByOwn(entry.Path) {
					kept = append(kept, entry)
				}
			}
			selectedPaths = kept
			selectedRoots = []string{}
			for _, entry := range selectedPaths {
				selectedRoots = append(selectedRoots, entry.Path)
			}
		}
	}
	transcriptBytes := int64(0)
	if operation == "delete" {
		for _, key := range []string{identity.TranscriptPath, filepath.Join(owner, transcriptFileName)} {
			var size int64
			err := tx.QueryRow("SELECT size FROM sessions WHERE key=?", key).Scan(&size)
			if err == nil {
				transcriptBytes += size
			} else if !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
		}
	}
	plan := &MaintenancePlan{
		Version:          1,
		Cwd:              identity.Cwd,
		StorageRoot:      identity.StorageRoot,
		ProjectKey:       identity.ProjectKey,
		SessionID:        identity.SessionID,
		Revision:         doc.Revision,
		Operation:        operation,
		TranscriptBytes:  transcriptBytes,
		Roots:            selectedRoots,
		Paths:            selectedPaths,
		ReferencePreview: preview,
		ReferenceProof:   proof,
	}
	plan.PlanID = planDigest(plan, false)
	return plan, nil
}

func PlanMaintenance(target StorageTarget, operation string) (*MaintenancePlan, error) {
	if operation != "delete" && operation != "cleanup" {
		return nil, errors.New("Invalid session maintenance operation.")
	}
	var plan *MaintenancePlan
	err := WithSessionStorageLock(target, func(identity StorageIdentity) error {
		return storage.Read(func(tx *sql.Tx) error {
			var err error
			plan, err = buildPlan(identity, operation, tx)
			return err
		})
	})
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, ErrSessionNotFound
	}
	return plan, nil
}

func removeVerifiedTree(identity StorageIdentity, staging, original string, expected []StorageFingerprint) error {
	insp := newInspection()
	if err := inspectTree(identity, staging, insp); err != nil {
		return err
	}
	if digest(remapPaths(insp.paths, staging, original)) != digest(expected) {
		return sessionStorageChanged
	}
	for i := len(insp.paths) - 1; i >= 0; i-- {
		entry := insp.paths[i]
		fp, _, err := inspectStoragePath(identity.StorageRoot, entry.Path, maxStreamBytes*2)
		if err != nil {
			return err
		}
		if fp == nil || digest(*fp) != digest(entry) {
			return sessionStorageChanged
		}
		if err := os.Remove(entry.Path); err != nil {
			return err
		}
	}
	return nil
}

func ExecuteMaintenance(target StorageTarget, plan *MaintenancePlan, confirmation MaintenanceConfirmation) (*MaintenanceResult, error) {
	if plan == nil {
		return nil, maintenanceConfirmErr
	}
	if err := plan.validate(); err != nil {
		return nil, err
	}
	if !confirmation.Confirmed || confirmation.PlanID != plan.PlanID {
		return nil, maintenanceConfirmErr
	}
	identity, err := SessionStorageIdentity(target)
	if err != nil {
		return nil, err
	}
	if plan.Cwd != identity.Cwd || plan.StorageRoot != identity.StorageRoot || plan.ProjectKey != identity.ProjectKey || plan.SessionID != identity.SessionID {
		return nil, maintenanceStaleErr
	}
	var result *MaintenanceResult
	err = WithSessionStorageLock(target, func(current StorageIdentity) error {
		doc, err := documentAt(current, current.TranscriptPath, nil)
		if err != nil {
			return err
		}
		if doc.Revision != plan.Revision {
			return &ConflictError{Expected: plan.Revision, Actual: doc.Revision}
		}
		staging := current.TranscriptPath + maintenanceSuffix + randomToken()
		type movedItem struct {
			original, path string
			expected       []StorageFingerprint
		}
		var moved []movedItem
		staged := false
		writeErr := storage.Write(func(tx *sql.Tx) error {
			recomputed, err := buildPlan(current, plan.Operation, tx)
			if err != nil {
				return err
			}
			if planDigest(recomputed, true) != planDigest(plan, true) {
				return maintenanceStaleErr
			}
			if len(recomputed.Roots) > 0 {
				if err := storage.MkdirPrivateSync(staging); err != nil {
					return err
				}
				staged = true
			}
			for index, original := range recomputed.Roots {
				if err := AssertSessionStoragePath(current.StorageRoot, original); err != nil {
					return err
				}
				path := filepath.Join(staging, strconv.Itoa(index))
				if err := os.Rename(original, path); err != nil {
					return err
				}
				expected := []StorageFingerprint{}
				for _, entry := range recomputed.Paths {
					if utils.IsPathWithin(original, entry.Path) {
						expected = append(expected, entry)
					}
				}
				moved = append(moved, movedItem{original, path, expected})
				insp := newInspection()
				if err := inspectTree(current, path, insp); err != nil {
					return err
				}
				if digest(remapPaths(insp.paths, path, original)) != digest(expected) {
					return sessionStorageChanged
				}
			}
			if err := assertNoRunLeasesUnderLock(current); err != nil {
				return err
			}
			if staged {
				proof, _, err := referenceCatalog(current, tx, false)
				if err != nil {
					return err
				}
				if proof != recomputed.ReferenceProof {
					return maintenanceStaleErr
				}
			}
			if plan.Operation == "delete" {
				owner := artifactOwner(current)
				for _, key := range []string{current.TranscriptPath, filepath.Join(owner, transcriptFileName)} {
					if _, err := tx.Exec("DELETE FROM sessions WHERE key=?", key); err != nil {
						return err
					}
				}
				for _, statement := range []struct {
					query string
					args  []any
				}{
					{"DELETE FROM contexts WHERE projectKey=? AND sessionId=?", []any{current.ProjectKey, current.SessionID}},
					{"DELETE FROM task_board WHERE sessionId=?", []any{current.SessionID}},
					{"DELETE FROM file_history WHERE sessionId=?", []any{current.SessionID}},
					{"DELETE FROM background_tasks WHERE sessionId=?", []any{current.SessionID}},
				} {
					if _, err := tx.Exec(statement.query, statement.args...); err != nil {
						return err
					}
				}
				delete(cursors, current.TranscriptPath)
			}
			deletedPaths := make([]string, 0, len(recomputed.Paths))
			deletedBytes := recomputed.TranscriptBytes
			for _, entry := range recomputed.Paths {
				deletedPaths = append(deletedPaths, entry.Path)
				deletedBytes += entry.Size
			}
			result = &MaintenanceResult{Operation: plan.Operation, SessionID: plan.SessionID, DeletedPaths: deletedPaths, DeletedBytes: deletedBytes}
			return nil
		})
		if writeErr != nil {
			if staged {
				return fmt.Errorf("%w Preserved remaining storage at %s", sessionStorageChanged, staging)
			}
			return writeErr
		}
		for _, item := range moved {
			if err := removeVerifiedTree(current, item.path, item.original, item.expected); err != nil {
				return fmt.Errorf("%w Preserved remaining storage at %s", sessionStorageChanged, staging)
			}
		}
		if staged {
			if err := os.Remove(staging); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func ArchiveSession(cwd, id string, expectedRevision int) (Metadata, error) {
	return setArchived(cwd, id, true, expectedRevision)
}

func UnarchiveSession(cwd, id string, expectedRevision int) (Metadata, error) {
	return setArchived(cwd, id, false, expectedRevision)
}

func setArchived(cwd, id string, archived bool, expected int) (Metadata, error) {
	path := SessionFilePath(cwd, id)
	if path == "" {
		return Metadata{}, errors.New(storage.InvalidSessionIDError)
	}
	var metadata Metadata
	err := storage.WithFileSyncLock(path, func() error {
		doc, err := loadFullDocument(path)
		if err != nil {
			return err
		}
		if doc == nil {
			return ErrSessionNotFound
		}
		if doc.Revision != expected {
			return &ConflictError{Expected: expected, Actual: doc.Revision}
		}
		metadata = doc.Metadata
		metadata.Archived = archived
		return appendRecordExpected(path, cwd, nil, nil, &MetadataUpdate{Archived: &archived}, expected)
	})
	return metadata, err
}
