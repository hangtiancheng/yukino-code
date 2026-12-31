package main

import (
	"fmt"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/ui"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
)

const cliHelp = `Yukino is a terminal-based AI coding agent.

Usage: yukino [options] [--] [prompt...]

  -h, --help                   Show this help
  -v, --version                Show the version number
      --cwd <path>             Working directory
      --resume [id]            Resume a session or open the TUI picker
      --session <id>           Resume an existing session
      --continue               Continue the latest nonempty, unarchived session in the selected directory
      --remote [addr]          Start the browser server (127.0.0.1:18888)
      --a2a [addr]             Start an A2A server (127.0.0.1:18890)
      --rpc                    Run the stdio JSON-RPC server for embedders

Invocation options:
      --config <path>          User configuration file
      --provider <name>        Configured provider
      --model <id>             Session model ID
      --thinking <level>       off, minimal, low, medium, high, xhigh or max
      --yolo                   Start in YOLO mode (bypassPermissions) for this invocation only
      --permission-mode <mode> default, acceptEdits, plan or bypassPermissions
      --trust-project          Enable project MCP, instructions and workflows
      --no-project-resources   Skip project configuration and executable resources
      --tools <names>          Comma-separated tool allowlist
      --exclude-tools <names>  Comma-separated tool exclusions
      --no-tools               Disable all model tools
      --system-prompt <text>   Replace the system prompt
      --system-prompt-file <path>
      --append-system-prompt-file <path>
      --no-persist             Keep this session in memory only (cannot resume)
      --name <name>            Set the session name

Print options:
  -p <prompt>                  Run a prompt without a terminal (- reads stdin)
      --stdin                  Append UTF-8 input from stdin
      --attachment <path>      Attach a local text file or image (repeatable)
      --output-format <fmt>    text (default) or stream-json

Commands:
  update [--tag <tag>]         Update Yukino from an npm dist-tag (default: latest)

With no prompt or server option, Yukino opens the terminal UI.
Print has no implicit permission bypass. Preauthorize tools or use an interactive host.`

type cliMode struct {
	authorized                                        *project.AuthorizedProject
	catalog                                           *skills.Catalog
	resources                                         ui.ProjectResources
	Kind, Topic, Prompt, OutputFormat, Cwd, SessionID string
	Tag, Address                                      *string
	Resume                                            any
	Continue                                          bool
	Print                                             printOptions
}

type printOptions struct {
	Name, Config, Provider, Model, Thinking, PermissionMode string
	SystemPrompt, SystemPromptFile, AppendSystemPromptFile  string
	Stdin, NoPersist, TrustProject, NoProjectResources      bool
	Attachments                                             []string
	Tools, ExcludeTools                                     map[string]bool
}

