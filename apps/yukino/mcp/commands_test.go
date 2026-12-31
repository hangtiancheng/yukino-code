package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCommandParsing(t *testing.T) {
	for input, want := range map[string]Command{
		"":                           {Action: "status"},
		"status":                     {Action: "status"},
		"connect '雪 $HOME; a|b'":     {Action: "connect", Server: "雪 $HOME; a|b"},
		"disconnect a\\ b":           {Action: "disconnect", Server: "a b"},
		"login \"a\\\"b\"":           {Action: "login", Server: "a\"b"},
		"logout 'C:\\test'":          {Action: "logout", Server: "C:\\test"},
		"reload":                     {Action: "reload"},
		"reload a":                   {Action: "reload", Server: "a"},
		"read a file:///b":           {Action: "read", Server: "a", URI: "file:///b"},
		"read memory://b":            {Action: "read", URI: "memory://b"},
		"exposure a deferred read.*": {Action: "exposure", Server: "a", Exposure: "deferred", Tool: "read.*"},
		"exposure hidden":            {Action: "exposure", Exposure: "hidden"},
		"exposure direct tool":       {Action: "exposure", Exposure: "direct", Tool: "tool"},
	} {
		if got := ParseCommand(input); got != want {
			t.Errorf("%q: %+v", input, got)
		}
	}
	var empty *Manager
	for _, input := range []string{"unknown", "connect a b", "status a b", "login a b", "resources a b", "templates a b", "logout a b", "read", "read a b c", "exposure", "exposure server eager", "exposure server hidden tool extra", "connect \"unterminated", "help extra", "connect ''", strings.Repeat("x", 32769)} {
		if got := empty.RunCommand(t.Context(), ParseCommand(input), CommandHost{}); got != commandInvalid {
			t.Fatalf("%.30s: %s", input, got)
		}
	}
	for _, uri := range []string{"ui://fixture", "UI://fixture", "relative-file", "https://user:pass@fixture.invalid", "file:///{a}", "file:///a\x7fb", "https://example.invalid/a b"} {
		if got := empty.RunCommand(t.Context(), Command{Action: "read", URI: uri}, CommandHost{}); got != commandInvalidURI {
			t.Fatalf("%s: %s", uri, got)
		}
	}
}

func commandFixture(t *testing.T, names ...string) (*Manager, CommandHost) {
	t.Helper()
	m := NewManager(false)
	disabled := false
	for _, name := range names {
		m.configs[name] = config.MCPServerConfig{Name: name, URL: "https://fixture.invalid/?key=SECRET", Enabled: &disabled, OAuth: &config.MCPOAuthConfig{}, Exposure: "direct"}
	}
	reg := tools.NewRegistry()
	RegisterResourceTools(reg, m)
	h := CommandHost{SessionID: "command-test", Registry: reg, Checker: permissions.NewChecker(nil, permissions.NewRuleEngine(t.TempDir()), permissions.ModeBypass),
		Ask: func(context.Context, string, []string, bool) (string, error) {
			t.Fatal("unexpected dialog")
			return "", nil
		}}
	t.Cleanup(m.DisconnectAll)
	return m, h
}

func TestCommandStatusAndSelection(t *testing.T) {
	m, h := commandFixture(t, "a", "b", "雪", "雪 2")
	run := func(input string) string { return m.RunCommand(t.Context(), ParseCommand(input), h) }
	if got := run("status a"); strings.Contains(got, "SECRET") || !strings.Contains(got, "source=global; owner=\"user-config\"") || !strings.Contains(got, "OAuth configured") || !strings.Contains(got, "exposure=direct") || !strings.Contains(got, "disabled") || strings.Contains(got, "雪") {
		t.Fatal(got)
	}
	if got := run("help"); got != MCPCommandHelp {
		t.Fatal(got)
	}
	for _, action := range []string{"connect", "reload", "status", "login", "logout", "resources"} {
		if got := run(action + " missing"); got != MCPCommandUnknownServer {
			t.Fatal(got)
		}
	}
	var empty *Manager
	if got := empty.RunCommand(t.Context(), ParseCommand("connect"), h); got != MCPCommandNoServers {
		t.Fatal(got)
	}
	page := 0
	h.Ask = func(_ context.Context, q string, options []string, custom bool) (string, error) {
		page++
		if q != MCPCommandSelectServer || custom {
			t.Fatal(q)
		}
		if page == 1 {
			if !slices.Equal(options, []string{"1. \"a\"", "2. \"b\"", "Next", "Cancel"}) {
				t.Fatal(options)
			}
			return MCPCommandNext, nil
		}
		if !slices.Equal(options, []string{"1. \"雪\"", "2. \"雪 2\"", "Cancel"}) {
			t.Fatal(options)
		}
		return options[1], nil
	}
	if got := run("disconnect"); page != 2 || got != "MCP disconnect completed for \"雪 2\"." {
		t.Fatal(got)
	}
	for _, answer := range []string{"Cancel", "missing", ""} {
		h.Ask = func(context.Context, string, []string, bool) (string, error) { return answer, nil }
		if got := run("disconnect"); got != MCPCommandCancelled && got != MCPCommandInvalidAnswer {
			t.Fatal(got)
		}
	}
	h.Ask = func(context.Context, string, []string, bool) (string, error) {
		m.Unregister("a")
		return "1. \"a\"", nil
	}
	if got := run("disconnect"); got != commandStale && got != MCPCommandCancelled {
		t.Fatal(got)
	}
}

