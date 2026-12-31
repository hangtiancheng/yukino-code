package code_mode

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func TestShutdownOnlyClosesOwnedTools(t *testing.T) {
	owner := tools.NewRegistry()
	tool := &Tool{}
	owner.Register(tool)
	borrower := owner.NewChild()
	borrower.RegisterBorrowed(tool)
	Shutdown(borrower)
	run := func(id string) tools.ToolResult {
		ctx := tools.WithExecutionContext(t.Context(), tools.ExecutionContext{ToolCallID: id})
		return tool.Execute(WithHost(ctx, Host{}), map[string]any{"code": "return 42"})
	}
	if result := run("live"); result.IsError || result.Output != "Script completed\n42" {
		t.Fatal(result)
	}
	Shutdown(owner)
	if result := run("stopped"); !result.Suspended {
		t.Fatal(result)
	}
}

func TestExecutionLimits(t *testing.T) {
	ctx := tools.WithExecutionContext(t.Context(), tools.ExecutionContext{ToolCallID: "id"})
	ctx = WithHost(ctx, Host{Tools: []Declaration{{Name: "Read", Schema: map[string]any{"name": "Read", "input_schema": map[string]any{"type": "object"}}}}})
	tool := &Tool{}
	for i, code := range []string{
		"for(let i=0;i<65;i++)tools.Read()",
		"store('x','x'.repeat(262145))",
		"let x={};for(let i=0;i<40;i++)x={x};store('x',x)",
		"await new Promise(()=>{})",
		"return process.env",
	} {
		if got := tool.Execute(tools.WithExecutionContext(ctx, tools.ExecutionContext{ToolCallID: fmt.Sprint(i)}), map[string]any{"code": code}); !got.IsError {
			t.Error(code, got)
		}
	}
	got := tool.Execute(ctx, map[string]any{"code": "text('ok'); exit(); while(true){}", "timeout_ms": 200})
	if got.IsError || !strings.Contains(got.Output, "ok") {
		t.Fatal(got)
	}
}

func TestSpilledCodeModeResultRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	j := journal{session.SessionFilePath(home, "spill"), "script"}
	run := run{journal: j, blocks: []map[string]any{{"type": "text", "text": strings.Repeat("雪🧊", 100)}}, returnValue: map[string]any{"value": "large"}}
	result := run.output(nil, 12, "spill")
	if result.Artifact == nil || result.StructuredContent != nil || len(result.RawContent) != 1 || !strings.Contains(result.Output, "output truncated") {
		t.Fatalf("invalid spill: %+v", result)
	}
	if err := j.write("start", map[string]any{"start": start{Tools: []Declaration{}, Store: values{}, MaxOutputTokens: 12}, "fingerprint": js_vm.Fingerprint}); err != nil {
		t.Fatal(err)
	}
	if err := j.write("finished", map[string]any{"result": result}); err != nil {
		t.Fatal(err)
	}
	_, saved, err := j.read()
	if err != nil || saved == nil || saved.result.Artifact == nil || saved.result.Artifact.Path != result.Artifact.Path || len(saved.result.RawContent) != 1 {
		t.Fatal(saved, err)
	}
}

