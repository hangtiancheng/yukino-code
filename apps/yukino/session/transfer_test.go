package session

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/buildinfo"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func msgRaw(revision int, entryID, parentID string, message map[string]any) map[string]any {
	var parent any
	if parentID != "" {
		parent = parentID
	}
	return map[string]any{"type": "message", "revision": revision, "entryId": entryID, "parentId": parent, "timestamp": float64(1), "message": message}
}

func testArtifact(t *testing.T, id, content, mime string) map[string]any {
	t.Helper()
	a, err := makeArtifact([]byte(content), mime)
	if err != nil {
		t.Fatal(err)
	}
	a.ArtifactID = id
	return artifactToRaw(a, 0, nil)
}

func buildToolDoc(t *testing.T, sessionID string) *Document {
	t.Helper()
	records := []map[string]any{
		testArtifact(t, "art-1", "hello", "text/plain"),
		msgRaw(2, "e1", "", map[string]any{"role": "user", "content": "hello", "timestamp": float64(1), "user_input": map[string]any{"id": "11111111-1111-4111-8111-111111111111", "timestamp": float64(1000)}}),
		msgRaw(3, "e2", "e1", map[string]any{"role": "assistant", "content": "", "timestamp": float64(2), "tool_uses": []any{map[string]any{"tool_use_id": "call-1", "tool_name": "ReadFile"}}}),
		msgRaw(4, "e3", "e2", map[string]any{"role": "user", "content": "", "timestamp": float64(3), "tool_results": []any{map[string]any{"tool_use_id": "call-1", "content": "hello", "artifact": map[string]any{"id": "art-1"}}}}),
		map[string]any{"type": "active_leaf", "revision": 5, "leafId": "e3"},
	}
	for i, raw := range records {
		raw["revision"] = i + 1
	}
	doc, err := validateRecords(newHeader(sessionID), records, true)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestCopyDocumentRemapsIDs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	doc := buildToolDoc(t, "src-session")
	copied, err := CopyDocument(doc, "clone", "")
	if err != nil {
		t.Fatal(err)
	}
	if copied.Header.SessionID == doc.Header.SessionID {
		t.Fatal("session id not remapped")
	}
	p := copied.Header.Provenance
	if p == nil || p.Operation != "clone" || p.SessionID != "src-session" || p.LeafID == nil || *p.LeafID != "e3" {
		t.Fatalf("bad header provenance: %+v", p)
	}
	seen := map[string]bool{}
	for _, entry := range copied.Entries {
		if _, err := uuid.Parse(entry.EntryID); err != nil {
			t.Fatalf("entry id not a uuid: %s", entry.EntryID)
		}
		if seen[entry.EntryID] {
			t.Fatal("duplicate remapped entry id")
		}
		seen[entry.EntryID] = true
		if !entry.Message.Historical {
			t.Fatal("message not marked historical")
		}
	}
	if len(copied.Entries) != 3 || copied.Entries[0].EntryID == "e1" || copied.Entries[1].EntryID == "e2" || copied.Entries[2].EntryID == "e3" {
		t.Fatal("entry ids not remapped")
	}
	if copied.Entries[0].ParentID != "" || copied.Entries[1].ParentID != copied.Entries[0].EntryID || copied.Entries[2].ParentID != copied.Entries[1].EntryID {
		t.Fatal("parent chain not remapped consistently")
	}
	if copied.LeafID != copied.Entries[2].EntryID {
		t.Fatal("leaf not remapped")
	}
	callID := copied.Entries[1].Message.ToolUses[0].ToolUseID
	if callID == "call-1" || copied.Entries[2].Message.ToolResults[0].ToolUseID != callID {
		t.Fatal("tool_use_id not remapped/paired")
	}
	if copied.Entries[0].Message.UserInput.ID == "11111111-1111-4111-8111-111111111111" {
		t.Fatal("user_input.id not remapped")
	}
	if len(copied.Artifacts) != 1 {
		t.Fatal("artifact count changed")
	}
	for id := range copied.Artifacts {
		if id == "art-1" {
			t.Fatal("artifact id not remapped")
		}
		if copied.Entries[2].Message.ToolResults[0].Artifact.ID != id {
			t.Fatal("artifact reference not remapped")
		}
	}
	for _, raw := range copied.Records {
		if raw["type"] == "message" || raw["type"] == "artifact" {
			if raw["provenance"] == nil {
				t.Fatalf("missing provenance on %s", raw["type"])
			}
		}
	}
}

