// Package github exposes github_tool, which forwards arguments verbatim to the
// local gh CLI.
package github

import (
	"context"
	"encoding/base64"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

// Input is the github_tool argument schema.
type Input struct {
	Args           []string `json:"args"`
	Cwd            string   `json:"cwd,omitempty"`
	Stdin          string   `json:"stdin,omitempty"`
	TimeoutMS      int      `json:"timeout_ms,omitempty"`
	ResponseFormat string   `json:"response_format,omitempty"`
}

// Module returns the github tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "github",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.GitHubTool, handle)
		},
	}
}

func handle(ctx context.Context, _ *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	if len(in.Args) == 0 {
		return operations.ResultErr(tools.GitHubTool, errString("args must contain at least one argument")), nil, nil
	}
	format := in.ResponseFormat
	if format == "" {
		format = "text"
	}
	if format != "text" && format != "base64" {
		return operations.ResultErr(tools.GitHubTool, errString("response_format must be text or base64")), nil, nil
	}
	result, err := RunGh(ctx, in.Args, GhOptions{
		Cwd:       in.Cwd,
		Stdin:     in.Stdin,
		TimeoutMS: in.TimeoutMS,
		Env:       ghEnvironment(),
	})
	if err != nil {
		if IsNotFound(err) {
			return operations.ResultErr(tools.GitHubTool, errString("Unable to start gh. Install GitHub CLI and ensure gh is on PATH; check cwd if supplied. Authenticate with gh auth login or set GH_TOKEN/GITHUB_TOKEN.")), nil, nil
		}
		return operations.ResultErr(tools.GitHubTool, err), nil, nil
	}
	stdout := operations.DecodeUTF8(result.Stdout)
	if format == "base64" {
		stdout = base64.StdEncoding.EncodeToString(result.Stdout)
	}
	var signal any
	if result.Signal != "" {
		signal = result.Signal
	}
	var exitCode any
	if result.ExitCode >= 0 {
		exitCode = result.ExitCode
	}
	res := operations.Result(map[string]any{
		"stdout":    stdout,
		"stderr":    operations.DecodeUTF8([]byte(result.Stderr)),
		"exit_code": exitCode,
		"signal":    signal,
		"timed_out": result.TimedOut,
		"cancelled": result.Cancelled,
	})
	if result.ExitCode != 0 || result.TimedOut || result.Cancelled {
		operations.WithError(res)
	}
	return res, nil, nil
}

func ghEnvironment() []string {
	cfg := config.Load().GitHub
	env := make(map[string]string)
	for _, pair := range os.Environ() {
		k, v, ok := strings.Cut(pair, "=")
		if ok {
			env[k] = v
		}
	}
	env["GH_PROMPT_DISABLED"] = "1"
	env["GH_PAGER"] = "cat"
	hostname := cfg.Hostname
	if hostname != "" {
		env["GH_HOST"] = hostname
	}
	if cfg.NativeToken != "" {
		env["GH_TOKEN"] = cfg.NativeToken
	}
	if cfg.EnterpriseToken != "" && env["GH_ENTERPRISE_TOKEN"] == "" && env["GITHUB_ENTERPRISE_TOKEN"] == "" {
		env["GH_ENTERPRISE_TOKEN"] = cfg.EnterpriseToken
	}
	if cfg.Token != "" {
		enterprise := hostname != "" && hostname != "github.com" && !strings.HasSuffix(hostname, ".ghe.com")
		if enterprise {
			if env["GH_ENTERPRISE_TOKEN"] == "" && env["GITHUB_ENTERPRISE_TOKEN"] == "" {
				env["GH_ENTERPRISE_TOKEN"] = cfg.Token
			}
		} else if env["GH_TOKEN"] == "" {
			env["GH_TOKEN"] = cfg.Token
		}
	}
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

type stringError string

func (e stringError) Error() string { return string(e) }

func errString(msg string) error { return stringError(msg) }
