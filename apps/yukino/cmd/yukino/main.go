package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/a2a"
	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/hooks"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/ui"
	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/recover"
	"github.com/hangtiancheng/yukino-code/apps/yukino/remote"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/telemetry"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/update"
)

func nonempty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func loadRuntimeConfig(mode *cliMode, input *ui.TerminalInput) (*config.AppConfig, []config.HookConfig, error) {
	cfg, err := config.LoadConfig(mode.Print.Config, config.LoadOptions{AllowEmptyProviders: mode.Kind != "print"})
	if err != nil {
		return nil, nil, err
	}
	if mode.Kind == "print" || mode.Kind == "ui" {
		opts := bootstrap.ProjectTrustOptions{Trust: bootstrap.InvocationTrust(mode.Print.TrustProject), Disabled: mode.Print.NoProjectResources}
		if input != nil {
			opts.Overrides = &project.Overrides{Provider: nonempty(mode.Print.Provider), Model: nonempty(mode.Print.Model), Thinking: nonempty(mode.Print.Thinking)}
			ui.SetThemeMode(ui.DetectTerminalTheme(input, os.Stdout, cfg.Theme))
			if term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd()) {
				opts.Ask = input.AskStartupQuestion
			}
		}
		resolved, err := bootstrap.ResolveProjectResources(context.Background(), mode.Cwd, cfg, opts)
		if err != nil {
			return nil, nil, err
		}
		cfg = resolved.Project.ConfigSnapshot()
		mode.Print.TrustProject = resolved.Project.Trusted()
		if mode.Kind == "print" {
			mode.authorized = resolved.Project.Authorized()
			mode.catalog, err = bootstrap.LoadSkillCatalog(resolved)
			if err != nil {
				_ = resolved.Project.Dispose()
				return nil, nil, err
			}
		} else if input != nil {
			mode.resources, err = ui.ReadProjectResources(resolved, mode.Print.Config, opts.Disabled)
			if err != nil {
				_ = resolved.Project.Dispose()
				return nil, nil, err
			}
		}
		if err := resolved.Project.Dispose(); err != nil {
			return nil, nil, err
		}
	}
	if mode.Print.PermissionMode != "" {
		cfg.PermissionMode = mode.Print.PermissionMode
	}
	validHooks := cfg.Hooks
	if err := hooks.Validate(validHooks); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: hook configuration is invalid, starting with no hooks:\n%s\n", err)
		validHooks = nil
	}
	return cfg, validHooks, nil
}

// exitNow runs the exit sweeps the reference performs from its process exit
// handler and terminates with the given code.
func exitNow(code int) {
	_ = storage.CloseDatabase()
	tools.RunExitCleanups()
	logger.CloseLogger()
	recovery.RecordExit(code)
	os.Exit(code)
}