func TestCopyDocumentCompactBoundary(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "boundary-src"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "before", Timestamp: 1, UserInput: &conversation.UserInput{ID: "22222222-2222-4222-8222-222222222222", Timestamp: 1}}); err != nil {
		t.Fatal(err)
	}
	keep := []KeepMessage{
		{Role: "assistant", Content: "", ToolUses: []ToolUseRecord{{ToolUseID: "call-k", ToolName: "ReadFile"}}},
		{Role: "user", Content: "", ToolResults: []ToolResultRecord{{ToolUseID: "call-k", Content: "kept"}}},
	}
	if err := SaveCompactBoundary(cwd, id, CompactBoundary{Summary: "summary", Keep: keep}); err != nil {
		t.Fatal(err)
	}
	doc, err := loadFullDocument(SessionFilePath(cwd, id))
	if err != nil || doc == nil {
		t.Fatal(doc, err)
	}
	copied, err := CopyDocument(doc, "fork", "")
	if err != nil {
		t.Fatal(err)
	}
	var boundary *Entry
	for i := range copied.Entries {
		if copied.Entries[i].Message.Type == TypeCompactBoundary {
			boundary = &copied.Entries[i]
		}
	}
	if boundary == nil {
		t.Fatal("boundary lost")
	}
	var payload CompactBoundary
	if err := json.Unmarshal([]byte(boundary.Message.Content), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Keep) != 2 || payload.Keep[0].ToolUses[0].ToolUseID == "call-k" || payload.Keep[1].ToolResults[0].ToolUseID != payload.Keep[0].ToolUses[0].ToolUseID {
		t.Fatalf("compact-boundary tool ids not remapped: %+v", payload.Keep)
	}
	if !boundary.Message.Historical {
		t.Fatal("boundary not historical")
	}
}

