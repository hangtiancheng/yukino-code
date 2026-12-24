package rpc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestJsonlDecoder(t *testing.T) {
	d := &JsonlDecoder{}
	lines := d.Push([]byte("a\r\nb\n\n"))
	if len(lines) != 2 || lines[0] != "a" || lines[1] != "b" {
		t.Fatalf("lines = %#v", lines)
	}
	// split across chunks
	lines = d.Push([]byte("hel"))
	if len(lines) != 0 {
		t.Fatalf("partial line emitted: %#v", lines)
	}
	lines = d.Push([]byte("lo\n"))
	if len(lines) != 1 || lines[0] != "hello" {
		t.Fatalf("lines = %#v", lines)
	}
	// oversized line discarded + counted
	big := strings.Repeat("x", MaxLineBytes+1)
	lines = d.Push([]byte(big + "\n"))
	if len(lines) != 0 || d.TakeErrors() != 1 {
		t.Fatalf("oversized: lines=%d errors=%d", len(lines), d.TakeErrors())
	}
	if d.TakeErrors() != 0 {
		t.Fatal("errors not reset")
	}
}

func TestParseRequest(t *testing.T) {
	valid := `{"version":1,"type":"request","commandId":"c1","command":"get_state","args":{}}`
	req, err := ParseRequest([]byte(valid))
	if err != nil || req.Command != "get_state" {
		t.Fatalf("err=%v req=%#v", err, req)
	}
	for _, bad := range []string{
		`{"version":2,"type":"request","commandId":"c1","command":"get_state"}`,
		`{"version":1,"type":"request","commandId":"c1","command":"nope"}`,
		`{"version":1,"type":"request","commandId":"","command":"get_state"}`,
		`{"version":1,"type":"request","commandId":"c1","command":"get_state","extra":1}`,
		`{"version":1,"type":"request","commandId":"c1","command":"prompt","args":{"text":"  "}}`,
		`{"version":1,"type":"request","commandId":"c1","command":"abort","args":{"scope":"task"}}`,
		`{"version":1,"type":"request","commandId":"c1","command":"resume_session","args":{"sessionId":"s","cwd":"/x"}}`,
	} {
		if _, err := ParseRequest([]byte(bad)); err == nil {
			t.Fatalf("accepted invalid: %s", bad)
		}
	}
	// defaults applied
	req, err = ParseRequest([]byte(`{"version":1,"type":"request","commandId":"c1","command":"export_session_begin","args":{}}`))
	if err != nil || req.Args["scope"] != "active" || req.Args["format"] != "jsonl" || req.Args["redact"] != true {
		t.Fatalf("defaults: err=%v args=%#v", err, req.Args)
	}
}

type fakeHost struct {
	mu        sync.Mutex
	handlers  map[string]Handler
	listeners []func(any)
	sessionID string
	aborted   bool
	disposed  bool
}

func (h *fakeHost) SessionID() string            { return h.sessionID }
func (h *fakeHost) Handlers() map[string]Handler { return h.handlers }
func (h *fakeHost) Subscribe(l func(any)) func() {
	h.mu.Lock()
	h.listeners = append(h.listeners, l)
	h.mu.Unlock()
	return func() {}
}
func (h *fakeHost) BeginShutdown() { h.aborted = true }
func (h *fakeHost) Dispose() error { h.disposed = true; return nil }
func (h *fakeHost) emit(event any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, l := range h.listeners {
		l(event)
	}
}

func runServer(t *testing.T, host *fakeHost, input string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	server := NewServer(host, &out)
	if err := server.Run(strings.NewReader(input)); err != nil {
		t.Fatalf("run: %v", err)
	}
	var messages []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("bad output line %q: %v", line, err)
		}
		messages = append(messages, m)
	}
	return messages
}

func TestServerDispatch(t *testing.T) {
	host := &fakeHost{sessionID: "s1", handlers: map[string]Handler{
		"get_state": func(args map[string]any) (any, error) { return map[string]any{"busy": false}, nil },
		"prompt":    func(args map[string]any) (any, error) { return map[string]any{"status": "completed"}, nil },
	}}
	input := `{"version":1,"type":"request","commandId":"a","command":"get_commands"}
{"version":1,"type":"request","commandId":"b","command":"get_state"}
{"version":1,"type":"request","commandId":"c","command":"prompt","args":{"text":"hi"}}
{"version":1,"type":"request","commandId":"d","command":"clone"}
`
	messages := runServer(t, host, input)
	byID := map[string]map[string]any{}
	var events []map[string]any
	for _, m := range messages {
		if m["type"] == "response" {
			id, _ := m["commandId"].(string)
			byID[id] = m
		} else if m["type"] == "event" {
			events = append(events, m)
		}
	}
	if byID["b"]["success"] != true {
		t.Fatalf("get_state: %#v", byID["b"])
	}
	if byID["c"]["success"] != true || byID["c"]["result"].(map[string]any)["accepted"] != true {
		t.Fatalf("prompt ack: %#v", byID["c"])
	}
	if byID["d"]["error"].(map[string]any)["code"] != "unsupported_command" {
		t.Fatalf("clone: %#v", byID["d"])
	}
	// prompt completion event correlated by commandId c
	completed := false
	for _, ev := range events {
		if ev["commandId"] == "c" {
			if ev["event"].(map[string]any)["type"] == "command_completed" {
				completed = true
			}
		}
	}
	if !completed {
		t.Fatalf("prompt completion event missing: %#v", events)
	}
	if !host.aborted || !host.disposed {
		t.Fatal("host not torn down on stop")
	}
}

