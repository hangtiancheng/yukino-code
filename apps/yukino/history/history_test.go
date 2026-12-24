package history

import (
	"os"
	"path/filepath"

	"sync"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func setupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func strPtr(s string) *string { return &s }

func canonicalCwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(wd)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestRetainsDuplicateInputsDedupesConsecutiveTexts(t *testing.T) {
	setupHome(t)
	wd := canonicalCwd(t)
	first, err := RecordInput(InputOptions{Text: "continue", Cwd: wd, SessionID: strPtr("one"), Source: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := RecordInput(InputOptions{Text: "continue", Cwd: wd, SessionID: strPtr("two"), Source: "ws"})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatal("entries must have distinct ids")
	}
	inputs := mustHistory(LoadInputs())
	if len(inputs) != 2 || *inputs[0].SessionID != "one" || *inputs[1].SessionID != "two" {
		t.Fatalf("inputs = %+v", inputs)
	}
	if texts := mustHistory(LoadInputTexts()); len(texts) != 1 || texts[0] != "continue" {
		t.Fatalf("texts = %v, want [continue]", texts)
	}
	projects := mustHistory(ListProjects())
	if len(projects) != 1 {
		t.Fatalf("projects = %+v, want 1", projects)
	}
	key, err := storage.ProjectKey(wd)
	if err != nil {
		t.Fatal(err)
	}
	if projects[0].ProjectKey != key || projects[0].Cwd != wd {
		t.Fatalf("project = %+v, want key %s cwd %s", projects[0], key, wd)
	}
}

func TestCanonicalizesAliasesAndRegistersProjectsWithoutInput(t *testing.T) {
	home := setupHome(t)
	project := filepath.Join(home, "project")
	alias := filepath.Join(home, "alias")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(project, alias); err != nil {
		t.Fatal(err)
	}
	if err := RegisterProject(alias); err != nil {
		t.Fatal(err)
	}
	if err := RegisterProject(project); err != nil {
		t.Fatal(err)
	}
	projects := mustHistory(ListProjects())
	if len(projects) != 1 {
		t.Fatalf("projects = %+v, want 1", projects)
	}
	real, err := filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatal(err)
	}
	if projects[0].Cwd != real {
		t.Fatalf("cwd = %s, want %s", projects[0].Cwd, real)
	}
	if inputs := mustHistory(LoadInputs()); len(inputs) != 0 {
		t.Fatalf("inputs = %+v, want none", inputs)
	}
	info, err := os.Stat(storage.YukinoPath(storage.DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("activity mode = %o, want 600", info.Mode().Perm())
	}
}

func TestConcurrentWritersPreserveUpdates(t *testing.T) {
	setupHome(t)
	wd := canonicalCwd(t)
	if err := RegisterProject(wd); err != nil {
		t.Fatal(err)
	}
	help := "help"
	var wg sync.WaitGroup
	for worker := 0; worker < 3; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, err := RecordInput(InputOptions{Text: "/help", Cwd: wd, Source: "sdk", CommandName: &help}); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if got := mustHistory(GetCommandUsage()).Entries["help"].UsageCount; got != 60 {
		t.Fatalf("usageCount = %d, want 60", got)
	}
	if got := len(mustHistory(LoadInputs())); got != 60 {
		t.Fatalf("inputs = %d, want 60", got)
	}
}

func TestRecordInputRejectsInvalidEntries(t *testing.T) {
	setupHome(t)
	if _, err := RecordInput(InputOptions{Text: "", Cwd: canonicalCwd(t), Source: "cli"}); err == nil {
		t.Fatal("empty text must be rejected")
	}
	if _, err := RecordInput(InputOptions{Text: "x", Cwd: canonicalCwd(t), Source: "bogus"}); err == nil {
		t.Fatal("invalid source must be rejected")
	}
	bad := "../escape"
	if _, err := RecordInput(InputOptions{Text: "x", Cwd: canonicalCwd(t), Source: "cli", SessionID: &bad}); err == nil {
		t.Fatal("invalid session id must be rejected")
	}
}

func mustHistory[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