func TestReplayVerification(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	defer storage.CloseDatabase()
	for _, reason := range []string{"fingerprint", "script", "declarations", "expired", "argument", "checkpoint", "order", "lock", "early-exit", "success"} {
		t.Run(reason, func(t *testing.T) {
			j := journal{session.SessionFilePath(home, reason), "test"}
			declaration := Declaration{Name: "Read", Description: "read", Schema: map[string]any{"name": "Read", "input_schema": map[string]any{"type": "object"}}}
			code := `const a=await tools.Read({z:2,a:1}); return [a.output, Date.now(),(await tools.Read({key:"second"})).output]`
			start := start{Code: code, StartedAt: 10, Deadline: time.Now().Add(time.Minute).UnixMilli(), Tools: []Declaration{declaration}, Store: values{}, MaxOutputTokens: 100}
			fingerprint := js_vm.Fingerprint
			issued := 1
			id := 1
			arg := 1
			switch reason {
			case "fingerprint":
				fingerprint = "other"
			case "early-exit":
				code = "exit()"
				start.Code = code
			case "script":
				start.Code = "return null"
			case "declarations":
				start.Tools[0].Description = "changed"
			case "expired":
				start.Deadline = 1
			case "argument":
				arg = 9
			case "checkpoint":
				issued = 0
			case "order":
				id = 2
			case "lock":
				release, err := j.acquire()
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			}
			if err := j.batch(
				map[string]any{"kind": "start", "start": start, "fingerprint": fingerprint},
				map[string]any{"kind": "calls", "calls": []Call{{id, "Read", map[string]any{"a": arg, "z": 2}}}},
				map[string]any{"kind": "idle", "seq": 0, "issued": issued},
				map[string]any{"kind": "started", "callId": 1},
				map[string]any{"kind": "result", "callId": 1, "now": 99, "outcome": map[string]any{"ok": true, "value": tools.ToolResult{Output: "first", StructuredContent: map[string]any{"fileOperations": map[string]any{"readFiles": []string{"/tmp/read"}, "modifiedFiles": []string{}}}}}},
			); err != nil {
				t.Fatal(err)
			}
			calls := 0
			host := Host{Path: j.path, Tools: []Declaration{declaration}, Execute: func(ctx context.Context, batch []Call, before func(int) error, receive func(int, tools.ToolResult) error) error {
				calls++
				if len(batch) != 1 || batch[0].ID != 2 || batch[0].Args["key"] != "second" {
					t.Fatalf("unexpected replay: %+v", batch)
				}
				if err := before(2); err != nil {
					return err
				}
				return receive(2, tools.ToolResult{Output: "second"})
			}}
			ctx := WithHost(tools.WithExecutionContext(t.Context(), tools.ExecutionContext{ToolCallID: j.id}), host)
			result := (&Tool{}).Execute(ctx, map[string]any{"code": code})
			if reason == "success" {
				if result.IsError || calls != 1 || result.Output != "Script completed\n[\"first\",99,\"second\"]" {
					t.Fatal(result, calls)
				}
			} else if !result.IsError || calls != 0 {
				t.Fatal(result, calls)
			}
			if reason != "order" && reason != "lock" && result.StructuredContent["fileOperations"] == nil {
				t.Fatal("lost file operations", result)
			}
		})
	}
}

func TestPromiseScheduling(t *testing.T) {
	for _, code := range []string{
		`for(let i=0;i<120;i++)await Promise.resolve();return "ok"`,
		`tools.Read();return "ok"`,
		`tools.Read();text("ok");exit()`,
		`text("ok");try{exit()}catch{ text("too late") }`,
		`const a=tools.Read(),b=tools.Read();return (await Promise.race([a,b])).output`,
		`store("__proto__", "雪".repeat(100000));return load("__proto__").length===100000?"ok":"wrong"`,
	} {
		calls := 0
		host := Host{Tools: []Declaration{{Name: "Read", Schema: map[string]any{"name": "Read", "input_schema": map[string]any{"type": "object"}}}}, Execute: func(ctx context.Context, batch []Call, before func(int) error, receive func(int, tools.ToolResult) error) error {
			calls++
			if len(batch) != 2 {
				t.Fatalf("unawaited tools must not execute: %s", code)
			}
			for _, c := range batch {
				if err := before(c.ID); err != nil {
					return err
				}
			}
			if err := receive(2, tools.ToolResult{Output: "ok"}); err != nil {
				return err
			}
			if ctx.Err() == nil {
				t.Fatal("did not deliver the first completion immediately")
			}
			return ctx.Err()
		}}
		ctx := WithHost(tools.WithExecutionContext(t.Context(), tools.ExecutionContext{ToolCallID: "id"}), host)
		result := (&Tool{}).Execute(ctx, map[string]any{"code": code})
		if result.IsError || result.Output != "Script completed\nok" || (calls == 1) != strings.Contains(code, "race") {
			t.Fatal(result, calls)
		}
	}
}

func BenchmarkCodeModeStore(b *testing.B) {
	ctx := WithHost(tools.WithExecutionContext(b.Context(), tools.ExecutionContext{ToolCallID: "bench"}), Host{Tools: []Declaration{}})
	input := map[string]any{"code": `for (let n=0;n<256;n++) store("key"+n, "x".repeat(128));return load("key255").length`}
	if result := (&Tool{}).Execute(ctx, input); result.IsError {
		b.Fatal(result)
	}
	b.ReportAllocs()
	for b.Loop() {
		result := (&Tool{}).Execute(ctx, input)
		if result.IsError || result.Output != "Script completed\n128" {
			b.Fatal(result)
		}
	}
}
