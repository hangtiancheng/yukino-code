package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Cleanup(func() { _ = storage.CloseDatabase() })
	return home
}

func canonical(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func manifestEntry(manifest []ManifestEntry, kind ManifestKind, path string) *ManifestEntry {
	for i := range manifest {
		if manifest[i].Kind == kind && manifest[i].Path == path {
			return &manifest[i]
		}
	}
	return nil
}

func TestDiscoverProjectManifestAndFingerprint(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), "model: project-model\nextensions:\n  - name: demo\n    path: ext/main.js\n")
	writeFile(t, filepath.Join(cwd, ".mcp.json"), `{"mcpServers":{"demo":{"command":"echo","args":["hi"]}}}`)
	writeFile(t, filepath.Join(cwd, ".yukino", "prompts", "hello.md"), "prompt body")
	writeFile(t, filepath.Join(cwd, ".yukino", "workflows", "run.js"), "export default {}")
	writeFile(t, filepath.Join(cwd, ".agents", "skills", "demo", "SKILL.md"), "---\nname: demo\n---\nbody")
	writeFile(t, filepath.Join(cwd, ".yukino", "ext", "main.js"), "export function activate() {}")
	writeFile(t, filepath.Join(cwd, ".yukino", "ext", "dep.js"), "export const x = 1")

	discovery, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	if discovery.Identity != Digest(cwd) {
		t.Fatalf("identity = %s", discovery.Identity)
	}
	if discovery.Config.Model == nil || *discovery.Config.Model != "project-model" {
		t.Fatalf("config = %+v", discovery.Config)
	}
	checks := []struct {
		kind    ManifestKind
		path    string
		content string
	}{
		{KindConfig, filepath.Join(cwd, ".yukino", "config.yaml"), "model: project-model\nextensions:\n  - name: demo\n    path: ext/main.js\n"},
		{KindMcp, filepath.Join(cwd, ".mcp.json"), `{"mcpServers":{"demo":{"command":"echo","args":["hi"]}}}`},
		{KindPrompts, filepath.Join(cwd, ".yukino", "prompts", "hello.md"), "prompt body"},
		{KindWorkflow, filepath.Join(cwd, ".yukino", "workflows", "run.js"), "export default {}"},
		{KindSkills, filepath.Join(cwd, ".agents", "skills", "demo", "SKILL.md"), "---\nname: demo\n---\nbody"},
		{KindExtension, filepath.Join(cwd, ".yukino", "ext", "main.js"), "export function activate() {}"},
		{KindExtension, filepath.Join(cwd, ".yukino", "ext", "dep.js"), "export const x = 1"},
	}
	for _, check := range checks {
		entry := manifestEntry(discovery.Manifest, check.kind, check.path)
		if entry == nil {
			t.Fatalf("missing manifest entry %s %s", check.kind, check.path)
		}
		if entry.Digest != Digest(check.content) {
			t.Fatalf("digest mismatch for %s", check.path)
		}
	}
	if discovery.McpSources["demo"] != filepath.Join(cwd, ".mcp.json") {
		t.Fatalf("mcpSources = %v", discovery.McpSources)
	}
	if len(discovery.Extensions) != 1 || discovery.Extensions[0].Path != filepath.Join(cwd, ".yukino", "ext", "main.js") {
		t.Fatalf("extensions = %v", discovery.Extensions)
	}
	if len(discovery.Resources.Skills) != 1 || discovery.Resources.Skills[0] != filepath.Join(cwd, ".agents", "skills") {
		t.Fatalf("skills = %v", discovery.Resources.Skills)
	}

	again, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	if again.Fingerprint != discovery.Fingerprint {
		t.Fatal("fingerprint unstable across identical discoveries")
	}

	writeFile(t, filepath.Join(cwd, ".yukino", "prompts", "hello.md"), "edited prompt")
	afterPrompt, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	if afterPrompt.Fingerprint != discovery.Fingerprint {
		t.Fatal("prompt content must not change the execution fingerprint")
	}
	writeFile(t, filepath.Join(cwd, ".yukino", "workflows", "run.js"), "export default { changed: true }")
	afterWorkflow, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	if afterWorkflow.Fingerprint == discovery.Fingerprint {
		t.Fatal("workflow content must change the execution fingerprint")
	}
}

