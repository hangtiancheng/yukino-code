package session

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

// tsViewerScriptHash is the sha256 pinned by SESSION_EXPORT_CSP in the reference
// packages/yukino/src/session/constants.ts.
const tsViewerScriptHash = "y2serMhEYeLnyrXKZDp45QIn5hl5TBywKuaFmEDipzY="

func buildViewerDoc(t *testing.T) *Document {
	t.Helper()
	records := []map[string]any{
		testArtifact(t, "art-1", "hello <world> & \"friends\"", "text/plain"),
		msgRaw(1, "e1", "", map[string]any{"role": "user", "content": `a<b>c&d"e'f`, "timestamp": float64(1), "user_input": map[string]any{"id": "11111111-1111-4111-8111-111111111111", "timestamp": float64(1000)}}),
		msgRaw(2, "e2", "e1", map[string]any{"role": "assistant", "content": "", "timestamp": float64(2), "tool_uses": []any{map[string]any{"tool_use_id": "call-1", "tool_name": "ReadFile"}}}),
		msgRaw(3, "e3", "e2", map[string]any{"role": "user", "content": "", "timestamp": float64(3), "tool_results": []any{map[string]any{"tool_use_id": "call-1", "content": "preview", "artifact": map[string]any{"id": "art-1"}}}}),
		msgRaw(4, "e4", "e1", map[string]any{"role": "assistant", "content": "plain reply", "timestamp": float64(4), "historical": true}),
		msgRaw(5, "e5", "e4", map[string]any{"role": "user", "content": "", "timestamp": float64(5), "user_bash": map[string]any{"command": "ls -la", "output": "file.txt", "isError": false, "elapsed": float64(1), "excludeFromContext": false, "status": "completed"}}),
		msgRaw(6, "e6", "e5", map[string]any{"role": "system", "content": "", "timestamp": float64(6), "type": "session_runtime_state", "state": map[string]any{"provider": map[string]any{"name": "example", "protocol": "anthropic", "model": "<x>&y", "endpointFingerprint": strings.Repeat("a", 64)}, "thinking": "off", "tools": []any{}, "discovered": []any{}}}),
		map[string]any{"type": "active_leaf", "leafId": "e6"},
		map[string]any{"type": "label", "entryId": "e3", "label": "investigation"},
		map[string]any{"type": "label", "entryId": "e6", "label": "current work"},
	}
	for i, raw := range records {
		raw["revision"] = i + 1
	}
	doc, err := validateRecords(newHeader("viewer"), records, true)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func renderedScript(t *testing.T, html string) string {
	t.Helper()
	start := strings.LastIndex(html, "<script>")
	end := strings.LastIndex(html, "</script>")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("viewer script tags missing")
	}
	return html[start+len("<script>") : end]
}

func TestRenderSessionHTMLViewerScriptMatchesCSP(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	doc := buildViewerDoc(t)
	html, err := RenderSessionHTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	script := renderedScript(t, html)
	sum := sha256.Sum256([]byte(script))
	hash := base64.StdEncoding.EncodeToString(sum[:])
	if hash != tsViewerScriptHash {
		t.Fatalf("viewer script sha256 = %s, want %s", hash, tsViewerScriptHash)
	}
	if !strings.Contains(SessionExportCSP, "'sha256-"+hash+"'") {
		t.Fatalf("SessionExportCSP does not pin the emitted script hash: %s", SessionExportCSP)
	}
	if script != sessionViewerScript {
		t.Fatal("emitted script differs from the fixed viewer script")
	}
	if !strings.Contains(html, `<meta http-equiv="Content-Security-Policy" content="`+escapeHTML(SessionExportCSP)+`">`) {
		t.Fatal("CSP meta tag missing or not escaped")
	}
	if !strings.HasPrefix(html, "<!doctype html>") || !strings.HasSuffix(html, "</script></body></html>") {
		t.Fatal("HTML document envelope incomplete")
	}
	for _, tag := range []string{"html", "head", "body", "article", "details", "summary", "pre", "code", "div", "span", "ul", "li", "select", "label", "small", "a", "p", "h1", "h2", "button", "noscript", "title", "style"} {
		open := strings.Count(html, "<"+tag+">") + strings.Count(html, "<"+tag+" ")
		if open != strings.Count(html, "</"+tag+">") {
			t.Fatalf("unbalanced <%s>: %d open vs %d close", tag, open, strings.Count(html, "</"+tag+">"))
		}
	}
}

func TestRenderSessionHTMLEscapesTranscript(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	doc := buildViewerDoc(t)
	html, err := RenderSessionHTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "a&lt;b&gt;c&amp;d&quot;e&#39;f") {
		t.Fatal("transcript special characters were not escaped")
	}
	if strings.Contains(html, `a<b>c&d"e'f`) {
		t.Fatal("raw transcript special characters leaked into HTML")
	}
	if strings.Contains(html, "hello <world>") {
		t.Fatal("artifact text was not escaped")
	}
	if !strings.Contains(html, "hello &lt;world&gt; &amp; &quot;friends&quot;") {
		t.Fatal("escaped artifact text missing")
	}
	// The only literal <script> tag is the fixed viewer; transcript copies are escaped.
	if strings.Count(html, "<script>") != 1 {
		t.Fatalf("expected exactly one literal script tag, got %d", strings.Count(html, "<script>"))
	}
}

