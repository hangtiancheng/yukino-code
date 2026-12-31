package code_mode

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type journal struct{ path, id string }

func (j journal) acquire() (func() error, error) {
	release, err := storage.TryAcquireRunLock(fmt.Sprintf("%s.code-mode-%x", j.path, sha256.Sum256([]byte(j.id))))
	if err == nil && release == nil {
		err = errors.New("Code Mode is already executing in another process")
	}
	return release, err
}

type recoveryLocks struct{}

// Reserve every pending ID before writing a recovery for any member of the batch.
func LockRecovery(ctx context.Context, path string, calls []conversation.ToolUseBlock) (context.Context, func(), error) {
	locks := make(map[journal]func() error, len(calls))
	release := func() {
		for _, unlock := range locks {
			_ = unlock()
		}
	}
	if path != "" {
		for _, c := range calls {
			j := journal{path, c.ToolUseID}
			unlock, err := j.acquire()
			if err != nil {
				release()
				return ctx, nil, err
			}
			locks[j] = unlock
		}
	}
	return context.WithValue(ctx, recoveryLocks{}, locks), release, nil
}

type values = map[string]json.RawMessage

type start struct {
	Code            string        `json:"code"`
	Tools           []Declaration `json:"tools"`
	Store           values        `json:"store"`
	Seed            uint32        `json:"seed"`
	StartedAt       int64         `json:"startedAt"`
	Deadline        int64         `json:"deadline"`
	MaxOutputTokens int           `json:"maxOutputTokens"`
}

type outcome struct {
	OK             bool                         `json:"ok"`
	Value          json.RawMessage              `json:"value,omitempty"`
	Error          string                       `json:"error,omitempty"`
	FileOperations *conversation.FileOperations `json:"fileOperations,omitempty"`
}

type entry struct {
	ID      int
	Now     int64
	Outcome outcome
	Files   *conversation.FileOperations
}

type savedRun struct {
	start       start
	fingerprint string
	calls       []Call
	started     map[int]bool
	completed   map[int]bool
	entries     []entry
	checkpoints map[int]int
	result      *tools.ToolResult
}

func newRun(snapshot start, fingerprint string) *savedRun {
	return &savedRun{start: snapshot, fingerprint: fingerprint, started: map[int]bool{}, completed: map[int]bool{}, checkpoints: map[int]int{}}
}

func (j journal) write(kind string, fields map[string]any) error {
	if j.path == "" {
		return nil
	}
	fields["kind"] = kind
	return j.batch(fields)
}

func (j journal) batch(events ...map[string]any) error {
	if j.path == "" || len(events) == 0 {
		return nil
	}
	messages := make([]session.Message, len(events))
	for i, fields := range events {
		fields["id"] = j.id
		raw, err := jsonv2.Marshal(fields)
		if err != nil {
			return err
		}
		if err = js_vm.ValidateJSON(raw, js_vm.MaxOutput, false); err != nil {
			return err
		}
		messages[i] = session.Message{Role: "system", Type: session.CodeModeRecord, Content: string(raw), Timestamp: session.Now()}
	}
	return session.SaveTranscriptMessage(j.path, messages...)
}

var invalidJournal = errors.New("Invalid Code Mode journal order.")

type event struct {
	ID, Kind, Fingerprint string
	Start                 *start
	Calls                 []Call
	CallID                int
	Now                   *int64
	Outcome               *outcome
	Seq, Issued           *int
	Result                *tools.ToolResult
	Store                 values
}

func (j journal) read() (values, *savedRun, error) {
	messages, err := session.LoadTranscript(j.path)
	if err != nil {
		return nil, nil, err
	}
	var store values
	runs := make(map[string]*savedRun)
	for _, m := range messages {
		if m.Type != session.CodeModeRecord || m.Historical {
			continue
		}
		var e event
		data := []byte(m.Content)
		if err := js_vm.ValidateJSON(data, js_vm.MaxOutput, false); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, nil, err
		}
		r := runs[e.ID]
		if e.Kind == "start" {
			if r != nil || e.ID == "" || e.Start == nil || e.Start.Tools == nil || e.Start.Store == nil || e.Start.MaxOutputTokens < 1 || e.Start.MaxOutputTokens > 100000 || e.Fingerprint == "" {
				return nil, nil, invalidJournal
			}
			runs[e.ID] = newRun(*e.Start, e.Fingerprint)
			continue
		}
		if r == nil || r.result != nil {
			return nil, nil, invalidJournal
		}
		if err := r.apply(e); err != nil {
			return nil, nil, err
		}
		if e.Kind == "finished" {
			if !e.Result.IsError && e.Store != nil {
				store = e.Store
			}
			if e.ID != j.id {
				runs[e.ID] = &savedRun{result: &tools.ToolResult{}}
			}
		}
	}
	return store, runs[j.id], nil
}

