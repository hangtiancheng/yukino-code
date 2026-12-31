package mcp

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func promptAnswers(t *testing.T, answers ...string) CommandPrompt {
	t.Helper()
	return func(_ context.Context, q string, options []string, custom bool) (string, error) {
		t.Helper()
		if len(answers) == 0 {
			t.Fatal("unexpected question", q)
		}
		answer := answers[0]
		answers = answers[1:]
		if answer == "first" {
			return options[0], nil
		}
		if !custom && !slices.Contains(options, answer) {
			t.Fatal(answer, q, options)
		}
		return answer, nil
	}
}

func TestCommandTemplates(t *testing.T) {
	const base = "memory://fixture"
	for _, tc := range []struct {
		template, want string
		values         []string
	}{
		{"/{path}", "/%E9%9B%AA%2Fa%3Fb%26c%23d%2520%21%27%28%29%2A", []string{"雪/a?b&c#d%20!'()*"}},
		{"/{+path}", "/a/b%20c?x=1&y=2", []string{"a/b%20c?x=1&y=2"}},
		{"/{+path}", "/a%21%5B%5D/[]!'(*)", []string{"a%21%5B%5D/[]!'(*)"}},
		{"{/path*}", "/a%2Fb/%E9%9B%AA%20x", []string{"[\"a/b\",\"雪 x\"]"}},
		{"/{name:1}", "/%E9%9B%AA", []string{"雪之下"}},
		{"{;tags*}", ";tags=a%2Fb;tags", []string{"[\"a/b\",\"\"]"}},
		{"{?q,list}", "?q=&list=a%26b,c", []string{emptyParameter, "[\"a&b\",\"c\"]"}},
		{"/{__proto__}/{constructor}/{__proto__}", "/a/b/a", []string{"a", "\"b\""}},
	} {
		got, msg := expandResourceTemplate(t.Context(), promptAnswers(t, tc.values...), "a", base+tc.template)
		if msg != "" || got != base+tc.want {
			t.Errorf("%s: %q %s", tc.template, got, msg)
		}
	}
	for _, bad := range []string{"{x:0}", "{x:2*}", "{x", "{=x}", "{x..y}"} {
		if _, msg := expandResourceTemplate(t.Context(), promptAnswers(t, "value"), "a", base+"/"+bad); msg != commandInvalidTemplate {
			t.Errorf("%s: %s", bad, msg)
		}
	}
	for _, input := range []string{"[\"safe\",5]", "[\"unterminated\"", "\"unterminated", "[null]"} {
		if _, msg := expandResourceTemplate(t.Context(), promptAnswers(t, input), "a", base+"/{q}"); msg != commandInvalidTemplate {
			t.Error(input, msg)
		}
	}
}

func TestResourceCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	defer storage.CloseDatabase()
	manager, h := commandFixture(t, "a")
	impl := &mcp.Implementation{Name: "test", Version: "1"}
	server := mcp.NewServer(impl, nil)
	var reads atomic.Int32
	handler := func(_ context.Context, r *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		reads.Add(1)
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: r.Params.URI, Text: "managed preview"}}}, nil
	}
	for _, name := range []string{"a", "b", "c"} {
		server.AddResource(&mcp.Resource{Name: name, URI: "file:///" + name}, handler)
	}
	server.AddResourceTemplate(&mcp.ResourceTemplate{Name: "item", URITemplate: "file:///item/{id}"}, handler)
	a, b := mcp.NewInMemoryTransports()
	ss, err := server.Connect(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := NewClient(config.MCPServerConfig{Name: "a"}, false)
	client.session, err = mcp.NewClient(impl, nil).Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	manager.clients["a"] = client
	manager.order = []string{"a"}
	run := func(input string, answers ...string) string {
		h.Ask = promptAnswers(t, answers...)
		return manager.RunCommand(t.Context(), ParseCommand(input), h)
	}
	for _, tc := range []struct {
		input   string
		answers []string
	}{
		{"read a file:///a", nil},
		{"resources a", []string{"Next", "first", "Read"}},
		{"templates a", []string{"first", "雪", "Read"}},
	} {
		if got := run(tc.input, tc.answers...); !strings.Contains(got, "managed preview") {
			t.Fatal(tc.input, got)
		}
	}
	for _, answers := range [][]string{{"Cancel"}, {"first", "Cancel"}} {
		if got := run("resources a", answers...); got != MCPCommandCancelled {
			t.Fatal(got)
		}
	}
	if got := run("templates a", "first", "Cancel"); got != MCPCommandCancelled {
		t.Fatal(got)
	}
	h.Ask = func(_ context.Context, q string, options []string, _ bool) (string, error) {
		if strings.Contains(q, "URI:") {
			if !strings.Contains(q, "file:///a") {
				t.Fatal(q)
			}
			manager.Disconnect("a")
		}
		return options[0], nil
	}
	if got := manager.RunCommand(t.Context(), ParseCommand("resources a"), h); strings.Contains(got, "managed preview") || reads.Load() != 3 {
		t.Fatal(got, reads.Load())
	}
}
