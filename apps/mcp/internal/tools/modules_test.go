package tools_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/server"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connectServer(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	host := server.New()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := host.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestModuleSchemasRegister(t *testing.T) {
	cs := connectServer(t)
	ctx := t.Context()
	caps := cs.InitializeResult().Capabilities
	if caps.Logging != nil || caps.Tools == nil || caps.Resources == nil {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	listed, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 15 {
		t.Fatalf("got %d tools, want 15", len(listed.Tools))
	}
	raw, err := os.ReadFile("contracts.json")
	if err != nil {
		t.Fatal(err)
	}
	var contracts map[string]map[string]any
	if err := json.Unmarshal(raw, &contracts); err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != len(contracts) {
		t.Fatalf("server has %d tools, contracts have %d", len(listed.Tools), len(contracts))
	}
	for _, tool := range listed.Tools {
		if tool.Name == tools.DocsTool {
			contracts[tool.Name]["description"] = strings.ReplaceAll(contracts[tool.Name]["description"].(string), "{{docs_dir}}", config.Load().DocsDir)
		}
		serialized, _ := json.Marshal(tool)
		var actual map[string]any
		_ = json.Unmarshal(serialized, &actual)
		for _, key := range []string{"title", "description", "inputSchema", "annotations", "_meta"} {
			if !reflect.DeepEqual(actual[key], contracts[tool.Name][key]) {
				t.Errorf("%s %s differs from TS contract", tool.Name, key)
			}
		}
	}
	for _, test := range []struct {
		name  string
		args  map[string]any
		valid bool
	}{
		{tools.CreateApp, map[string]any{"html": "<p>中文</p>", "title": strings.Repeat("中", 60)}, true},
		{tools.CreateApp, map[string]any{"html": "<p/>", "title": strings.Repeat("😀", 121)}, false},
		{tools.CreateApp, map[string]any{"html": "<p/>", "title": ""}, false},
		{tools.KafkaTool, map[string]any{"operation": "invalid"}, false},
		{tools.Prometheus, map[string]any{"path": "/", "method": "CONNECT"}, false},
		{tools.DocsTool, map[string]any{"query": "hello", "top_k": 11}, false},
		{tools.MySQLTool, map[string]any{"sql": "SELECT 1", "connection_url": " \ufeff "}, false},
	} {
		result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: test.name, Arguments: test.args})
		if err != nil || result.IsError == test.valid {
			t.Errorf("%s arguments %#v: err=%v result=%+v", test.name, test.args, err, result)
		}
	}
}

func TestTSDefaultsTrimAndUnknownKeys(t *testing.T) {
	for _, name := range []string{tools.PostgresTool, tools.MySQLTool} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
			type input struct {
				Connection string `json:"connection_url"`
				SQL        string `json:"sql"`
				Params     []any  `json:"params"`
				Unknown    string `json:"unknown"`
			}
			var received input
			tools.AddTool(server, name, func(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, any, error) {
				received = in
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "ok"}}}, nil, nil
			})
			ct, st := mcp.NewInMemoryTransports()
			ss, err := server.Connect(ctx, st, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer ss.Close()
			client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
			cs, err := client.Connect(ctx, ct, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cs.Close()
			result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: map[string]any{"connection_url": "\ufeff postgres://localhost/db \ufeff", "sql": "SELECT 1", "unknown": "strip"}})
			if err != nil || result.IsError || received.Connection != "postgres://localhost/db" || received.Params == nil || received.Unknown != "" {
				t.Fatalf("Zod semantics: %#v err=%v result=%+v", received, err, result)
			}
		})
	}
}