func main() {
	mode, err := parseCliArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		os.Exit(1)
	}
	switch mode.Kind {
	case "help":
		if mode.Topic == "update" {
			fmt.Println(updateHelp)
		} else {
			fmt.Println(cliHelp)
		}
		return
	case "version":
		fmt.Println(yukino.Version())
		return
	case "update":
		exitNow(update.RunUpdate(context.Background(), mode.Tag))
	}
	defer storage.CloseDatabase()
	defer logger.CloseLogger()
	defer tools.RunExitCleanups()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM)
	defer signal.Stop(signals)
	go func() {
		sig := <-signals
		if sig == syscall.SIGTERM && (telemetry.RemoteSignalHandlersInstalled() || printOwnsSignals.Load()) {
			// Remote/print mode owns SIGINT/SIGTERM shutdown.
			return
		}
		tools.RunExitCleanups()
		logger.CloseLogger()
		os.Exit(1)
	}()

	defer recovery.Recover()()

	if err := mode.prepareDirectory(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		exitNow(1)
	}
	var invocation bootstrap.Invocation
	if mode.Kind == "ui" || mode.Kind == "remote" {
		invocation, err = mode.Print.invocation()
		if err == nil && mode.Print.NoPersist {
			err = storage.UseMemoryDatabase()
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %s\n", err)
			exitNow(1)
		}
	}
	var terminalInput *ui.TerminalInput
	if mode.Kind == "ui" {
		terminalInput, err = ui.NewTerminalInput(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %s\n", err)
			exitNow(1)
		}
		defer terminalInput.Close()
	}
	var cfg *config.AppConfig
	var validHooks []config.HookConfig
	if mode.Kind == "a2a" {
		config.HydrateConfigEnv()
	} else {
		cfg, validHooks, err = loadRuntimeConfig(&mode, terminalInput)
		if err != nil {
			if terminalInput != nil {
				terminalInput.Close()
			}
			fmt.Fprintf(os.Stderr, "Error: %s\n", err)
			exitNow(1)
		}
	}
	telemetry.InitializeTelemetry()

	if mode.Kind == "a2a" {
		a2aAddr := ""
		if mode.Address != nil {
			a2aAddr = *mode.Address
		}
		telemetry.SetTelemetryMode(telemetry.ModeA2A)
		if err := a2a.RunA2aServer(a2aAddr); err != nil {
			telemetry.CaptureTelemetryError(err, "main")
			recovery.RecordError("main", err)
			logger.Global().Fatal(map[string]any{"err": err}, "unhandled runtime error")
			telemetry.ShutdownTelemetry()
			exitNow(-1)
		}
		telemetry.ShutdownTelemetry()
		return
	}

	if mode.Kind == "print" {
		telemetry.SetTelemetryMode(telemetry.ModePrint)
		exitCode, err := runPrint(mode, cfg, validHooks)
		if err != nil {
			telemetry.CaptureTelemetryError(err, "print")
			fmt.Fprintf(os.Stderr, "Error: %s\n", err)
			telemetry.ShutdownTelemetry()
			exitNow(1)
		}
		telemetry.ShutdownTelemetry()
		if exitCode != 0 {
			exitNow(exitCode)
		}
		return
	}

	if mode.Kind == "rpc" {
		exitCode := runRpcMode(mode, cfg, validHooks)
		telemetry.ShutdownTelemetry()
		if exitCode != 0 {
			exitNow(exitCode)
		}
		return
	}

	if mode.Kind == "remote" {
		telemetry.SetTelemetryMode(telemetry.ModeRemote)
		if err := logger.InitLogger(logger.InitLoggerOptions{SessionID: session.NewID(), Mode: logger.ModeRemote, Stdout: true}); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %s\n", err)
			telemetry.ShutdownTelemetry()
			exitNow(1)
		}
		srv := remote.NewServer(cfg.Providers, cfg.MCPServers, validHooks, *mode.Address, cfg.EnableCoordinatorMode, cfg.DefaultProvider, cfg.Sandbox, cfg.MemoryEnabled())
		srv.Invocation = invocation
		srv.CodeMode = cfg.CodeMode
		projectCwd, _ := os.Getwd()
		srv.SetProjectTrust(cfg, projectCwd, mode.Print.Config, bootstrap.ProjectTrustOptions{
			Trust: bootstrap.InvocationTrust(mode.Print.TrustProject), Disabled: mode.Print.NoProjectResources,
			Overrides: &project.Overrides{Provider: nonempty(mode.Print.Provider), Model: nonempty(mode.Print.Model), Thinking: nonempty(mode.Print.Thinking), PermissionMode: nonempty(mode.Print.PermissionMode)},
		})
		// Graceful shutdown on Ctrl+C/SIGTERM: stop the server (closes WS/HTTP,
		// disconnects MCP children), sweep detached children and persist the
		// real exit code before telemetry flushes.
		telemetry.InstallRemoteTelemetrySignalHandlers(func(exitCode int) {
			srv.Stop()
			tools.RunExitCleanups()
			recovery.RecordExit(exitCode)
		})
		if err := srv.Run(); err != nil {
			telemetry.CaptureTelemetryError(err, "remote")
			fmt.Fprintf(os.Stderr, "Remote server error: %s\n", err)
			telemetry.ShutdownTelemetry()
			exitNow(1)
		}
		// Run returns nil after Stop. On a signal the handler goroutine
		// flushes telemetry and exits with the signal's code; on a WS-quit
		// stop there is no signal, so fall through and exit cleanly like the
		// reference's runMode tail.
		if telemetry.RemoteSignalFired() {
			select {}
		}
		return
	}

	telemetry.SetTelemetryMode(telemetry.ModeTerminal)
	if err := logger.InitLogger(logger.InitLoggerOptions{SessionID: session.NewID(), Mode: logger.ModeTerminal}); err != nil {
		terminalInput.Close()
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		telemetry.ShutdownTelemetry()
		exitNow(1)
	}
	// Reset any mouse tracking a previous program (or a crashed yukino) left
	// enabled, so the terminal does not send mouse escape sequences that
	// bubbletea would misread as key input. bubbletea only disables mouse on
	// exit, and never the X10 (?1000) mode, so do the full reset at startup.
	if term.IsTerminal(os.Stdout.Fd()) {
		fmt.Print("\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l")
	}
	var model ui.Model
	var hasModel bool
	for {
		m := ui.New(cfg.Providers, cfg.MCPServers, validHooks, cfg.Sandbox, cfg.DefaultProvider, cfg.PermissionMode, cfg.MemoryEnabled())
		m.Invocation = invocation
		m.ConfigureRuntime(cfg.RuntimePreferences, mode.resources)
		m.EnableCoordinatorMode = cfg.EnableCoordinatorMode
		m.StartupResume = mode.Resume
		p := tea.NewProgram(m, tea.WithInput(terminalInput.Stdin), tea.WithOutput(ui.InstallTerminalOutput(os.Stdout)))

		var finalModel tea.Model
		finalModel, err = p.Run()
		model, hasModel = finalModel.(ui.Model)
		if hasModel {
			if cleanupErr := model.Dispose(); cleanupErr != nil {
				logger.Global().Error(map[string]any{"err": cleanupErr}, "terminal worker cleanup failed")
				if model.ProjectSwitch != nil {
					err = cleanupErr
				}
			}
		}
		if err != nil || !hasModel || model.ProjectSwitch == nil {
			break
		}
		invocation.ExplicitProvider = false
		if err = mode.switchProject(model.ProjectSwitch); err != nil {
			break
		}
		cfg, validHooks, err = loadRuntimeConfig(&mode, terminalInput)
		if err != nil {
			break
		}
	}
	terminalInput.Close()
	if err != nil {
		if recovery.IsTerminalGone(err) {
			recovery.ExitForTerminalGone("stdio", err)
		}
		telemetry.CaptureTelemetryError(err, "main")
		recovery.RecordError("main", err)
		logger.Global().Fatal(map[string]any{"err": err}, "unhandled runtime error")
		telemetry.ShutdownTelemetry()
		exitNow(-1)
	}
	if hasModel {
		columns, _, sizeErr := term.GetSize(os.Stdout.Fd())
		if sizeErr != nil {
			columns = 80
		}
		fmt.Fprintln(os.Stdout, "\n"+ui.RenderInteractionSummary(model.InteractionSummary(), columns, term.IsTerminal(os.Stdout.Fd()), time.Now()))
	}
	telemetry.ShutdownTelemetry()
}

func (mode *cliMode) switchProject(prepared *session.PreparedRestoration) error {
	if err := prepared.AssertCurrent(); err != nil {
		return err
	}
	restored, err := session.RestoreCopy(prepared)
	if err != nil {
		return err
	}
	if err := os.Chdir(restored.Cwd); err != nil {
		return err
	}
	mode.Cwd, mode.SessionID, mode.Resume = restored.Cwd, restored.ID, restored.ID
	mode.Print.TrustProject = false
	mode.Print.Provider, mode.Print.Model, mode.Print.Thinking = "", "", ""
	mode.resources = ui.ProjectResources{}
	return nil
}