func TestServerDuplicateCommandID(t *testing.T) {
	host := &fakeHost{sessionID: "s1", handlers: map[string]Handler{
		"get_state": func(args map[string]any) (any, error) { return map[string]any{}, nil },
	}}
	input := `{"version":1,"type":"request","commandId":"a","command":"get_state"}
{"version":1,"type":"request","commandId":"a","command":"get_state"}
`
	messages := runServer(t, host, input)
	dupFound := false
	for _, m := range messages {
		if m["type"] == "response" && m["success"] == false {
			if e, ok := m["error"].(map[string]any); ok && e["message"] == "Duplicate commandId" {
				dupFound = true
			}
		}
	}
	if !dupFound {
		t.Fatalf("duplicate commandId not rejected: %#v", messages)
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}
func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestServerInteraction(t *testing.T) {
	host := &fakeHost{sessionID: "s1", handlers: map[string]Handler{}}
	out := &lockedBuffer{}
	server := NewServer(host, out)
	validate := func(v any) (any, error) {
		if s, ok := v.(string); ok && (s == "allow" || s == "deny") {
			return s, nil
		}
		return nil, io.ErrUnexpectedEOF
	}
	type result struct {
		value any
		err   error
	}
	done := make(chan result, 1)
	go func() {
		v, err := server.RequestInteraction(context.Background(), "permission", map[string]any{"toolName": "Bash"}, validate)
		done <- result{v, err}
	}()
	// wait for the interaction message to be written
	var interactionID string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, line := range strings.Split(out.String(), "\n") {
			var m map[string]any
			if json.Unmarshal([]byte(line), &m) == nil && m["type"] == "interaction" {
				interactionID, _ = m["interactionId"].(string)
			}
		}
		if interactionID != "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if interactionID == "" {
		t.Fatal("interaction message not written")
	}
	if !server.respondInteraction(map[string]any{"interactionId": interactionID, "sessionId": "s1", "response": "allow"}) {
		t.Fatal("valid interaction response rejected")
	}
	res := <-done
	if res.err != nil || res.value != "allow" {
		t.Fatalf("interaction result: %#v", res)
	}
	_ = server.Stop()
}

type fakeTransferSession struct {
	id       string
	cwd      string
	revision int
	export   []byte
	imported []byte
}

func (s *fakeTransferSession) SessionID() string { return s.id }
func (s *fakeTransferSession) Cwd() string       { return s.cwd }
func (s *fakeTransferSession) Revision() int     { return s.revision }
func (s *fakeTransferSession) IsDisposed() bool  { return false }

func (s *fakeTransferSession) ExportStream(opts ExportOptions, ctx context.Context) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.export)), nil
}
func (s *fakeTransferSession) ImportStream(r io.Reader, cwd string, ctx context.Context) error {
	data, err := io.ReadAll(r)
	s.imported = data
	return err
}

func TestTransfersExportImport(t *testing.T) {
	payload := bytes.Repeat([]byte("abc123"), 20000) // ~120KB, multiple chunks
	session := &fakeTransferSession{id: "s1", cwd: "/work", revision: 3, export: payload}
	store := NewTransfers(session, context.Background())
	defer store.Dispose()

	desc, err := store.BeginExport(map[string]any{"scope": "active", "format": "jsonl", "redact": true})
	if err != nil {
		t.Fatal(err)
	}
	d := desc.(map[string]any)
	if d["size"].(int) != len(payload) {
		t.Fatalf("size = %v want %d", d["size"], len(payload))
	}
	binding := map[string]any{"transferId": d["transferId"], "sessionId": "s1", "revision": float64(3)}
	var got []byte
	offset := 0
	for {
		readArgs := map[string]any{"transferId": d["transferId"], "sessionId": "s1", "revision": float64(3), "offset": float64(offset), "length": float64(TransferChunkBytes)}
		chunk, err := store.Read(readArgs)
		if err != nil {
			t.Fatal(err)
		}
		c := chunk.(map[string]any)
		raw, _ := base64.StdEncoding.DecodeString(c["data"].(string))
		got = append(got, raw...)
		offset = c["offset"].(int) + c["length"].(int)
		if c["eof"].(bool) {
			break
		}
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("export round-trip mismatch")
	}
	if _, err := store.Finish(binding); err != nil {
		t.Fatal(err)
	}

	// import
	sha := checksum(payload)
	impDesc, err := store.BeginImport(map[string]any{"size": float64(len(payload)), "sha256": sha})
	if err != nil {
		t.Fatal(err)
	}
	id := impDesc.(map[string]any)["transferId"]
	impBinding := map[string]any{"transferId": id, "sessionId": "s1", "revision": float64(3)}
	for off := 0; off < len(payload); off += TransferChunkBytes {
		end := off + TransferChunkBytes
		if end > len(payload) {
			end = len(payload)
		}
		chunk := payload[off:end]
		args := map[string]any{"transferId": id, "sessionId": "s1", "revision": float64(3), "offset": float64(off), "length": float64(len(chunk)), "data": base64.StdEncoding.EncodeToString(chunk), "sha256": checksum(chunk)}
		if _, err := store.WriteChunk(args); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Finish(impBinding); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(session.imported, payload) {
		t.Fatal("import round-trip mismatch")
	}
}

func TestTransferBindingMismatch(t *testing.T) {
	session := &fakeTransferSession{id: "s1", cwd: "/work", revision: 3, export: []byte("data")}
	store := NewTransfers(session, context.Background())
	defer store.Dispose()
	desc, err := store.BeginExport(map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	id := desc.(map[string]any)["transferId"]
	if _, err := store.Read(map[string]any{"transferId": id, "sessionId": "other", "revision": float64(3), "offset": float64(0), "length": float64(4)}); err == nil {
		t.Fatal("wrong session binding accepted")
	}
}
