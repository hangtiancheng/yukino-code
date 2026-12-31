package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
)

func runRpcMode(mode cliMode, cfg *config.AppConfig, hookCfgs []config.HookConfig) int {
	wd, o := mode.Cwd, mode.Print
	p, err := o.provider(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		return 1
	}
	var systemPrompt string
	if o.SystemPrompt != "" || o.SystemPromptFile != "" || o.AppendSystemPromptFile != "" {
		systemPrompt, err = o.systemPrompt(wd, p.Model)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %s\n", err)
			return 1
		}
	}
	if o.Config == "" {
		o.Config = config.GlobalConfigPath()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if o.Provider == "" {
		p = nil
	}
	options := yukino.AgentSessionOptions{
		Model: o.Model, Thinking: o.Thinking,
		Cwd: wd, SessionID: mode.SessionID, NoPersist: o.NoPersist, InputSource: "rpc",
		ConfigPath: o.Config, Config: cfg, Provider: p, SystemPrompt: systemPrompt, HookConfigs: hookCfgs,
		PermissionMode: o.PermissionMode, Tools: o.Tools, ExcludeTools: o.ExcludeTools,
		Signal: ctx, TrustProject: o.TrustProject, NoProjectResources: o.NoProjectResources,
	}
	printOwnsSignals.Store(true)
	defer printOwnsSignals.Store(false)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	signalExit := make(chan int, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case sig := <-sigCh:
			if sig == syscall.SIGTERM {
				signalExit <- 143
			} else {
				signalExit <- 130
			}
			cancel()
		case <-ctx.Done():
		}
	}()
	err = serveRPC(options, os.Stdin, os.Stdout)
	cancel()
	<-done
	select {
	case code := <-signalExit:
		return code
	default:
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "RPC server error: %s\n", err)
		return 1
	}
	return 0
}

func serveRPC(options yukino.AgentSessionOptions, input io.Reader, output io.Writer) error {
	var server *rpc.Server
	var reading chan error
	ctx := options.Signal
	if ctx == nil {
		ctx = context.Background()
	}
	options.OnTrustRequest = func(ctx context.Context, id string, request project.ProjectTrustRequest) (project.TrustDecision, error) {
		if server == nil {
			server = rpc.NewPendingServer(id, options.Cwd, output)
			reading = make(chan error, 1)
			go func() { reading <- server.Run(input) }()
		}
		value, err := server.RequestInteraction(ctx, "project_trust", request, func(value any) (any, error) {
			answer, _ := value.(string)
			switch decision := project.TrustDecision(answer); decision {
			case project.TrustOnce, project.TrustPersistent, project.TrustDeny:
				return decision, nil
			}
			return nil, errors.New("invalid project trust decision")
		})
		if err != nil {
			return project.TrustDeny, err
		}
		return value.(project.TrustDecision), nil
	}
	options.Interact = func(ctx context.Context, kind string, payload any, validate func(any) (any, error)) (any, error) {
		return server.RequestInteraction(ctx, kind, payload, validate)
	}
	sess, err := yukino.NewAgentSession(options)
	if err == nil {
		if server == nil {
			server = rpc.NewServer(sess, output)
		} else if err = server.Attach(sess); err != nil {
			_ = sess.Dispose()
		}
	}
	if err != nil {
		if server != nil {
			_ = server.Stop()
			<-reading
		}
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = server.Stop() })
	defer stop()
	if err = server.Emit(map[string]any{"type": "initialized", "sessionId": sess.SessionID(), "cwd": sess.Cwd()}, ""); err != nil {
		_ = server.Stop()
		if reading != nil {
			<-reading
		}
		return err
	}
	if reading != nil {
		return <-reading
	}
	return server.Run(input)
}
