package yukino_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
)

func TestSessionChecksChangedManifestOnModelSwitch(t *testing.T) {
	for _, initial := range []string{"once", "persistent", "no callback"} {
		t.Run(initial, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			cwd := t.TempDir()
			dir := filepath.Join(cwd, ".yukino")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			writeTheme := func(theme string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("theme: "+theme+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			writeTheme("dark")
			p := config.ProviderConfig{Name: "test", Protocol: "anthropic", Model: "one"}
			opts := yukino.AgentSessionOptions{Cwd: cwd, Provider: &p, Client: fakeClient{}, TrustProject: initial != "persistent"}
			var requests []project.ProjectTrustRequest
			decision := project.TrustPersistent
			if initial != "no callback" {
				opts.OnTrustRequest = func(ctx context.Context, id string, request project.ProjectTrustRequest) (project.TrustDecision, error) {
					if id == "" || ctx.Err() != nil {
						t.Fatal(id, ctx.Err())
					}
					requests = append(requests, request)
					return decision, nil
				}
			}
			s := openModelSession(t, opts)
			requests = nil
			switchTo := func(model, theme string, count int) {
				t.Helper()
				if err := s.SetModel(p.WithModel(model), fakeClient{}); err != nil {
					t.Fatal(err)
				}
				settings, err := callHandler(t, s, "get_settings", nil)
				if err != nil || settings.(map[string]any)["values"].(config.RuntimePreferences).Theme != theme || len(requests) != count {
					t.Fatal(settings, err, requests)
				}
			}
			switchTo("unchanged", "dark", 0)
			writeTheme("light")
			switchTo("display-change", "light", 0)
			workflows := filepath.Join(dir, "workflows")
			if err := os.Mkdir(workflows, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(workflows, "task.js"), []byte("// new workflow"), 0600); err != nil {
				t.Fatal(err)
			}
			decision = project.TrustDeny
			if initial == "no callback" {
				switchTo("changed", "auto", 0)
				return
			}
			switchTo("changed", "auto", 1)
			if !requests[0].Changed || len(requests[0].Manifest) == 0 {
				t.Fatal(requests)
			}
			decision = project.TrustOnce
			switchTo("approved", "light", 2)
			switchTo("still-approved", "light", 2)
		})
	}
}
