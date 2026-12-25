package http_server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestStreamableGetPreservesStatusWithoutExtraWriteHeader(t *testing.T) {
	var logs bytes.Buffer
	server := mcp.NewServer(&mcp.Implementation{Name: "yukino-mcp-test", Version: "0.0.1"}, nil)
	httpServer := httptest.NewUnstartedServer(Handler(server))
	httpServer.Config.ErrorLog = log.New(&logs, "", 0)
	httpServer.Start()
	t.Cleanup(httpServer.Close)

	response, err := http.Get(httpServer.URL + "/mcp")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", response.StatusCode)
	}
	if strings.Contains(logs.String(), "superfluous response.WriteHeader") {
		t.Fatalf("handler wrote the status twice:\n%s", logs.String())
	}
}

func TestStreamablePostReturnsStatelessJSON(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	response := httptest.NewRecorder()
	Handler(server).ServeHTTP(response, req)

	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected response: %d %v %s", response.Code, response.Header(), response.Body)
	}
	if id := response.Header().Get("Mcp-Session-Id"); id != "" {
		t.Fatalf("stateless response returned session %q", id)
	}
	var reply struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &reply); err != nil || reply.ID != 1 || reply.Result == nil {
		t.Fatalf("unexpected ping response: %s", response.Body)
	}
}

func TestCrossSitePostsAreForbidden(t *testing.T) {
	handler := Handler(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil))
	for _, path := range []string{"/mcp", "/sse", "/messages"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != http.StatusForbidden {
			t.Errorf("POST %s: status = %d, want 403", path, response.Code)
		}
	}
}

type recordingTransport struct{ endpoint chan string }

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == "POST" {
		select {
		case r.endpoint <- req.URL.RequestURI():
		default:
		}
	}
	return http.DefaultTransport.RoundTrip(req)
}

func TestLegacySSEUsesTSMessageRouteAndCleansUp(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	httpServer := httptest.NewServer(Handler(server))
	defer httpServer.Close()
	recorder := &recordingTransport{endpoint: make(chan string, 10)}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.SSEClientTransport{Endpoint: httpServer.URL + "/sse", HTTPClient: &http.Client{Transport: recorder}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := <-recorder.endpoint
	if !strings.HasPrefix(endpoint, "/messages?sessionId=") {
		t.Fatalf("legacy endpoint: %s", endpoint)
	}
	if _, err := session.ListTools(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	// Closing the SSE stream removes the session; no stale transport can accept a POST.
	deadline := time.Now().Add(time.Second)
	for {
		response, err := http.Post(httpServer.URL+endpoint, "application/json", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode == http.StatusBadRequest {
			if !strings.Contains(string(body), "Unknown session") {
				t.Fatalf("unknown session: %s", body)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("closed SSE session remains registered")
		}
		time.Sleep(time.Millisecond)
	}
}
