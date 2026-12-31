package http_server

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

func TestStatelessHTTPNegotiation(t *testing.T) {
	handler := Handler(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil))
	for _, method := range []string{"GET", "HEAD", "DELETE", "PATCH", "PUT", "OPTIONS"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, "/mcp", nil))
		if response.Code != 405 || response.Header().Get("Allow") != "POST" {
			t.Errorf("%s: %v", method, response)
		}
	}
	for _, accept := range []string{"", "*/*", "application/json", "text/event-stream"} {
		r := httptest.NewRequest("POST", "/mcp", nil)
		r.Header.Set("Accept", accept)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		if response.Code != 406 {
			t.Errorf("Accept %q: %d", accept, response.Code)
		}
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
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusForbidden {
		t.Fatalf("POST /mcp: status = %d, want 403", response.Code)
	}
}

func TestOnlyStreamableEndpointIsServed(t *testing.T) {
	handler := Handler(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil))
	for _, path := range []string{"/sse", "/messages?sessionId=test"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(method, path, nil))
			if response.Code != http.StatusNotFound {
				t.Errorf("%s %s: status = %d, want 404", method, path, response.Code)
			}
		}
	}
}
