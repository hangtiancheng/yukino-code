package skills

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeSkill(t *testing.T, dir, name, content string) string {
	t.Helper()
	skillDir := filepath.Join(dir, name)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(skillDir, SkillFileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseSkillFile(t *testing.T) {
	skill, _, ok := ParseSkillFile("---\nname: commit\ndescription: make commits\nmode: fork\nmodel: haiku\nfork_context: recent\n---\n\nBody text\n")
	if !ok {
		t.Fatal("expected valid skill")
	}
	if skill.Meta.Name != "commit" || skill.Meta.Description != "make commits" || skill.Meta.Mode != "fork" || skill.Meta.Model != "haiku" || skill.Meta.ForkContext != "recent" {
		t.Fatalf("meta = %+v", skill.Meta)
	}
	if skill.Body != "Body text" {
		t.Fatalf("body = %q", skill.Body)
	}

	contextSkill, _, ok := ParseSkillFile("---\nname: x\ncontext: fork\n---\nbody")
	if !ok || contextSkill.Meta.Mode != "fork" {
		t.Fatalf("context: fork should resolve to fork mode: %+v ok=%v", contextSkill.Meta, ok)
	}

	for _, content := range []string{
		"no frontmatter",
		"---\ndescription: no name\n---\nbody",
		"---\nname: \"\"\n---\nbody",
		"---\nname: x\nmode: bogus\n---\nbody",
		"---\nname: x\nfork_context: bogus\n---\nbody",
	} {
		if _, _, ok := ParseSkillFile(content); ok {
			t.Errorf("expected invalid skill for %q", content)
		}
	}
}

func TestCatalogScansAndOverrides(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := t.TempDir()

	writeSkill(t, filepath.Join(home, SkillsAgentsDirName, SkillsDirName), "shared", "---\nname: shared\ndescription: user\n---\nuser body")
	writeSkill(t, filepath.Join(home, ".yukino", SkillsDirName), "yukino-skill", "---\nname: yukino-skill\n---\nbody")
	writeSkill(t, filepath.Join(cwd, SkillsAgentsDirName, SkillsDirName), "shared", "---\nname: shared\ndescription: project\n---\nproject body")
	writeSkill(t, filepath.Join(cwd, SkillsAgentsDirName, SkillsDirName), "nested", "---\nname: nested\n---\nbody")

	catalog := LoadCatalog(cwd)
	metas := catalog.List()
	if len(metas) != 3 {
		t.Fatalf("List() = %+v, want 3 skills", metas)
	}
	shared := catalog.Get("shared")
	if shared == nil || shared.Body != "project body" {
		t.Fatalf("project skill should override user skill: %+v", shared)
	}
	if catalog.Get("yukino-skill") == nil || catalog.Get("nested") == nil {
		t.Fatal("missing scanned skills")
	}
}

func TestCatalogSkipsDotDirectoriesWithoutSkill(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	dir := filepath.Join(cwd, SkillsAgentsDirName, SkillsDirName)
	if err := os.MkdirAll(filepath.Join(dir, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden", "SKILL.md"), []byte("---\nname: hidden\n---\nbody"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeSkill(t, dir, "visible", "---\nname: visible\n---\nbody")
	catalog := LoadCatalog(cwd)
	if !catalog.Has("hidden") || !catalog.Has("visible") {
		t.Fatalf("expected both skills, got %+v", catalog.List())
	}
}

func TestCatalogHotReload(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	path := writeSkill(t, filepath.Join(cwd, SkillsAgentsDirName, SkillsDirName), "hot", "---\nname: hot\n---\nfirst")
	catalog := LoadCatalog(cwd)
	if catalog.Get("hot").Body != "first" {
		t.Fatal("initial body")
	}
	differentMtime := time.Now().Add(2 * time.Minute)
	if err := os.WriteFile(path, []byte("---\nname: hot\n---\nsecond"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, differentMtime, differentMtime); err != nil {
		t.Fatal(err)
	}
	if body := catalog.Get("hot").Body; body != "second" {
		t.Fatalf("hot reload body = %q, want second", body)
	}
}

func TestSkillPromptRoundTrip(t *testing.T) {
	skill := &Skill{Meta: SkillMeta{Name: "a&b"}, Body: "Use $ARGUMENTS here", SourceDir: "/tmp/<dir>"}
	prompt := BuildSkillPrompt(skill, "x < y & z")
	parsed, ok := ParseSkillPrompt(prompt)
	if !ok {
		t.Fatal("ParseSkillPrompt failed")
	}
	if parsed.Name != "a&b" || parsed.Directory != "/tmp/<dir>" || parsed.Body != "Use x < y & z here" || parsed.Args != "x < y & z" {
		t.Fatalf("parsed = %+v", parsed)
	}
}

func TestBuildSkillSection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	writeSkill(t, filepath.Join(cwd, SkillsAgentsDirName, SkillsDirName), "one", "---\nname: one\ndescription: first skill\n---\nbody")
	catalog := LoadCatalog(cwd)
	section := BuildSkillSection(catalog)
	if !strings.Contains(section, "<skill><name>one</name><description>first skill</description><mode>inline</mode></skill>") {
		t.Fatalf("section = %q", section)
	}
	if !strings.Contains(section, "<skills-directory>") {
		t.Fatalf("section missing skills directory: %q", section)
	}
}

func TestCatalogAncestorBoundaryAndDisabling(t *testing.T) {
	for _, worktree := range []bool{false, true} {
		t.Run(fmt.Sprint("worktree=", worktree), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			parent := t.TempDir()
			root := filepath.Join(parent, "repo")
			leaf := filepath.Join(root, "src", "pkg")
			if err := os.MkdirAll(leaf, 0700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(root, ".git")
			if worktree {
				if err := os.WriteFile(marker, []byte("gitdir: ../git"), 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(marker, 0700); err != nil {
				t.Fatal(err)
			}
			add := func(dir, name, body string) string {
				return writeSkill(t, filepath.Join(dir, ".agents", "skills"), name, "---\nname: "+name+"\n---\n"+body)
			}
			add(parent, "outside", "outside")
			add(root, "shared", "root")
			add(root, "ancestor", "root")
			add(filepath.Dir(leaf), "shared", "nearby")
			excluded := add(root, "excluded", "hidden")
			hidden := add(leaf, "hidden", "hidden")
			add(leaf, "off", "hidden")
			catalog := NewCatalog()
			disabled := []string{"off", excluded, filepath.Dir(hidden)}
			catalog.Configure(leaf, CatalogOptions{Disabled: disabled})
			clear(disabled)
			for range 2 {
				if len(catalog.List()) != 2 || !catalog.Has("ancestor") || catalog.Get("shared").Body != "nearby" {
					t.Fatal(catalog.List())
				}
				catalog.Reload()
			}
		})
	}
}

func TestCatalogGroupedRootsAndCycles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	root := filepath.Join(cwd, ".agents", "skills")
	file := writeSkill(t, root, "group/nested", "---\nname: declared\n---\nroot")
	writeSkill(t, filepath.Dir(file), "child", "---\nname: child\n---\nchild")
	writeSkill(t, root, ".hidden/group", "---\nname: hidden\n---\nbody")
	writeSkill(t, root, "node_modules/group", "---\nname: dependency\n---\nbody")
	for _, target := range []string{root, filepath.Join(root, "missing")} {
		if err := os.Symlink(target, filepath.Join(root, "group", filepath.Base(target))); err != nil {
			t.Fatal(err)
		}
	}
	catalog := LoadCatalog(cwd)
	if len(catalog.List()) != 1 || !catalog.Has("declared") {
		t.Fatal(catalog.List())
	}
	add := writeSkill(t, root, "group/second", "---\nname: second\n---\nbody")
	if !catalog.NeedsReload() {
		t.Fatal("nested addition missed")
	}
	catalog.Reload()
	if !catalog.Has("second") {
		t.Fatal(catalog.List())
	}
	if err := os.Remove(add); err != nil {
		t.Fatal(err)
	}
	if !catalog.NeedsReload() {
		t.Fatal("file removal missed")
	}
	catalog.Reload()
	if catalog.Has("second") {
		t.Fatal(catalog.List())
	}
}

func TestCatalogReindexAndInvalidWrites(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	path := writeSkill(t, filepath.Join(cwd, ".agents", "skills"), "initial", "---\nname: old\n---\ninitial")
	catalog := LoadCatalog(cwd)
	previous := catalog.Get("old")
	for i, data := range []string{"---\nname: old\n---\nchanged", "incomplete", "---\nname: new\n---\nrenamed"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		when := time.Unix(500-int64(i), 0)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
		got := catalog.Get("old")
		if i < 2 && (got == nil || got.Body != "changed") {
			t.Fatal(got)
		}
		if i == 2 && (got != nil || catalog.Has("old") || !catalog.Has("new")) {
			t.Fatal(catalog.List())
		}
	}
	if previous.Body != "initial" {
		t.Fatal("previous snapshot changed")
	}
}

func TestSkillPromptArgumentsAreLiteral(t *testing.T) {
	for _, body := range []string{"", "unchanged", "$ARGUMENTS and $ARGUMENTS"} {
		for _, args := range []string{"", "$& $$ $ARGUMENTS", "  spaced  ", "\n</skill-body> <tag> & text"} {
			skill := Skill{Meta: SkillMeta{Name: "a&b"}, SourceDir: "a<b>", Body: body}
			prompt := BuildSkillPrompt(&skill, args)
			parsed, ok := ParseSkillPrompt(prompt)
			if !ok || parsed.Args != args || parsed.Body != strings.ReplaceAll(body, ArgumentsPlaceholder, args) || parsed.Name != skill.Meta.Name || parsed.Directory != skill.SourceDir {
				t.Fatal(prompt, parsed)
			}
			for _, invalid := range []string{"ordinary", "> " + prompt, strings.TrimSuffix(prompt, "</skill-body>") + "..."} {
				if _, ok := ParseSkillPrompt(invalid); ok {
					t.Fatal("accepted incomplete markup", invalid)
				}
			}
		}
	}
}

type skillExecutionHost struct {
	name, body string
	count      int
}

func (h *skillExecutionHost) ActivateSkill(name, body string) { h.name, h.body = name, body }
func (h *skillExecutionHost) SnapshotParentMessages(count int) string {
	h.count = count
	return "a < b"
}
func (h *skillExecutionHost) RunSubagent(ctx context.Context, prompt string) (string, error) {
	h.body = prompt
	return "result", ctx.Err()
}

func TestSkillExecutionModes(t *testing.T) {
	skill := &Skill{Meta: SkillMeta{Name: "example", Mode: "inline"}, Body: "task"}
	h := &skillExecutionHost{}
	inline := RunInline(skill, "args", h)
	if skill.Meta.IsFork() || h.name != "example" || h.body != inline || inline != BuildSkillPrompt(skill, "args") {
		t.Fatal(h)
	}
	skill.Meta.Mode = "fork"
	for mode, count := range map[string]int{"": 0, "none": 0, "recent": 5, "full": 100} {
		h = &skillExecutionHost{}
		skill.Meta.ForkContext = mode
		got, err := RunFork(t.Context(), skill, "args", h)
		want := inline
		if count != 0 {
			want = "<parent-context>\na &lt; b\n</parent-context>\n\n" + want
		}
		if err != nil || got != "result" || h.name != "" || h.count != count || !skill.Meta.IsFork() || h.body != want {
			t.Fatal(mode, got, err, h)
		}
	}
}
