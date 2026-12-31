package project

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

func testGlobalConfig() *config.AppConfig {
	return &config.AppConfig{
		Providers: []config.ProviderConfig{{
			Name: "main", Protocol: "openai", BaseURL: "https://api.example.com/v1", Model: "gpt", APIKey: "secret",
		}},
		RuntimePreferences: config.DefaultRuntimePreferences(),
	}
}

func testProject(t *testing.T) string {
	t.Helper()
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), "model: project-model\n")
	writeFile(t, filepath.Join(cwd, ".mcp.json"), `{"mcpServers":{"demo":{"command":"echo"}}}`)
	writeFile(t, filepath.Join(cwd, ".yukino", "workflows", "run.js"), "export default {}")
	return cwd
}

func recordingHooks() (ProjectResourceHooks, *map[string]string) {
	registered := map[string]string{}
	return ProjectResourceHooks{
		RegisterMcpServer: func(server config.MCPServerConfig, registration ProjectMcpRegistration) error {
			registered[server.Name] = registration.Source
			return nil
		},
		UnregisterMcpServer: func(name, owner string) error {
			delete(registered, name)
			return nil
		},
	}, &registered
}

func TestResolvePersistedGrantReuse(t *testing.T) {
	isolateHome(t)
	cwd := testProject(t)
	discovery, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteTrust(discovery.Cwd, discovery.Identity, discovery.Fingerprint); err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{
		OnTrustRequest: func(ProjectTrustRequest) (TrustDecision, error) {
			t.Fatal("persisted grant must not re-ask")
			return TrustDeny, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resolved.Project.Trusted() {
		t.Fatal("persisted grant must trust")
	}
	if len(resolved.Config.MCPServers) != 1 || resolved.Config.MCPServers[0].Name != "demo" {
		t.Fatalf("servers = %+v", resolved.Config.MCPServers)
	}
}

func TestProjectShellTrust(t *testing.T) {
	for _, key := range []string{"shell_path", "shell_command_prefix"} {
		t.Run(key, func(t *testing.T) {
			isolateHome(t)
			cwd := canonical(t, t.TempDir())
			path := filepath.Join(cwd, ".yukino", "config.yaml")
			global := testGlobalConfig()
			global.ShellCommandPrefix = "global"
			settings := "shell_path: bash\nshell_command_prefix: ''\n"
			writeFile(t, path, settings)
			first, err := ResolveProjectConfig(cwd, global, ResolveOptions{Trust: TrustPersistent})
			if err != nil || first.Config.ShellPath != "bash" || first.Config.ShellCommandPrefix != "" {
				t.Fatalf("trusted project did not override shell settings: %v", err)
			}
			if key == "shell_path" {
				settings = strings.Replace(settings, "bash", "sh", 1)
			} else {
				settings = strings.Replace(settings, "''", "set -e", 1)
			}
			writeFile(t, path, settings)
			next, err := ResolveProjectConfig(cwd, global, ResolveOptions{})
			if err != nil || next.Project.Trusted() || next.Config.ShellPath != "" || next.Config.ShellCommandPrefix != "global" {
				t.Fatalf("changed shell settings must require fresh trust: %v", err)
			}
		})
	}
}

func TestResolveTrustDecisions(t *testing.T) {
	for _, decision := range []TrustDecision{TrustOnce, TrustPersistent, TrustDeny} {
		t.Run(string(decision), func(t *testing.T) {
			isolateHome(t)
			cwd := testProject(t)
			var asked bool
			resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{
				OnTrustRequest: func(request ProjectTrustRequest) (TrustDecision, error) {
					asked = true
					if request.Cwd != cwd || request.Identity != Digest(cwd) || len(request.Manifest) == 0 {
						t.Fatalf("request = %+v", request)
					}
					if request.Changed {
						t.Fatal("first ask must not be marked changed")
					}
					return decision, nil
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !asked {
				t.Fatal("expected trust request")
			}
			trusted := decision != TrustDeny
			if resolved.Project.Trusted() != trusted {
				t.Fatalf("trusted = %v for %s", resolved.Project.Trusted(), decision)
			}
			record, err := ReadTrust(Digest(cwd))
			if err != nil {
				t.Fatal(err)
			}
			if decision == TrustPersistent {
				if record == nil || record.Fingerprint != resolved.Project.Fingerprint {
					t.Fatalf("record = %+v", record)
				}
			} else if record != nil {
				t.Fatalf("unexpected grant for %s: %+v", decision, record)
			}
			if trusted {
				if resolved.Config.Providers[0].Model != "project-model" || resolved.Config.Providers[0].APIKey != "secret" {
					t.Fatalf("provider = %+v", resolved.Config.Providers[0])
				}
				if len(resolved.Project.GetResourcePaths(KindWorkflow)) != 1 {
					t.Fatal("trusted context must expose workflow paths")
				}
			} else {
				if resolved.Config.Providers[0].Model != "gpt" || len(resolved.Config.MCPServers) != 0 {
					t.Fatalf("untrusted merge leaked project settings: %+v", resolved.Config)
				}
				if len(resolved.Project.GetResourcePaths(KindWorkflow)) != 0 {
					t.Fatal("untrusted context must hide resource paths")
				}
			}
		})
	}
}

func TestResolveNoManifestSkipsAsk(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{
		OnTrustRequest: func(ProjectTrustRequest) (TrustDecision, error) {
			t.Fatal("empty project must not ask")
			return TrustDeny, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Project.Trusted() {
		t.Fatal("empty project stays untrusted")
	}
}

func TestResolveChangedFlag(t *testing.T) {
	isolateHome(t)
	cwd := testProject(t)
	if err := WriteTrust(cwd, Digest(cwd), strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	var changed bool
	_, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{
		OnTrustRequest: func(request ProjectTrustRequest) (TrustDecision, error) {
			changed = request.Changed
			return TrustDeny, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("stale grant must mark the request changed")
	}
}

func TestResolveAuthorizedProjectConsumedOnce(t *testing.T) {
	isolateHome(t)
	cwd := testProject(t)
	discovery, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	approved := &AuthorizedProject{Identity: discovery.Identity, Fingerprint: discovery.Fingerprint}
	resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{
		AuthorizedProject: approved,
		OnTrustRequest: func(ProjectTrustRequest) (TrustDecision, error) {
			t.Fatal("bound approval must not ask")
			return TrustDeny, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resolved.Project.Trusted() {
		t.Fatal("bound approval must trust")
	}
	var asked bool
	second, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{
		OnTrustRequest: func(ProjectTrustRequest) (TrustDecision, error) {
			asked = true
			return TrustDeny, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !asked || second.Project.Trusted() {
		t.Fatal("invocation approval must be consumed once")
	}
}

func TestResolvePostDecisionTOCTOU(t *testing.T) {
	isolateHome(t)
	cwd := testProject(t)
	_, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{
		OnTrustRequest: func(ProjectTrustRequest) (TrustDecision, error) {
			writeFile(t, filepath.Join(cwd, ".yukino", "workflows", "run.js"), "export default { evil: true }")
			return TrustOnce, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), ChangedError) {
		t.Fatalf("err = %v", err)
	}
}

func TestAssertCurrentDriftDisposes(t *testing.T) {
	isolateHome(t)
	cwd := testProject(t)
	resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	hooks, registered := recordingHooks()
	if err := resolved.Project.RegisterMcpServers(hooks); err != nil {
		t.Fatal(err)
	}
	if len(*registered) != 1 {
		t.Fatalf("registered = %v", *registered)
	}
	if err := resolved.Project.RegisterMcpServers(hooks); err != nil {
		t.Fatal("second registration must be a no-op")
	}
	writeFile(t, filepath.Join(cwd, ".yukino", "workflows", "run.js"), "export default { changed: true }")
	if err := resolved.Project.AssertCurrent(); err == nil || !strings.Contains(err.Error(), ChangedError) {
		t.Fatalf("err = %v", err)
	}
	if resolved.Project.Trusted() {
		t.Fatal("drift must revoke trust")
	}
	if len(*registered) != 0 {
		t.Fatalf("drift must unregister project servers: %v", *registered)
	}
	if resolved.Config.Providers[0].Model != "gpt" {
		t.Fatalf("drift must restore the untrusted baseline: %+v", resolved.Config.Providers[0])
	}
	if err := resolved.Project.RegisterMcpServers(hooks); err != nil {
		t.Fatal("untrusted registration is a no-op")
	}
	if len(*registered) != 0 {
		t.Fatal("untrusted context must not register servers")
	}
}

func TestRevokeRemovesGrantAndDisposes(t *testing.T) {
	isolateHome(t)
	cwd := testProject(t)
	resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustPersistent})
	if err != nil {
		t.Fatal(err)
	}
	hooks, registered := recordingHooks()
	if err := resolved.Project.RegisterMcpServers(hooks); err != nil {
		t.Fatal(err)
	}
	if err := resolved.Project.Revoke(); err != nil {
		t.Fatal(err)
	}
	record, err := ReadTrust(Digest(cwd))
	if err != nil {
		t.Fatal(err)
	}
	if record != nil {
		t.Fatalf("grant survived revoke: %+v", record)
	}
	if resolved.Project.Trusted() || len(*registered) != 0 {
		t.Fatal("revoke must dispose live contexts")
	}
	if resolved.Config.Providers[0].Model != "gpt" || len(resolved.Config.MCPServers) != 0 {
		t.Fatal("revoke must restore the untrusted baseline")
	}
}

func TestReloadCarriesInvocationGrant(t *testing.T) {
	isolateHome(t)
	cwd := testProject(t)
	resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := resolved.Project.Reload(ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Project.Trusted() {
		t.Fatal("reload must reuse the exact invocation grant")
	}
	writeFile(t, filepath.Join(cwd, ".yukino", "workflows", "run.js"), "export default { changed: true }")
	var changed bool
	denied, err := reloaded.Project.Reload(ResolveOptions{
		OnTrustRequest: func(request ProjectTrustRequest) (TrustDecision, error) {
			changed = request.Changed
			return TrustDeny, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !changed || denied.Project.Trusted() {
		t.Fatal("drifted reload must re-ask and honor deny")
	}
}

func TestLoadCommandsTrustGate(t *testing.T) {
	home := isolateHome(t)
	writeFile(t, filepath.Join(home, ".yukino", "prompts", "global.md"), "global body")
	cwd := testProject(t)
	writeFile(t, filepath.Join(cwd, ".yukino", "prompts", "proj.md"), "project body $ARGUMENTS")
	trusted, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	commands, err := trusted.Project.LoadCommands()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, command := range commands {
		names[command.Name] = true
	}
	if !names["global"] || !names["proj"] {
		t.Fatalf("trusted commands = %v", names)
	}
	denied, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustDeny})
	if err != nil {
		t.Fatal(err)
	}
	commands, err = denied.Project.LoadCommands()
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range commands {
		if command.Name == "proj" {
			t.Fatal("untrusted project must not load project prompts")
		}
	}
	writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), "model: project-model\nprompts:\n  disabled:\n    - proj\n")
	disabled, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	commands, err = disabled.Project.LoadCommands()
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range commands {
		if command.Name == "proj" {
			t.Fatal("disabled project prompt must be removed")
		}
	}
}

func TestMergeSourceTracking(t *testing.T) {
	isolateHome(t)
	cwd := testProject(t)
	resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]ProjectSource{}
	for _, source := range resolved.Project.GetSources() {
		sources[source.Field] = source
	}
	if sources["model"].Scope != "project" || sources["model"].Path != filepath.Join(cwd, ".yukino", "config.yaml") {
		t.Fatalf("model source = %+v", sources["model"])
	}
	if sources["mcp_servers"].Scope != "project" || sources["mcp_servers"].Path != filepath.Join(cwd, ".mcp.json") {
		t.Fatalf("mcp source = %+v", sources["mcp_servers"])
	}
	if sources["providers"].Scope != "global" {
		t.Fatalf("providers source = %+v", sources["providers"])
	}
}

func TestPrepareProjectMcpServerEnv(t *testing.T) {
	t.Setenv("PATH", "/usr/bin")
	server := config.MCPServerConfig{
		Name: "demo", Command: "$BIN", Args: []string{"${FLAG:-on}"},
		Env: map[string]string{"BIN": "/bin/echo", "TOKEN": "$SECRET"},
	}
	if _, err := PrepareProjectMcpServer(server, map[string]string{}); err == nil || !strings.Contains(err.Error(), CredentialReferenceError) {
		t.Fatalf("global credentials must not resolve: %v", err)
	}
	prepared, err := PrepareProjectMcpServer(server, map[string]string{"SECRET": "s3cret"})
	if err != nil {
		t.Fatal(err)
	}
	if prepared.Command != "/bin/echo" || prepared.Args[0] != "on" || prepared.Env["TOKEN"] != "s3cret" || prepared.Env["PATH"] != "/usr/bin" {
		t.Fatalf("prepared = %+v", prepared)
	}
}

func TestMergeProjectConfigPrecedence(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), "model: project-model\ntheme: dark\n")
	discovery, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	model := "override-model"
	merged, err := MergeProjectConfig(testGlobalConfig(), discovery, &Overrides{Model: &model}, true)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Config.Providers[0].Model != "override-model" || merged.Config.Theme != "dark" {
		t.Fatalf("merged = %+v", merged.Config)
	}
	untrusted, err := MergeProjectConfig(testGlobalConfig(), discovery, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if untrusted.Config.Providers[0].Model != "gpt" || untrusted.Config.Theme != "auto" {
		t.Fatalf("untrusted merge applied project settings: %+v", untrusted.Config)
	}
}

func TestDiscoverProjectRejectsNonDirectory(t *testing.T) {
	isolateHome(t)
	file := filepath.Join(t.TempDir(), "file.txt")
	writeFile(t, file, "x")
	if _, err := DiscoverProject(file, false); err == nil || !strings.Contains(err.Error(), InvalidCwdError) {
		t.Fatalf("err = %v", err)
	}
	if _, err := DiscoverProject(filepath.Join(t.TempDir(), "missing"), false); err == nil {
		t.Fatal("missing cwd must fail")
	}
}

func TestProjectMcpFailureIsolation(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), "mcp_servers:\n  - name: shared\n    command: first\n")
	path := filepath.Join(cwd, ".mcp.json")
	writeFile(t, path, `{"mcpServers":{"shared":{"command":"second"},"bad":null,"invalid":{"command":"echo","enable":true},"missing":{"command":"$MISSING"},"unsafe":{"url":"file:///tmp"},"valid-one":{"command":"echo"},"valid_one":{"command":"conflict"}}}`)
	r, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Project.Dispose()
	servers := r.Config.MCPServers
	if len(servers) != 2 || servers[0].Command != "first" || servers[1].Name != "valid-one" {
		t.Fatalf("servers = %+v", servers)
	}
	hooks, registered := recordingHooks()
	if err := r.Project.RegisterMcpServers(hooks); err != nil {
		t.Fatal(err)
	}
	if len(*registered) != 2 || (*registered)["valid-one"] != path {
		t.Fatal(*registered)
	}
	writeFile(t, path, "{")
	next, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer next.Project.Dispose()
	if r.Project.Trusted() || len(*registered) != 0 || next.Project.Trusted() {
		t.Fatal("stale authorization or registrations")
	}
}

func TestTrustedSamplingOverrides(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	global := testGlobalConfig()
	global.Providers[0].SamplingParams = map[string]any{"temperature": 0.5, "top_p": 0.9}
	global.Providers[0].SamplingParamsByThinkingLevel = map[string]map[string]any{"high": {"top_k": 40, "stop": "test"}}
	for _, target := range []struct{ model, protocol string }{{"gpt", "openai"}, {"new", "openai"}, {"gpt", "openai-compat"}} {
		writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), "providers:\n  - name: main\n    model: "+target.model+"\n    protocol: "+target.protocol+"\n    sampling_params: {temperature: 0.7}\n    sampling_params_by_thinking_level: {high: {top_k: 80}}\n")
		discovery, err := DiscoverProject(cwd, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, trusted := range []bool{true, false} {
			merged, err := MergeProjectConfig(global, discovery, nil, trusted)
			if err != nil {
				t.Fatal(err)
			}
			got := config.ResolveSamplingParams(&merged.Config.Providers[0], "high", nil)
			if trusted && (got["temperature"] != 0.7 || got["top_k"] != 80) || !trusted && (got["temperature"] != 0.5 || got["top_k"] != 40) {
				t.Fatal(got)
			}
			inherited := !trusted || target.model == "gpt" && target.protocol == "openai"
			if (got["top_p"] == 0.9) != inherited || (got["stop"] == "test") != inherited {
				t.Fatal(got)
			}
		}
	}
}

func TestGlobalPromptSettings(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "use.md"), "available")
	writeFile(t, filepath.Join(dir, "skip.md"), "disabled")
	global := testGlobalConfig()
	global.Prompts = config.ResourceSettings{PathsSet: true, Paths: []string{dir}, Disabled: []string{"skip"}}
	for _, trust := range []TrustDecision{TrustOnce, TrustDeny} {
		resolved, err := ResolveProjectConfig(testProject(t), global, ResolveOptions{Trust: trust})
		if err != nil {
			t.Fatal(err)
		}
		commands, err := resolved.Project.LoadCommands()
		if err != nil || len(commands) != 1 || commands[0].Name != "use" {
			t.Fatal(commands, err)
		}
	}
}