func TestHTTPToolsThroughServer(t *testing.T) {
	previous := config.Load()
	t.Cleanup(func() { config.Set(previous) })
	config.Set(config.FromEnv(map[string]string{
		"MINIO_ACCESS_KEY": "test", "MINIO_SECRET_KEY": "test", "GRAFANA_TOKEN": "grafana", "PROMETHEUS_TOKEN": "prometheus",
	}))
	client := connectServer(t)
	for _, tc := range []struct {
		name, key, method, path, authorization, body, response string
		args                                                   map[string]any
		isError                                                bool
	}{
		{tools.Prometheus, "base_url", "GET", "/api/v1/alerts", "Bearer prometheus", "", `{"status":"error"}`, map[string]any{}, true},
		{tools.Grafana, "base_url", "GET", "/api/health", "Bearer grafana", "", `{"database":"ok"}`, map[string]any{}, false},
		{tools.Clickhouse, "connection_url", "POST", "/", "", "SELECT 1", `{"data":[{"n":1}]}`, map[string]any{"sql": "SELECT 1"}, false},
		{tools.EtcdTool, "base_url", "POST", "/v3/kv/range", "", `{"key":"YQ=="}`, `{"kvs":[{"key":"YQ==","value":"77u/QQ=="}]}`, map[string]any{"body": map[string]string{"key": "a"}}, false},
		{tools.MilvusTool, "base_url", "POST", "/v2/vectordb/collections/list", "Bearer token", `{"dbName":"db"}`, `{"code":100}`, map[string]any{"database": "db", "token": "token"}, true},
		{tools.MinioTool, "endpoint", "GET", "/data/folder/../file", "AWS4-HMAC-SHA256 Credential=test/", "", "storage", map[string]any{"bucket": "data", "key": "folder/../file"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil || r.Method != tc.method || r.URL.Path != tc.path || string(body) != tc.body || !strings.HasPrefix(r.Header.Get("Authorization"), tc.authorization) {
					t.Errorf("unexpected request %s %s body %q error %v", r.Method, r.URL.Path, body, err)
				}
				_, _ = io.WriteString(w, tc.response)
			}))
			defer backend.Close()
			tc.args[tc.key] = backend.URL
			result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
			if err != nil || result.IsError != tc.isError || len(result.Content) != 1 {
				t.Fatalf("unexpected result %+v, err %v", result, err)
			}
			encoded, err := json.Marshal(result.StructuredContent)
			if err != nil || string(encoded) != result.Content[0].(*mcp.TextContent).Text {
				t.Fatalf("text and structured result differ: %+v, err %v", result, err)
			}
			var payload struct {
				Status int `json:"status_code"`
				Data   struct {
					Pairs []struct{ Key, Value string } `json:"kvs"`
				} `json:"data"`
			}
			if err := json.Unmarshal(encoded, &payload); err != nil || payload.Status != 200 {
				t.Fatalf("response: %s, err %v", encoded, err)
			}
			if tc.name == tools.EtcdTool {
				pairs := payload.Data.Pairs
				if len(pairs) != 1 || pairs[0].Key != "a" || pairs[0].Value != "\ufeffA" {
					t.Fatalf("etcd byte fields: %v", pairs)
				}
			}
		})
	}
}

func TestHTTPToolRequests(t *testing.T) {
	previous := config.Load()
	t.Cleanup(func() { config.Set(previous) })
	config.Set(config.FromEnv(map[string]string{"MINIO_ACCESS_KEY": "test", "MINIO_SECRET_KEY": "test"}))
	client := connectServer(t)
	var encoded bytes.Buffer
	writer := gzip.NewWriter(&encoded)
	if _, err := io.WriteString(writer, `{"message":"moved"}`); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "PUT /api":
			w.Header().Set("Location", "/other")
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusFound)
			_, _ = w.Write(encoded.Bytes())
		case "GET /data/gzip":
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(encoded.Bytes())
		case "PUT /data/item":
			w.Header().Set("Location", "/other")
			w.WriteHeader(http.StatusTemporaryRedirect)
			_, _ = io.WriteString(w, "moved")
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer backend.Close()
	call := func(t *testing.T, name string, args map[string]any, wantError bool) map[string]any {
		t.Helper()
		result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError != wantError {
			t.Fatalf("%s: %+v, err %v", name, result, err)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	t.Run("duplicate header", func(t *testing.T) {
		args := map[string]any{"base_url": backend.URL, "headers": map[string]string{"Authorization": "one", "authorization": "two"}}
		result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: tools.Grafana, Arguments: args})
		if err != nil || !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "unique ignoring case") {
			t.Fatalf("validation: %+v, err %v", result, err)
		}
	})
	t.Run("redirect", func(t *testing.T) {
		result := call(t, tools.Grafana, map[string]any{
			"base_url": backend.URL, "path": "/root/../api", "method": "PUT",
			"body": map[string]string{"name": "test"}, "headers": map[string]string{"Accept-Encoding": "gzip"},
		}, true)
		if result["status_code"] != float64(302) || !reflect.DeepEqual(result["data"], map[string]any{"message": "moved"}) {
			t.Fatalf("redirect: %+v", result)
		}
		result = call(t, tools.MinioTool, map[string]any{"endpoint": backend.URL, "bucket": "data", "key": "item", "method": "PUT", "body": "a"}, true)
		if result["status_code"] != float64(307) || result["body"] != "moved" {
			t.Fatalf("signed redirect: %+v", result)
		}
	})
	t.Run("encoded object", func(t *testing.T) {
		args := map[string]any{"endpoint": backend.URL, "bucket": "data", "key": "gzip"}
		result := call(t, tools.MinioTool, args, false)
		if result["body_base64"] != base64.StdEncoding.EncodeToString(encoded.Bytes()) || result["size"] != float64(encoded.Len()) {
			t.Fatalf("inline: %+v", result)
		}
		target := filepath.Join(t.TempDir(), "object.gz")
		args["headers"] = map[string]string{"Accept-Encoding": "gzip"}
		args["save_path"] = target
		result = call(t, tools.MinioTool, args, false)
		data, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(data, encoded.Bytes()) || result["saved_bytes"] != float64(encoded.Len()) || result["body"] != nil {
			t.Fatalf("download: %+v, err %v", result, err)
		}
	})
}