func TestExposureCommand(t *testing.T) {
	m, h := commandFixture(t, "a")
	cfg := m.configs["a"]
	original := []config.MCPExposureRule{{Tool: "read.*", Exposure: "hidden"}, {Tool: "read.doc", Exposure: "direct"}, {Tool: "*", Exposure: "deferred"}}
	cfg.ToolExposure = original
	m.configs["a"] = cfg
	run := func(args string) string { return m.RunCommand(t.Context(), ParseCommand("exposure a "+args), h) }
	h.Ask = func(context.Context, string, []string, bool) (string, error) { return "Apply", nil }
	for _, args := range []string{"code-mode read.doc", "direct find", "hidden"} {
		if got := run(args); !strings.Contains(got, "completed") {
			t.Fatal(got)
		}
	}
	got := m.configs["a"]
	want := slices.Clone(original)
	want[1].Exposure = "code-mode"
	want = append(want, config.MCPExposureRule{Tool: "find", Exposure: "direct"})
	if got.Exposure != "hidden" || !slices.Equal(got.ToolExposure, want) || original[1].Exposure != "direct" {
		t.Fatal(got)
	}
	h.Checker = permissions.NewChecker(nil, permissions.NewRuleEngine(t.TempDir()), permissions.ModePlan)
	if msg := run("direct"); msg != MCPCommandFailed {
		t.Fatal(msg)
	}
	h.Checker = permissions.NewChecker(nil, permissions.NewRuleEngine(t.TempDir()), permissions.ModeBypass)
	h.Ask = func(context.Context, string, []string, bool) (string, error) { return "Cancel", nil }
	if msg := run("direct"); msg != MCPCommandCancelled {
		t.Fatal(msg)
	}
	h.Ask = func(context.Context, string, []string, bool) (string, error) { m.Disconnect("a"); return "Apply", nil }
	if msg := run("direct"); strings.Contains(msg, "completed") || m.configs["a"].Exposure != "hidden" {
		t.Fatal(msg)
	}
}

func TestNamedServerCommandLifecycle(t *testing.T) {
	m, h := commandFixture(t)
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	server.AddTool(&mcp.Tool{Name: "echo", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "text"}}, StructuredContent: map[string]any{"key": "value"}}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	ts := httptest.NewServer(handler)
	defer ts.Close()
	m.configs["a"] = config.MCPServerConfig{Name: "a", URL: ts.URL}
	run := func(action string) {
		t.Helper()
		got := m.RunCommand(t.Context(), ParseCommand(action+" a"), h)
		if !strings.Contains(got, "completed") {
			t.Fatal(got)
		}
		if (m.GetClient("a") != nil) != (action != "disconnect") || (h.Registry.Get(BuildMCPToolName("a", "echo")) != nil) != (action != "disconnect") {
			t.Fatal(action)
		}
	}
	run("connect")
	first := m.GetClient("a")
	result, err := first.CallTool(t.Context(), "echo", map[string]any{})
	if err != nil || len(result.RawContent) != 1 || result.StructuredContent["key"] != "value" || result.Output != "text" {
		t.Fatal("missing MCP result fields", result, err)
	}
	run("reload")
	if first == m.GetClient("a") {
		t.Fatal("connection was not replaced")
	}
	run("disconnect")
	var attempts atomic.Int32
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		http.Error(w, "SECRET", http.StatusForbidden)
	}))
	defer bad.Close()
	m.configs["a"] = config.MCPServerConfig{Name: "a", URL: bad.URL}
	if got := m.RunCommand(t.Context(), ParseCommand("connect a"), h); got != MCPCommandFailed || attempts.Load() != 1 {
		t.Fatal(got, attempts.Load())
	}
	if got := m.RunCommand(t.Context(), ParseCommand("status a"), h); !strings.Contains(got, MCPAuthRequiredMessage) || strings.Contains(got, "SECRET") || attempts.Load() != 1 {
		t.Fatal(got)
	}
}

func TestLoginCommand(t *testing.T) {
	const authorize = "https://example.invalid/authorize?state=unique"
	const callback = "http://localhost/callback?state=unique&code=test"
	for _, tc := range []struct {
		name, url, answer, want string
		submitted               bool
	}{
		{"loopback", authorize, MCPCommandWait, "completed", false},
		{"paste", authorize, callback, "completed", true},
		{"wrong state", authorize, callback + "x", MCPCommandFailed, true},
		{"wrong redirect", authorize, "http://localhost/wrong", MCPCommandFailed, true},
		{"code", authorize, "code", MCPCommandFailed, false},
		{"cancel", authorize, MCPCommandCancel, MCPCommandCancelled, false},
		{"closed", authorize, "", MCPCommandCancelled, false},
		{"secret", "https://example.invalid/auth?token=SECRET", "", MCPCommandFailed, false},
		{"http", "http://example.invalid/auth", "", MCPCommandFailed, false},
		{"timeout", authorize, callback, MCPCommandInvalidOAuth, false},
		{"revoked", authorize, callback, MCPCommandCancelled, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				submissions := 0
				ask := func(_ context.Context, q string, options []string, custom bool) (string, error) {
					if !custom || !strings.Contains(q, authorize) || !slices.Equal(options, []string{MCPCommandWait, MCPCommandCancel}) {
						t.Fatal(q, options)
					}
					switch tc.name {
					case "timeout":
						time.Sleep(MCPOAuthCallbackTTL + time.Second)
					case "closed":
						return "", context.Canceled
					case "revoked":
						cancel()
					}
					return tc.answer, nil
				}
				got := loginCommand(ctx, "a", ask, func(_ context.Context, _ string, show func(string, func(string) error) error) error {
					err := show(tc.url, func(value string) error {
						submissions++
						if value != callback {
							return errors.New("invalid")
						}
						return nil
					})
					if err != nil {
						return errors.New("normalized")
					}
					return nil
				})
				if !strings.Contains(got, tc.want) || (submissions == 1) != tc.submitted || submissions > 1 {
					t.Fatal(got, submissions)
				}
			})
		})
	}
}