func TestRenderSessionHTMLDataAttributesAndFilters(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	doc := buildViewerDoc(t)
	html, err := RenderSessionHTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`data-origin="current"`, `data-origin="historical"`,
		`data-kind="message"`, `data-kind="tools"`, `data-kind="shell"`, `data-kind="schema"`,
		`data-tree-entry="e1"`, `data-parent=""`, `data-parent="e1"`,
		`data-current="true"`, `data-current="false"`,
		`<option value="e3">Branch · investigation</option>`,
		`<option value="e6">Active branch · current work</option>`,
		`<option value="all">All records</option>`,
		`<option value="current">Current session</option>`,
		`<option value="historical">Historical / imported</option>`,
		`<option value="message">Messages / code / diff</option>`,
		`<option value="schema">Runtime / schema</option>`,
		`<option value="tools">Tool records</option>`,
		`<option value="shell">Shell records</option>`,
		`id="viewer-branch"`, `id="viewer-origin"`, `id="viewer-kind"`, `id="viewer-search"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(html, `<option value="e1">`) {
		t.Fatal("non-tip entry e1 offered as a branch")
	}
	// e2/e3 are off the active path; e1/e4/e5/e6 are on it.
	for _, id := range []string{"e2", "e3"} {
		if !strings.Contains(html, `data-tree-entry="`+id+`" data-parent="`) {
			t.Fatalf("tree row for %s missing", id)
		}
	}
	if !strings.Contains(html, `Runtime state / schema snapshot (inert)`) {
		t.Fatal("runtime state section missing")
	}
	if !strings.Contains(html, "Shell command (not executed)") || !strings.Contains(html, "ls -la") {
		t.Fatal("shell section missing")
	}
}

func TestRenderSessionHTMLCodeAndDiffSections(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	records := []map[string]any{
		msgRaw(1, "c1", "", map[string]any{"role": "user", "content": "intro\n```go\nfmt.Println(\"hi\")\n```\noutro", "timestamp": float64(1)}),
		msgRaw(2, "c2", "c1", map[string]any{"role": "assistant", "content": "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -1 +1 @@\n-old\n+new", "timestamp": float64(2)}),
		map[string]any{"type": "active_leaf", "leafId": "c2"},
	}
	for i, raw := range records {
		raw["revision"] = i + 1
	}
	doc, err := validateRecords(newHeader("code"), records, true)
	if err != nil {
		t.Fatal(err)
	}
	html, err := RenderSessionHTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<div class="code-section"><div class="code-label">go</div><pre><code>`,
		`<span class="diff-add">+new</span>`,
		"<span class=\"diff-remove\">-old\n</span>",
		"<span class=\"diff-meta\">@@ -1 +1 @@\n</span>",
		`<div class="code-label">Diff</div>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if !strings.Contains(html, "fmt.Println(&quot;hi&quot;)") {
		t.Fatal("code block content not escaped")
	}
}

func TestExportHTMLFormat(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "html-export"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hello <b>", Timestamp: 1, UserInput: &conversation.UserInput{ID: "33333333-3333-4333-8333-333333333333", Timestamp: 1}}); err != nil {
		t.Fatal(err)
	}
	m, err := Open(cwd, id)
	if err != nil {
		t.Fatal(err)
	}
	html, err := m.Export(ExportOptions{Scope: "active", Format: "html"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(html), "<!doctype html>") {
		t.Fatal("html export did not produce an HTML document")
	}
	sum := sha256.Sum256([]byte(renderedScript(t, string(html))))
	if hash := base64.StdEncoding.EncodeToString(sum[:]); hash != tsViewerScriptHash {
		t.Fatalf("exported viewer script hash = %s", hash)
	}
	if !strings.Contains(string(html), "hello &lt;b&gt;") {
		t.Fatal("exported transcript not escaped")
	}
	jsonl, err := m.Export(ExportOptions{Scope: "active", Format: "jsonl"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(jsonl), `{"type":"session_header"`) {
		t.Fatal("jsonl export changed")
	}
	if _, err := m.Export(ExportOptions{Scope: "active", Format: "pdf"}); err == nil {
		t.Fatal("accepted an unsupported export format")
	}
	portable, err := PrepareExport(m.Document(), ExportOptions{Scope: "tree", Format: "html"}, TransferContext{})
	if err != nil {
		t.Fatalf("PrepareExport rejected html format: %v", err)
	}
	if _, err := RenderSessionHTML(portable); err != nil {
		t.Fatal(err)
	}
}
