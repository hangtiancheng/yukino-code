package remote

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

//go:embed browser/dist
var browserBundle embed.FS

var browserMIMETypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "application/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".png":         "image/png",
	".svg":         "image/svg+xml",
	".ico":         "image/x-icon",
	".json":        "application/json; charset=utf-8",
	".webmanifest": "application/manifest+json",
	".woff2":       "font/woff2",
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	clients := len(s.conns)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "remote": true, "clients": clients})
}

// handleAuth lets the browser probe token validity on reconnect without
// opening a WebSocket, mirroring the TS GET /auth endpoint.
func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	status, _ := authorizeWebSocket(r, "/auth", s.accessToken)
	if status == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(status)
}

// Cache validators only for files in the immutable bundle. Each request gets
// its own seek position for ranges without copying the embedded file.
var browserETags sync.Map

func browserAsset(name string) (io.ReadSeekCloser, string) {
	const index = "index.html"
	if !fs.ValidPath(name) || strings.HasPrefix(name, ".") || strings.Contains(name, "/.") {
		name = index
	}
	for {
		if file, err := browserBundle.Open("browser/dist/" + name); err == nil {
			if reader, ok := file.(io.ReadSeekCloser); ok {
				return reader, name
			}
			file.Close()
		}
		if name == index {
			return nil, ""
		}
		name = index
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	reader, name := browserAsset(strings.TrimPrefix(r.URL.Path, "/"))
	if reader == nil {
		http.NotFound(w, r)
		return
	}
	defer reader.Close()
	tag, ok := browserETags.Load(name)
	if !ok {
		hash := sha256.New()
		if _, err := io.Copy(hash, reader); err != nil {
			http.Error(w, "Cannot read browser asset", http.StatusInternalServerError)
			return
		}
		tag = fmt.Sprintf("\"%x\"", hash.Sum(nil))
		browserETags.Store(strings.Clone(name), tag)
	}
	w.Header().Set("ETag", tag.(string))
	w.Header().Set("Cache-Control", "public, max-age=0")
	contentType := browserMIMETypes[path.Ext(name)]
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	http.ServeContent(w, r, name, time.Time{}, reader)
}