func parseCliArgs(argv []string) (cliMode, error) {
	var m cliMode
	o := &m.Print
	values := map[string]*string{"--name": &o.Name, "-p": &m.Prompt, "--cwd": &m.Cwd, "--session": &m.SessionID, "--output-format": &m.OutputFormat, "--config": &o.Config, "--provider": &o.Provider, "--model": &o.Model, "--thinking": &o.Thinking, "--permission-mode": &o.PermissionMode, "--system-prompt": &o.SystemPrompt, "--system-prompt-file": &o.SystemPromptFile, "--append-system-prompt-file": &o.AppendSystemPromptFile}
	flags := map[string]*bool{"--no-project-resources": &o.NoProjectResources, "--stdin": &o.Stdin, "--no-persist": &o.NoPersist, "--trust-project": &o.TrustProject, "--continue": &m.Continue}
	var words []string
	seen := map[string]bool{}
	for i := 0; i < len(argv); i++ {
		token := argv[i]
		if token == "--" && len(words) == 0 && i+1 < len(argv) && argv[i+1] == "update" {
			i++
			token = argv[i]
		}
		if token == "--" {
			words = append(words, argv[i+1:]...)
			break
		}
		if token == "update" && len(words) == 0 {
			tag, help, err := parseUpdateArgs(argv[i+1:])
			if help {
				return cliMode{Kind: "help", Topic: "update"}, nil
			}
			return cliMode{Kind: "update", Tag: tag}, err
		}
		if !strings.HasPrefix(token, "-") || token == "-" {
			words = append(words, token)
			continue
		}
		key, value, has := strings.Cut(token, "=")

		if strings.HasPrefix(token, "-p") && len(token) > 2 {
			key, value, has = "-p", token[2:], true
		}
		seen[key] = true
		if has && (flags[key] != nil || key == "--no-tools" || key == "--yolo" || key == "--help" || key == "--version" || key == "-h" || key == "-v") {
			return cliMode{}, fmt.Errorf("%s does not take a value", key)
		}
		switch key {
		case "-h", "--help":
			return cliMode{Kind: "help"}, nil
		case "-v", "--version":
			return cliMode{Kind: "version"}, nil
		case "--yolo":
			continue
		case "--rpc":
			if has {
				return cliMode{}, fmt.Errorf("--rpc does not take a value")
			}
			if m.Kind != "" && m.Kind != "rpc" {
				return cliMode{}, fmt.Errorf("cannot combine server modes")
			}
			m.Kind = "rpc"
			continue
		case "--remote", "--a2a", "--resume":
			if !has && i+1 < len(argv) && (argv[i+1] == "-" || !strings.HasPrefix(argv[i+1], "-")) {
				i++
				value, has = argv[i], true
			}
			if has && strings.TrimSpace(value) == "" {
				return cliMode{}, fmt.Errorf("%s requires a non-empty value", key)
			}
			if key == "--resume" {
				m.Resume = true
				if has {
					m.Resume = value
				}
				continue
			}
			if m.Kind != "" && m.Kind != key[2:] {
				return cliMode{}, fmt.Errorf("cannot combine server modes")
			}
			m.Kind = key[2:]
			m.Address = nil
			if !has && m.Kind == "remote" {
				value, has = "18888", true
			}
			if has {
				m.Address = &value
			}
			continue
		}
		if flag := flags[key]; flag != nil {
			*flag = true
			continue
		}
		if key == "--no-tools" {
			o.Tools = map[string]bool{}
			continue
		}
		if values[key] == nil && key != "--tools" && key != "--exclude-tools" && key != "--attachment" {
			return cliMode{}, fmt.Errorf("unknown option %q. Run 'yukino --help' for usage", key)
		}
		if !has {
			i++
			if i >= len(argv) {
				return cliMode{}, fmt.Errorf("%s requires a value", key)
			}
			value = argv[i]
		}
		if strings.TrimSpace(value) == "" {
			return cliMode{}, fmt.Errorf("%s requires a non-empty value", key)
		}
		switch key {
		case "--attachment":
			o.Attachments = append(o.Attachments, value)
		case "--tools", "--exclude-tools":
			names := map[string]bool{}
			for name := range strings.SplitSeq(value, ",") {
				name = strings.TrimSpace(name)
				if name == "" {
					return cliMode{}, fmt.Errorf("tool lists must contain non-empty comma-separated names")
				}
				names[name] = true
			}
			if key == "--tools" {
				o.Tools = names
			} else {
				o.ExcludeTools = names
			}
		default:
			*values[key] = value
		}
	}
	if seen["--tools"] && seen["--no-tools"] {
		return cliMode{}, fmt.Errorf("--tools cannot be combined with --no-tools")
	}
	if o.NoProjectResources && o.TrustProject {
		return cliMode{}, fmt.Errorf("--no-project-resources cannot be combined with --trust-project")
	}
	if o.SystemPrompt != "" && o.SystemPromptFile != "" {
		return cliMode{}, fmt.Errorf("cannot specify two replacement system prompts")
	}
	if o.Thinking != "" && !config.IsValidThinkingLevel(o.Thinking) {
		return cliMode{}, fmt.Errorf("invalid thinking level %q", o.Thinking)
	}
	if seen["--yolo"] {
		if seen["--permission-mode"] {
			return cliMode{}, fmt.Errorf("--yolo cannot be combined with --permission-mode")
		}
		o.PermissionMode = "bypassPermissions"
	}
	switch o.PermissionMode {
	case "", "default", "acceptEdits", "plan", "bypassPermissions":
	default:
		return cliMode{}, fmt.Errorf("invalid permission mode %q", o.PermissionMode)
	}
	switch m.OutputFormat {
	case "", "text", "stream-json":
	default:
		return cliMode{}, fmt.Errorf("invalid output format %q", m.OutputFormat)
	}
	if len(words) > 0 {
		if seen["-p"] {
			return cliMode{}, fmt.Errorf("prompt was already specified")
		}
		m.Prompt = strings.Join(words, " ")
		if strings.TrimSpace(m.Prompt) == "" {
			return cliMode{}, fmt.Errorf("expected non-empty prompt data")
		}
	} else if m.Prompt == "-" {
		m.Prompt = ""
		o.Stdin = true
	}
	if m.Resume != nil && (m.Continue || m.SessionID != "") || m.Continue && m.SessionID != "" {
		return cliMode{}, fmt.Errorf("--resume, --continue and --session are mutually exclusive")
	}
	if id, ok := m.Resume.(string); ok {
		m.SessionID = id
	}
	if o.NoPersist && (m.Resume != nil || m.SessionID != "" || m.Continue) {
		return cliMode{}, fmt.Errorf("--no-persist cannot resume a session")
	}
	printing := m.Prompt != "" || o.Stdin
	if m.Kind != "" && printing {
		return cliMode{}, fmt.Errorf("prompt data cannot be combined with a server mode")
	}
	if m.OutputFormat != "" && !printing {
		return cliMode{}, fmt.Errorf("--output-format requires print mode")
	}
	if m.Resume == true && (m.Kind != "" || printing) {
		return cliMode{}, fmt.Errorf("non-interactive modes require an explicit session ID")
	}
	if m.Kind != "" {
		return m, nil
	}
	if printing {
		m.Kind = "print"
		if m.OutputFormat == "" {
			m.OutputFormat = "text"
		}
	} else {
		m.Kind = "ui"
		if m.SessionID != "" {
			m.Resume = m.SessionID
		}
	}
	return m, nil
}
