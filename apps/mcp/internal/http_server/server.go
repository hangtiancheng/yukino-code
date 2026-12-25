// Package http_server serves MCP over Streamable HTTP and legacy SSE.
package http_server

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/logger"
)

// Handler serves stateless JSON Streamable HTTP at /mcp and legacy SSE at /sse.
func Handler(server *mcp.Server) http.Handler {
	getServer := func(*http.Request) *mcp.Server { return server }
	streamable := mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	protection := http.NewCrossOriginProtection()
	sse := protection.Handler(newLegacySSE(server))

	mux := http.NewServeMux()
	mux.Handle("/mcp", protection.Handler(streamable))
	mux.Handle("/sse", sse)
	mux.Handle("/messages", sse)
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
		"sse", "GET /sse, POST /messages?sessionId=...",
	)
	log.Printf("MCP HTTP listening on http://%s (POST /mcp, GET /sse, POST /messages?sessionId=...)", listener.Addr())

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
