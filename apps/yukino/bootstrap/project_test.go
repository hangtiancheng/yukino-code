package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func isolateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Cleanup(func() { _ = storage.CloseDatabase() })
}

func writeProjectFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func bootstrapGlobal() *config.AppConfig {
	return &config.AppConfig{
		Providers: []config.ProviderConfig{{
			Name: "main", Protocol: "openai", BaseURL: "https://api.example.com/v1", Model: "gpt", APIKey: "secret",
		}},
		RuntimePreferences: config.DefaultRuntimePreferences(),
	}
}

func bootstrapProject(t *testing.T) string {
	t.Helper()
	cwd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeProjectFile(t, filepath.Join(cwd, ".mcp.json"), `{"mcpServers":{"demo":{"command":"echo"}}}`)
	writeProjectFile(t, filepath.Join(cwd, ".yukino", "workflows", "flow.js"), "export default {}")
	writeProjectFile(t, filepath.Join(cwd, ".yukino", "prompts", "proj.md"), "project prompt")
	writeProjectFile(t, filepath.Join(cwd, ".agents", "skills", "demo", "SKILL.md"), "---\nname: demo\ndescription: demo skill\n---\nbody")
	return cwd
}

func TestTrustQuestion(t *testing.T) {
	request := project.ProjectTrustRequest{
		Cwd: "/repo",
		Manifest: []project.ManifestEntry{
			{Kind: project.KindConfig}, {Kind: project.KindSkills}, {Kind: project.KindSkills}, {Kind: project.KindMcp},
		},
	}
	want := "Trust project resources?\n/repo\nconfig: 1 · skills: 2 · mcp: 1"
	if got := TrustQuestion(request).Text; got != want {
		t.Fatalf("question = %q, want %q", got, want)
	}
}