func TestExecutionJSONFieldOrder(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), "model: m\nendpoint: https://example.com/v1\nenv:\n  B: '2'\n  A: '1'\n")
	writeFile(t, filepath.Join(cwd, ".yukino", "workflows", "run.js"), "x")
	discovery, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := executionJSON(discovery.McpServers, discovery.Config, discovery.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"mcpServers", "model", "endpoint", "hooks", "extensions", "env", "files"}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("execution keys = %v, want %v", keys, want)
	}
	if !bytes.Contains(data, []byte(`"env":{"A":"1","B":"2"}`)) {
		t.Fatalf("env keys must be sorted: %s", data)
	}
	if discovery.Fingerprint != DigestBytes(data) {
		t.Fatal("fingerprint must be sha256 of the execution JSON")
	}
}

func TestDiscoverProjectDisabled(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, ".mcp.json"), `{"mcpServers":{"demo":{"command":"echo"}}}`)
	discovery, err := DiscoverProject(cwd, true)
	if err != nil {
		t.Fatal(err)
	}
	if discovery.Fingerprint != Digest("disabled") || len(discovery.Manifest) != 0 || len(discovery.McpServers) != 0 {
		t.Fatalf("disabled discovery = %+v", discovery)
	}
}

func TestDiscoverProjectSymlinkEscape(t *testing.T) {
	isolateHome(t)
	outside := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(outside, "secret.md"), "secret")

	t.Run("symlinked resource directory", func(t *testing.T) {
		cwd := canonical(t, t.TempDir())
		writeFile(t, filepath.Join(cwd, ".yukino", "keep.txt"), "x")
		if err := os.Symlink(outside, filepath.Join(cwd, ".yukino", "prompts")); err != nil {
			t.Fatal(err)
		}
		if _, err := DiscoverProject(cwd, false); err == nil || !strings.Contains(err.Error(), UnsafePathError) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("symlinked resource file", func(t *testing.T) {
		cwd := canonical(t, t.TempDir())
		writeFile(t, filepath.Join(cwd, ".yukino", "prompts", "keep.md"), "x")
		if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(cwd, ".yukino", "prompts", "link.md")); err != nil {
			t.Fatal(err)
		}
		if _, err := DiscoverProject(cwd, false); err == nil || !strings.Contains(err.Error(), UnsafePathError) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("escaping prompts path", func(t *testing.T) {
		cwd := canonical(t, t.TempDir())
		writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), "prompts:\n  paths:\n    - ../../outside\n")
		if _, err := DiscoverProject(cwd, false); err == nil || !strings.Contains(err.Error(), UnsafePathError) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestDiscoverProjectAncestorSkills(t *testing.T) {
	isolateHome(t)
	root := canonical(t, t.TempDir())
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, ".agents", "skills", "parent", "SKILL.md"), "parent skill")
	child := filepath.Join(root, "sub")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	discovery, err := DiscoverProject(child, false)
	if err != nil {
		t.Fatal(err)
	}
	if manifestEntry(discovery.Manifest, KindSkills, filepath.Join(root, ".agents", "skills", "parent", "SKILL.md")) == nil {
		t.Fatalf("ancestor skill missing: %+v", discovery.Manifest)
	}
	if len(discovery.Resources.Skills) != 2 || discovery.Resources.Skills[0] != filepath.Join(root, ".agents", "skills") {
		t.Fatalf("skills = %v", discovery.Resources.Skills)
	}
}

func TestDiscoverProjectSkillSymlinks(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, "real", "SKILL.md"), "real skill")
	writeFile(t, filepath.Join(cwd, "noskill", "README.md"), "no skill file")
	outside := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(outside, "SKILL.md"), "outside skill")
	skillsDir := filepath.Join(cwd, ".agents", "skills")
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"link": filepath.Join(cwd, "real"), "link-out": outside, "link-noskill": filepath.Join(cwd, "noskill")} {
		if err := os.Symlink(target, filepath.Join(skillsDir, name)); err != nil {
			t.Fatal(err)
		}
	}
	discovery, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	if manifestEntry(discovery.Manifest, KindSkills, filepath.Join(cwd, "real", "SKILL.md")) == nil {
		t.Fatal("in-project skill symlink must be followed")
	}
	for _, entry := range discovery.Manifest {
		if strings.Contains(entry.Path, outside) || strings.Contains(entry.Path, "noskill") {
			t.Fatalf("unsafe skill scanned: %+v", entry)
		}
	}
	found := false
	for _, path := range discovery.Resources.Skills {
		if path == filepath.Join(cwd, "real") {
			found = true
		}
	}
	if !found {
		t.Fatalf("link target missing from resources: %v", discovery.Resources.Skills)
	}
}

