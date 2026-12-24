package code_mode

import (
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestRecoverInterruptedCall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	path := session.SessionFilePath(home, "run")
	if err := session.SaveMessage(home, "run", session.Message{Role: "assistant", ToolUses: []session.ToolUseRecord{{ToolUseID: "test", ToolName: Name}}}); err != nil {
		t.Fatal(err)
	}
	j := journal{path: path, id: "test"}
	release, err := j.acquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadForResume(home, "run", true); err == nil {
		t.Fatal("recovered a running script")
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	for _, persist := range []bool{false, true, true} {
		records, err := LoadForResume(home, "run", persist)
		if err != nil {
			t.Fatal(err)
		}
		conv, err := session.RebuildFromSession(records, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(conv) != 2 || len(conv[1].ToolResults) != 1 || !conv[1].ToolResults[0].IsError {
			t.Fatal(conv)
		}
		loaded, err := session.LoadSession(home, "run")
		if err != nil || (len(loaded) == 2) != persist {
			t.Fatal(err, loaded)
		}
	}
}

func TestExecutionLimits(t *testing.T) {
	ctx := tools.WithExecutionContext(t.Context(), tools.ExecutionContext{ToolCallID: "id"})
	ctx = WithHost(ctx, Host{Tools: []Declaration{{Name: "Read"}}})
	tool := &Tool{}
	for _, code := range []string{
		"for(let i=0;i<65;i++)tools.Read()",
		"store('x','x'.repeat(262145))",
		"let x={};for(let i=0;i<40;i++)x={x};store('x',x)",
		"await new Promise(()=>{})",
		"return process.env",
	} {
		if got := tool.Execute(ctx, map[string]any{"code": code}); !got.IsError {
			t.Error(code, got)
		}
	}
	got := tool.Execute(ctx, map[string]any{"code": "text('ok'); exit(); while(true){}", "timeout_ms": 200})
	if got.IsError || !strings.Contains(got.Output, "ok") {
		t.Fatal(got)
	}
}

func TestRecoverBatchIsAtomic(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	path := session.SessionFilePath(home, "batch")
	calls := []session.ToolUseRecord{{ToolUseID: "first", ToolName: Name}, {ToolUseID: "second", ToolName: Name}}
	if err := session.SaveMessage(home, "batch", session.Message{Role: "assistant", ToolUses: calls}); err != nil {
		t.Fatal(err)
	}
	if err := (journal{path, "first"}).write("finished", map[string]any{"result": value{Output: "saved"}}); err != nil {
		t.Fatal(err)
	}
	release, err := (journal{path, "second"}).acquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadForResume(home, "batch", true); err == nil {
		t.Fatal("recovered running call")
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if msgs, err := session.LoadTranscript(path); err != nil || len(msgs) != 2 {
		t.Fatal("partial recovery", err, msgs)
	}
	for range 2 {
		msgs, err := LoadForResume(home, "batch", true)
		if err != nil || len(msgs) != 4 {
			t.Fatal(err, msgs)
		}
		conv, err := session.RebuildFromSession(msgs, false)
		if err != nil || len(conv) != 2 || len(conv[1].ToolResults) != 2 {
			t.Fatal(err, conv)
		}
		results := conv[1].ToolResults
		if results[0].Content != "saved" || results[0].IsError || !results[1].IsError {
			t.Fatal(results)
		}
	}
}