func TestResolveProjectResourcesAskFlow(t *testing.T) {
	for _, answer := range []string{"once", "persistent", "deny", "unexpected"} {
		t.Run(answer, func(t *testing.T) {
			isolateHome(t)
			cwd := bootstrapProject(t)
			var question tools.Question
			resolved, err := ResolveProjectResources(context.Background(), cwd, bootstrapGlobal(), ProjectTrustOptions{
				Ask: func(_ context.Context, q tools.Question) (string, error) {
					question = q
					return answer, nil
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(question.Text, "Trust project resources?\n"+cwd+"\n") {
				t.Fatalf("question text = %q", question.Text)
			}
			if len(question.Options) != 3 || question.Options[0].Label != "once" || question.Options[1].Label != "persistent" || question.Options[2].Label != "deny" {
				t.Fatalf("options = %+v", question.Options)
			}
			trusted := answer == "once" || answer == "persistent"
			if resolved.Project.Trusted() != trusted {
				t.Fatalf("answer %q trusted = %v", answer, resolved.Project.Trusted())
			}
			record, err := project.ReadTrust(project.Digest(cwd))
			if err != nil {
				t.Fatal(err)
			}
			if (answer == "persistent") != (record != nil) {
				t.Fatalf("answer %q grant = %+v", answer, record)
			}
		})
	}
	t.Run("ask error", func(t *testing.T) {
		isolateHome(t)
		cwd := bootstrapProject(t)
		_, err := ResolveProjectResources(context.Background(), cwd, bootstrapGlobal(), ProjectTrustOptions{
			Ask: func(context.Context, tools.Question) (string, error) {
				return "", errors.New("ask unavailable")
			},
		})
		if err == nil || !strings.Contains(err.Error(), "ask unavailable") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestTrustGatedResourceLoading(t *testing.T) {
	isolateHome(t)
	cwd := bootstrapProject(t)
	trusted, err := ResolveProjectResources(context.Background(), cwd, bootstrapGlobal(), ProjectTrustOptions{Trust: project.TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadSkillCatalog(trusted)
	if err != nil {
		t.Fatal(err)
	}
	if !catalog.Has("demo") {
		t.Fatal("trusted project must load project skills")
	}
	commands, err := LoadPromptCommands(trusted)
	if err != nil {
		t.Fatal(err)
	}
	var foundPrompt bool
	for _, command := range commands {
		if command.Name == "proj" {
			foundPrompt = true
		}
	}
	if !foundPrompt {
		t.Fatal("trusted project must load project prompts")
	}
	names, err := ListNamedWorkflows(trusted)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "flow" {
		t.Fatalf("workflows = %v", names)
	}
	path, content, ok, err := LoadNamedWorkflow(trusted, "flow")
	if err != nil || !ok || content != "export default {}" || !strings.HasSuffix(path, "flow.js") {
		t.Fatalf("named workflow = %q %q %v %v", path, content, ok, err)
	}

	denied, err := ResolveProjectResources(context.Background(), cwd, bootstrapGlobal(), ProjectTrustOptions{Trust: project.TrustDeny})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err = LoadSkillCatalog(denied)
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Has("demo") {
		t.Fatal("untrusted project must not load project skills")
	}
	commands, err = LoadPromptCommands(denied)
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range commands {
		if command.Name == "proj" {
			t.Fatal("untrusted project must not load project prompts")
		}
	}
	if names, err := ListNamedWorkflows(denied); err != nil || len(names) != 0 {
		t.Fatalf("untrusted workflows = %v %v", names, err)
	}
	if _, _, ok, err := LoadNamedWorkflow(denied, "flow"); err != nil || ok {
		t.Fatalf("untrusted named workflow resolved: %v %v", ok, err)
	}
	if len(denied.Config.MCPServers) != 0 {
		t.Fatalf("untrusted MCP servers = %+v", denied.Config.MCPServers)
	}
}

func TestResourceLoadingRevokesOnDrift(t *testing.T) {
	isolateHome(t)
	cwd := bootstrapProject(t)
	resolved, err := ResolveProjectResources(context.Background(), cwd, bootstrapGlobal(), ProjectTrustOptions{Trust: project.TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	writeProjectFile(t, filepath.Join(cwd, ".yukino", "workflows", "flow.js"), "export default { changed: true }")
	if _, err := LoadSkillCatalog(resolved); err == nil || !strings.Contains(err.Error(), project.ChangedError) {
		t.Fatalf("skill load err = %v", err)
	}
	if resolved.Project.Trusted() {
		t.Fatal("drift must revoke trust")
	}
	if names, err := ListNamedWorkflows(resolved); err != nil || len(names) != 0 {
		t.Fatalf("disposed context must hide workflows: %v %v", names, err)
	}
	reloaded, err := ReloadProjectResources(context.Background(), resolved, ProjectTrustOptions{
		Ask: func(context.Context, tools.Question) (string, error) { return "once", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Project.Trusted() {
		t.Fatal("re-ask after drift must restore trust")
	}
	if names, err := ListNamedWorkflows(reloaded); err != nil || len(names) != 1 {
		t.Fatalf("reloaded workflows = %v %v", names, err)
	}
}

func TestSkillCatalogPreservesTrustAcrossReload(t *testing.T) {
	isolateHome(t)
	cwd := bootstrapProject(t)
	root := filepath.Join(cwd, ".agents", "skills")
	file := filepath.Join(root, "demo", "SKILL.md")
	global := bootstrapGlobal()
	extra := t.TempDir()
	writeProjectFile(t, filepath.Join(extra, "extra", "SKILL.md"), "---\nname: extra\n---\ncustom")
	writeProjectFile(t, filepath.Join(extra, "excluded", "SKILL.md"), "---\nname: excluded\n---\ncustom")
	global.Skills = config.ResourceSettings{Paths: []string{extra}, Disabled: []string{"excluded"}}
	resolved, err := ResolveProjectResources(t.Context(), cwd, global, ProjectTrustOptions{Trust: project.TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	defer resolved.Project.Dispose()
	catalog, err := LoadSkillCatalog(resolved)
	if err != nil {
		t.Fatal(err)
	}
	if !catalog.Has("demo") || !catalog.Has("extra") || catalog.Has("excluded") {
		t.Fatal(catalog.List())
	}
	writeProjectFile(t, file, "---\nname: demo\n---\nunapproved")
	if got := catalog.Get("demo"); got == nil || got.Body != "body" {
		t.Fatal("changed body used without approval", got)
	}
	writeProjectFile(t, filepath.Join(root, "new", "SKILL.md"), "---\nname: new\n---\nunapproved")
	catalog.Reload()
	if catalog.Has("demo") || catalog.Has("new") || catalog.Has("excluded") || !catalog.Has("extra") {
		t.Fatal(catalog.List())
	}
}