func TestDiscoverProjectLimits(t *testing.T) {
	isolateHome(t)
	t.Run("bounded file", func(t *testing.T) {
		cwd := canonical(t, t.TempDir())
		writeFile(t, filepath.Join(cwd, ".yukino", "prompts", "big.md"), strings.Repeat("x", MaxResourceBytes+1))
		if _, err := DiscoverProject(cwd, false); err == nil || !strings.Contains(err.Error(), BoundedFileError) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("too many files", func(t *testing.T) {
		cwd := canonical(t, t.TempDir())
		for i := 0; i <= MaxResourceFiles; i++ {
			writeFile(t, filepath.Join(cwd, ".yukino", "prompts", fmt.Sprintf("f%04d.md", i)), "x")
		}
		if _, err := DiscoverProject(cwd, false); err == nil || !strings.Contains(err.Error(), TooManyFilesError) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestDiscoverProjectMcpIsolation(t *testing.T) {
	isolateHome(t)
	cases := map[string]string{
		"extra top-level key": `{"mcpServers":{},"other":1}`,
		"entry name":          `{"mcpServers":{"demo":{"name":"x","command":"echo"}}}`,
		"entry transport":     `{"mcpServers":{"demo":{"transport":"stdio","command":"echo"}}}`,
		"invalid json":        `{`,
		"invalid type":        `{"mcpServers":{"demo":{"type":"sse","url":"https://example.com"}}}`,
		"forbidden field":     `{"mcpServers":{"demo":{"command":"echo","cwd":"/tmp"}}}`,
		"missing endpoint":    `{"mcpServers":{"demo":{}}}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			cwd := canonical(t, t.TempDir())
			writeFile(t, filepath.Join(cwd, ".mcp.json"), content)
			got, err := DiscoverProject(cwd, false)
			if err != nil || len(got.McpServers) != 0 || len(got.Manifest) != 0 || len(got.McpSources) != 0 {
				t.Fatalf("invalid MCP file should be ignored: %+v, %v", got, err)
			}
		})
	}
	t.Run("document order", func(t *testing.T) {
		cwd := canonical(t, t.TempDir())
		writeFile(t, filepath.Join(cwd, ".mcp.json"), `{"mcpServers":{"zeta":{"command":"echo"},"alpha":{"url":"https://example.com"}}}`)
		discovery, err := DiscoverProject(cwd, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(discovery.McpServers) != 2 || discovery.McpServers[0].Name != "zeta" || discovery.McpServers[1].Name != "alpha" {
			t.Fatalf("servers = %+v", discovery.McpServers)
		}
		if discovery.McpServers[0].Transport != "stdio" || discovery.McpServers[1].Transport != "http" {
			t.Fatalf("transports = %+v", discovery.McpServers)
		}
	})
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
}

func gitRun(t *testing.T, cwd string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestLinkedSkillGitBoundary(t *testing.T) {
	requireGit(t)
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	gitRun(t, cwd, "init", "-q")
	writeFile(t, filepath.Join(cwd, "linked-root", "SKILL.md"), "root")
	writeFile(t, filepath.Join(cwd, "linked-root", "tracked", "SKILL.md"), "tracked")
	gitRun(t, cwd, "add", "linked-root/SKILL.md", "linked-root/tracked/SKILL.md")
	gitRun(t, cwd, "-c", "user.email=test@example.com", "-c", "user.name=test", "commit", "-q", "-m", "track")
	writeFile(t, filepath.Join(cwd, "linked-root", "untracked", "SKILL.md"), "depth one")
	writeFile(t, filepath.Join(cwd, "linked-root", "untracked", "a", "b", "SKILL.md"), "too deep")
	writeFile(t, filepath.Join(cwd, "linked-root", "tracked", "deep", "SKILL.md"), "below tracked boundary")
	writeFile(t, filepath.Join(cwd, "linked-root", "tracked", "deep", "nested", "SKILL.md"), "too deep below tracked")
	skillsDir := filepath.Join(cwd, ".agents", "skills")
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(cwd, "linked-root"), filepath.Join(skillsDir, "link")); err != nil {
		t.Fatal(err)
	}
	discovery, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	scanned := map[string]bool{}
	for _, entry := range discovery.Manifest {
		if entry.Kind == KindSkills {
			scanned[entry.Path] = true
		}
	}
	for _, want := range []string{
		filepath.Join(cwd, "linked-root", "tracked", "SKILL.md"),
		filepath.Join(cwd, "linked-root", "untracked", "SKILL.md"),
		filepath.Join(cwd, "linked-root", "tracked", "deep", "SKILL.md"),
	} {
		if !scanned[want] {
			t.Fatalf("missing scanned skill %s", want)
		}
	}
	for _, unwanted := range []string{
		filepath.Join(cwd, "linked-root", "untracked", "a", "b", "SKILL.md"),
		filepath.Join(cwd, "linked-root", "tracked", "deep", "nested", "SKILL.md"),
	} {
		if scanned[unwanted] {
			t.Fatalf("untracked depth limit must skip %s", unwanted)
		}
	}
}

func TestLinkedSkillAgentsDirUnlimitedDepth(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, ".agents", "extra-root", "SKILL.md"), "root")
	writeFile(t, filepath.Join(cwd, ".agents", "extra-root", "a", "b", "c", "SKILL.md"), "deep")
	skillsDir := filepath.Join(cwd, ".agents", "skills")
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(cwd, ".agents", "extra-root"), filepath.Join(skillsDir, "link")); err != nil {
		t.Fatal(err)
	}
	discovery, err := DiscoverProject(cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	if manifestEntry(discovery.Manifest, KindSkills, filepath.Join(cwd, ".agents", "extra-root", "a", "b", "c", "SKILL.md")) == nil {
		t.Fatal(".agents trees must scan without the untracked depth limit")
	}
}

func TestDiscoverProjectSkipsGlobalConfigPath(t *testing.T) {
	home := canonical(t, isolateHome(t))
	writeFile(t, filepath.Join(home, ".yukino", "config.yaml"), "model: global-model\n")
	discovery, err := DiscoverProject(home, false)
	if err != nil {
		t.Fatal(err)
	}
	if discovery.Config.Model != nil {
		t.Fatalf("global config must be skipped, got %+v", discovery.Config)
	}
	for _, entry := range discovery.Manifest {
		if entry.Kind == KindConfig {
			t.Fatal("global config must not enter the manifest")
		}
	}
	if discovery.ConfigPath != filepath.Join(home, ".yukino", "config.yaml") {
		t.Fatalf("configPath = %s", discovery.ConfigPath)
	}
}

func TestConcurrentManifestOrderAndLimits(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	dir := filepath.Join(cwd, DirName, PromptsDir)
	for i := 31; i >= 0; i-- {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("%02d.md", i)), strings.Repeat("a", i))
	}
	var fingerprint string
	for range 6 {
		d, err := DiscoverProject(cwd, false)
		if err != nil || len(d.Manifest) != 32 {
			t.Fatal(err, d)
		}
		for i, e := range d.Manifest {
			if e.Path != filepath.Join(dir, fmt.Sprintf("%02d.md", i)) || e.Digest != Digest(strings.Repeat("a", i)) {
				t.Fatal(i, e)
			}
		}
		if fingerprint != "" && fingerprint != d.Fingerprint {
			t.Fatal("unstable fingerprint")
		}
		fingerprint = d.Fingerprint
	}
	writeFile(t, filepath.Join(dir, "05.md"), strings.Repeat("x", MaxResourceBytes+1))
	if _, err := DiscoverProject(cwd, false); err == nil || !strings.Contains(err.Error(), BoundedFileError) {
		t.Fatal(err)
	}
}
