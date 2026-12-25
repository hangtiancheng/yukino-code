package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/http_server"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/logger"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/server"
)

func main() {
	if err := run(); err != nil {
		logger.Error("fatal error during startup", logger.Err(err))
		os.Exit(1)
	}
}

func run() error {
	opts, err := parseOptions(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := opts.loadConfig(); err != nil {
		return err
	}
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	mcpServer := server.New()
	server.InitModules(ctx)
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.ShutdownModules(shutdownCtx)
	}()

	if opts.http || cfg.Transport == "http" {
		addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
		return http_server.Listen(ctx, addr, mcpServer)
	}

	logger.Info("MCP stdio server connected")
	err = mcpServer.Run(ctx, &mcp.StdioTransport{})
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type options struct {
	configPath     string
	configExplicit bool
	http           bool
}

func (opts options) loadConfig() error {
	if err := config.LoadFile(opts.configPath); err != nil {
		if opts.configExplicit || !errors.Is(err, os.ErrNotExist) {
			return err
		}
		logger.Info("configuration file not found; using defaults", "path", opts.configPath)
	}
	return nil
}

func parseOptions(args []string) (options, error) {
	var opts options
	flags := flag.NewFlagSet("yukino-mcp", flag.ContinueOnError)
	flags.StringVar(&opts.configPath, "config", config.DefaultPath, "JSON/JSONC configuration file")
	flags.BoolVar(&opts.http, "http", false, "use HTTP transport instead of configured transport")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			opts.configExplicit = true
		}
	})
	if flags.NArg() != 0 {
		return opts, errors.New("unexpected positional arguments")
	}
	return opts, nil
}
