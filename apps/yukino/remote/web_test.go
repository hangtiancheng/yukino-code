package remote

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestBrowserBundleServesEveryArtifact(t *testing.T) {
	t.Chdir(t.TempDir())
	server := &Server{}
	err := fs.WalkDir(browserBundle, "browser/dist", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		t.Run(name, func(t *testing.T) {
			expected, err := browserBundle.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			server.handleIndex(response, httptest.NewRequest(http.MethodGet, "/"+strings.TrimPrefix(name, "browser/dist/"), nil))
			if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), expected) {
				t.Fatalf("artifact response: status=%d, bytes=%d; expected %d bytes", response.Code, response.Body.Len(), len(expected))
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func browserEntryAsset(t testing.TB, extension string) string {
	t.Helper()
	index, err := browserBundle.ReadFile("browser/dist/index.html")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?:src|href)="(/static/[^"]+\.` + extension + `)"`).FindSubmatch(index)
	if match == nil {
		t.Fatalf("missing %s entry in browser HTML", extension)
	}
	return string(match[1])
}

func TestBrowserAssetContentTypes(t *testing.T) {
	server := &Server{}
	for _, test := range []struct {
		url         string
		contentType string
	}{
		{"/index.html", "text/html; charset=utf-8"},
		{"/manifest.webmanifest", "application/manifest+json"},
		{"/sw.js", "application/javascript; charset=utf-8"},
		{"/pwa-192x192.png", "image/png"},
		{"/pwa-512x512.png", "image/png"},
		{"/maskable-icon-512x512.png", "image/png"},
		{browserEntryAsset(t, "js"), "application/javascript; charset=utf-8"},
		{browserEntryAsset(t, "css"), "text/css; charset=utf-8"},
	} {
		t.Run(test.url, func(t *testing.T) {
			response := httptest.NewRecorder()
			server.handleIndex(response, httptest.NewRequest(http.MethodGet, test.url, nil))
			if actual := response.Header().Get("Content-Type"); actual != test.contentType {
				t.Fatalf("Content-Type = %q, want %q", actual, test.contentType)
			}
		})
	}
}

func TestBrowserEntryAndSPAFallback(t *testing.T) {
	index, err := browserBundle.ReadFile("browser/dist/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(index, []byte(`href="/manifest.webmanifest"`)) {
		t.Fatal("browser entry must link the web app manifest")
	}
	server := &Server{}
	for _, route := range []string{"/", "/index.html", "/sessions/example", "/static/missing.js", "/../../server.go", "/.secret", "/.env/static/index.js", "/%2e%2e%2fstatic/index.js", "/static/"} {
		t.Run(route, func(t *testing.T) {
			response := httptest.NewRecorder()
			server.handleIndex(response, httptest.NewRequest(http.MethodGet, route, nil))
			if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), index) {
				t.Fatalf("route %q did not receive the SPA entry: status=%d", route, response.Code)
			}
			if actual := response.Header().Get("Content-Type"); actual != "text/html; charset=utf-8" {
				t.Fatalf("Content-Type = %q", actual)
			}
		})
	}
}

func TestBrowserAssetHEADAndRange(t *testing.T) {
	url := browserEntryAsset(t, "js")
	asset, err := browserBundle.ReadFile("browser/dist" + url)
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{}
	head := httptest.NewRecorder()
	server.handleIndex(head, httptest.NewRequest(http.MethodHead, url, nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(len(asset)) {
		t.Fatalf("invalid HEAD response: status=%d, headers=%v, bytes=%d", head.Code, head.Header(), head.Body.Len())
	}
	request := httptest.NewRequest(http.MethodGet, url, nil)
	request.Header.Set("Range", "bytes=0-15")
	partial := httptest.NewRecorder()
	server.handleIndex(partial, request)
	if partial.Code != http.StatusPartialContent || !bytes.Equal(partial.Body.Bytes(), asset[:16]) {
		t.Fatalf("invalid range response: status=%d, bytes=%d", partial.Code, partial.Body.Len())
	}
}

func BenchmarkBrowserAsset(b *testing.B) {
	server := &Server{}
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		b.Run(method, func(b *testing.B) {
			request := httptest.NewRequest(method, browserEntryAsset(b, "js"), nil)
			response := httptest.NewRecorder()
			response.Body = nil
			b.ReportAllocs()
			for b.Loop() {
				server.handleIndex(response, request)
			}
		})
	}
}

func TestBrowserCacheValidation(t *testing.T) {
	server := &Server{}
	request := func(method, path, tag string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if tag != "" {
			req.Header.Set("If-None-Match", tag)
			req.Header.Set("Cache-Control", "max-age=0")
		}
		recorder := httptest.NewRecorder()
		server.handleIndex(recorder, req)
		return recorder
	}
	asset := browserEntryAsset(t, "js")
	head := request(http.MethodHead, asset, "")
	tag := head.Header().Get("ETag")
	if tag == "" || head.Header().Get("Cache-Control") != "public, max-age=0" {
		t.Fatal(head.Header())
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		cached := request(method, asset+"?query", tag)
		if cached.Code != http.StatusNotModified || cached.Body.Len() != 0 || cached.Header().Get("ETag") != tag {
			t.Fatal(method, cached.Code, cached.Header())
		}
	}
	index := request(http.MethodGet, "/session/123", tag)
	if index.Code != http.StatusOK || index.Body.Len() == 0 || index.Header().Get("ETag") == tag {
		t.Fatal(index.Code, index.Header())
	}
	if got := request(http.MethodGet, "/", index.Header().Get("ETag")); got.Code != http.StatusNotModified {
		t.Fatal(got.Code)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if got := request(method, asset, ""); got.Code != http.StatusNotFound {
			t.Fatal(method, got.Code)
		}
	}
}