func TestPrepareImportRejectsHostPaths(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	records := []map[string]any{
		testArtifact(t, "art-1", "hello", "text/plain"),
		msgRaw(2, "e1", "", map[string]any{"role": "user", "content": "hi", "timestamp": float64(1)}),
		msgRaw(3, "e2", "e1", map[string]any{"role": "assistant", "content": "", "timestamp": float64(2), "tool_uses": []any{map[string]any{"tool_use_id": "call-1", "tool_name": "ReadFile"}}}),
		msgRaw(4, "e3", "e2", map[string]any{"role": "user", "content": "", "timestamp": float64(3), "tool_results": []any{map[string]any{"tool_use_id": "call-1", "content": "hello", "artifact": map[string]any{"id": "art-1", "path": "/host/secret.txt"}}}}),
		map[string]any{"type": "active_leaf", "revision": 5, "leafId": "e3"},
	}
	for i, raw := range records {
		raw["revision"] = i + 1
	}
	doc, err := validateRecords(newHeader("host-path"), records, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareImport(doc); err == nil || !strings.Contains(err.Error(), "host paths are forbidden") {
		t.Fatalf("expected host-path rejection, got %v", err)
	}

	persisted := []map[string]any{
		msgRaw(1, "p1", "", map[string]any{"role": "user", "content": "<persisted-output>\nFull content saved to:\n/host/output.txt\n", "timestamp": float64(1)}),
		map[string]any{"type": "active_leaf", "revision": 2, "leafId": "p1"},
	}
	pdoc, err := validateRecords(newHeader("persisted"), persisted, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareImport(pdoc); err == nil || !strings.Contains(err.Error(), "portable artifact IDs") {
		t.Fatalf("expected persisted-output rejection, got %v", err)
	}
}

func TestPrepareExportRedaction(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	secret := "Authorization: Bearer sk-abc123 token=secretvalue /Users/alice/file.txt"
	records := []map[string]any{
		msgRaw(1, "e1", "", map[string]any{"role": "user", "content": secret, "timestamp": float64(1)}),
		map[string]any{"type": "active_leaf", "revision": 2, "leafId": "e1"},
	}
	doc, err := validateRecords(newHeader("redact"), records, true)
	if err != nil {
		t.Fatal(err)
	}
	redacted, err := PrepareExport(doc, ExportOptions{Scope: "tree", Format: "jsonl", Redact: true}, TransferContext{})
	if err != nil {
		t.Fatal(err)
	}
	content := redacted.Entries[0].Message.Content
	for _, leak := range []string{"sk-abc123", "secretvalue", "/Users/alice"} {
		if strings.Contains(content, leak) {
			t.Fatalf("redaction leaked %q: %s", leak, content)
		}
	}
	if !strings.Contains(content, "[REDACTED]") || !strings.Contains(content, "[local-path]") {
		t.Fatalf("redaction markers missing: %s", content)
	}
	plain, err := PrepareExport(doc, ExportOptions{Scope: "tree", Format: "jsonl"}, TransferContext{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain.Entries[0].Message.Content, "sk-abc123") {
		t.Fatal("non-redacted export altered content")
	}
}

func TestPrepareExportSpillOwnership(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	id := "spill-session"
	owner, err := storage.SessionPath(id)
	if err != nil {
		t.Fatal(err)
	}
	spillDir := filepath.Join(owner, spillDirName)
	if err := storage.MkdirPrivateSync(spillDir); err != nil {
		t.Fatal(err)
	}
	content := "full output"
	spillPath := filepath.Join(spillDir, encodeSpillID("call-1")+spillFileExtension)
	if err := os.WriteFile(spillPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	records := []map[string]any{
		msgRaw(1, "e1", "", map[string]any{"role": "assistant", "content": "", "timestamp": float64(1), "tool_uses": []any{map[string]any{"tool_use_id": "call-1", "tool_name": "ReadFile"}}}),
		msgRaw(2, "e2", "e1", map[string]any{"role": "user", "content": "", "timestamp": float64(2), "tool_results": []any{map[string]any{"tool_use_id": "call-1", "content": "preview", "artifact": map[string]any{"id": "call-1", "path": spillPath, "mimeType": "text/plain", "size": float64(len(content)), "hash": sum}}}}),
		map[string]any{"type": "active_leaf", "revision": 3, "leafId": "e2"},
	}
	doc, err := validateRecords(newHeader(id), records, true)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := PrepareExport(doc, ExportOptions{Scope: "tree", Format: "jsonl"}, TransferContext{ArtifactDir: owner})
	if err != nil {
		t.Fatal(err)
	}
	ref := exported.Entries[1].Message.ToolResults[0].Artifact
	if ref.Path != "" || ref.ID == "call-1" {
		t.Fatalf("spill not inlined: %+v", ref)
	}
	artifact := exported.Artifacts[ref.ID]
	if artifact == nil || string(artifact.Decoded) != content {
		t.Fatalf("spill artifact content mismatch: %+v", artifact)
	}
	if _, err := PrepareExport(doc, ExportOptions{Scope: "tree", Format: "jsonl"}, TransferContext{}); err == nil {
		t.Fatal("expected unowned-artifact rejection without artifact directory")
	}
	if _, err := PrepareExport(doc, ExportOptions{Scope: "tree", Format: "jsonl"}, TransferContext{ArtifactDir: t.TempDir()}); err == nil {
		t.Fatal("expected unowned-artifact rejection for foreign directory")
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	doc := buildToolDoc(t, "round-trip")
	exported, err := PrepareExport(doc, ExportOptions{Scope: "tree", Format: "jsonl"}, TransferContext{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := SerializeJSONL(exported)
	if err != nil {
		t.Fatal(err)
	}
	parsedDoc, err := ParseJSONL(data, true)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	imported, err := PrepareImport(parsedDoc)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if imported.Header.SessionID == doc.Header.SessionID || imported.Header.Provenance == nil || imported.Header.Provenance.Operation != "import" {
		t.Fatal("import did not create a fresh provenanced identity")
	}
	if len(imported.Entries) != len(doc.Entries) {
		t.Fatal("entry count changed")
	}
	for i, entry := range imported.Entries {
		if !entry.Message.Historical || entry.Message.Content != doc.Entries[i].Message.Content {
			t.Fatalf("entry %d not preserved/historical", i)
		}
	}
	if len(imported.Artifacts) != 1 {
		t.Fatal("artifact lost on round trip")
	}
}

func TestArtifactBudgets(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	if _, err := makeArtifact(make([]byte, maxArtifactBytes+1), "text/plain"); err == nil {
		t.Fatal("accepted an artifact over the per-artifact byte cap")
	}
	var records []map[string]any
	for i := 0; i < maxArtifacts+1; i++ {
		records = append(records, testArtifact(t, fmt.Sprintf("art-%d", i), "x", "text/plain"))
	}
	records = append(records, map[string]any{"type": "active_leaf", "leafId": nil})
	for i, raw := range records {
		raw["revision"] = i + 1
	}
	if _, err := validateRecords(newHeader("budget"), records, true); err == nil || !strings.Contains(err.Error(), "artifact budget exceeded") {
		t.Fatalf("expected artifact count budget rejection, got %v", err)
	}
}

func TestParseJSONLRejectsBadInput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	if _, err := ParseJSONL([]byte("{\"type\":\"other\"}\n"), true); err == nil {
		t.Fatal("accepted unsupported header")
	}
	if _, err := ParseJSONL([]byte("{\"type\":\"session_header\",\"format\":\"yukino-session-tree\",\"version\":1,\"sessionId\":\"s\",\"createdAt\":1,\"revision\":0}"), true); err == nil {
		t.Fatal("accepted unterminated JSONL")
	}
	doc := buildToolDoc(t, "serialize")
	data, err := SerializeJSONL(doc)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseJSONL(data, true)
	if err != nil || parsed.Revision != doc.Revision || len(parsed.Entries) != len(doc.Entries) {
		t.Fatalf("round trip failed: %v", err)
	}
}

func TestDiagnosticsVersion(t *testing.T) {
	for _, tc := range []struct{ override, want string }{
		{"", buildinfo.Version},
		{"1.2.3-dev", "1.2.3-dev"},
	} {
		data, err := BuildLocalDiagnostics(&Document{}, DiagnosticsOptions{Version: tc.override})
		if err != nil {
			t.Fatal(err)
		}
		var report struct{ Version string }
		if err := json.Unmarshal([]byte(data), &report); err != nil {
			t.Fatal(err)
		}
		if report.Version != tc.want {
			t.Errorf("diagnostics version = %q, want %q", report.Version, tc.want)
		}
	}
}
