// Package http_server serves MCP over Streamable HTTP.
package http_server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/logger"
)

// Handler serves stateless JSON Streamable HTTP at /mcp.
func Handler(server *mcp.Server) http.Handler {
	getServer := func(*http.Request) *mcp.Server { return server }
	streamable := mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	mux := http.NewServeMux()
	post := http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept := strings.Join(r.Header.Values("Accept"), ",")
		if !strings.Contains(accept, "application/json") || !strings.Contains(accept, "text/event-stream") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotAcceptable)
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","error":{"code":-32000,"message":"Not Acceptable: Client must accept both application/json and text/event-stream"},"id":null}`))
			return
		}
		streamable.ServeHTTP(w, r)
	}))
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte(`{"error":"Method Not Allowed"}`))
			return
		}
		post.ServeHTTP(w, r)
	})
	return mux
}

// Listen serves in the foreground until ctx is canceled, then drains requests
// and closes MCP sessions.
func Listen(ctx context.Context, addr string, server *mcp.Server) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen for MCP requests: %w", err)
	}
	defer listener.Close()
	defer func() {
		for session := range server.Sessions() {
			_ = session.Close()
		}
	}()

	baseCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	httpServer := &http.Server{
		Handler:           Handler(server),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
	}
	logger.Info("MCP HTTP server listening",
		"addr", listener.Addr().String(),
		"streamableHttp", "POST /mcp",
	)

	finished := make(chan error, 1)
	go func() { finished <- httpServer.Serve(listener) }()
	select {
	case <-ctx.Done():
	case err := <-finished:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	}
	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		_ = httpServer.Close()
		return fmt.Errorf("drain MCP requests: %w", err)
	}
	return nil
}