func (r *savedRun) apply(e event) error {
	switch e.Kind {
	case "calls":
		if e.Calls == nil || len(e.Calls)+len(r.calls) > js_vm.MaxCalls {
			return invalidJournal
		}
		for _, c := range e.Calls {
			if c.ID != len(r.calls)+1 || c.Args == nil || c.Name == "" {
				return invalidJournal
			}
			r.calls = append(r.calls, c)
		}
	case "started":
		if e.CallID < 1 || e.CallID > len(r.calls) || r.started[e.CallID] {
			return invalidJournal
		}
		r.started[e.CallID] = true
	case "result":
		if !r.started[e.CallID] || r.completed[e.CallID] || e.Now == nil || e.Outcome == nil {
			return invalidJournal
		}
		o := *e.Outcome
		files := o.FileOperations
		if o.OK {
			var value struct {
				Output            *string
				ContentBlocks     []any
				StructuredContent any
			}
			if json.Unmarshal(o.Value, &value) != nil || value.Output == nil {
				return invalidJournal
			}
			if content, ok := value.StructuredContent.(map[string]any); ok {
				files = conversation.DeclaredFileOperations(content)
			}
			for _, block := range value.ContentBlocks {
				if conversation.NormalizeToolResultContentBlock(block) == nil {
					return invalidJournal
				}
			}
		} else if o.Error == "" {
			return invalidJournal
		}
		r.completed[e.CallID] = true
		r.entries = append(r.entries, entry{e.CallID, *e.Now, o, files})
	case "idle":
		if e.Seq == nil || e.Issued == nil || *e.Seq < 0 || *e.Seq > len(r.entries) || *e.Issued < 0 || *e.Issued > len(r.calls) {
			return invalidJournal
		}
		if n, ok := r.checkpoints[*e.Seq]; ok && n != *e.Issued {
			return invalidJournal
		}
		r.checkpoints[*e.Seq] = *e.Issued
	case "finished":
		if e.Result == nil || e.Result.Suspended {
			return invalidJournal
		}
		r.result = e.Result
	default:
		return invalidJournal
	}
	return nil
}

func sameJSON(a, b any) bool {
	left, err := utils.StableJSON(a)
	if err != nil {
		return false
	}
	right, err := utils.StableJSON(b)
	return err == nil && string(left) == string(right)
}

func (r *savedRun) verify(code string, current []Declaration, now int64) error {
	if r.fingerprint != js_vm.Fingerprint || r.start.Code != code {
		return errors.New("Code Mode cannot resume: script or runtime fingerprint changed.")
	}
	available := make(map[string]Declaration, len(current))
	for _, d := range current {
		available[d.Name] = d
	}
	for _, d := range r.start.Tools {
		if !sameJSON(d, available[d.Name]) {
			return errors.New("Code Mode cannot resume: available tool declarations changed.")
		}
	}
	var unknown []string
	for _, call := range r.calls {
		if r.started[call.ID] && !r.completed[call.ID] {
			unknown = append(unknown, strconv.Itoa(call.ID))
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("Code Mode cannot resume: calls %s started but their outcomes were not recorded. They will not be retried because side effects may have occurred.", strings.Join(unknown, ", "))
	}
	if now >= r.start.Deadline {
		return errors.New("Code Mode deadline expired; no calls were resumed.")
	}
	return nil
}

func SaveRecovery(path, id string, result tools.ToolResult) error {
	if path == "" {
		return nil
	}
	raw, err := jsonv2.Marshal(map[string]any{"id": id, "result": result})
	if err != nil {
		return err
	}
	if err := js_vm.ValidateJSON(raw, js_vm.MaxOutput, false); err != nil {
		return err
	}
	return session.SaveTranscriptMessage(path, session.Message{Role: "system", Type: session.CodeModeRecovery, Content: string(raw), Timestamp: session.Now()})
}
