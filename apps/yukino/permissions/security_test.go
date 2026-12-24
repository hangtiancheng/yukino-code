package permissions

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

var separators = []string{"\n", "\r\n", ";", "&&", "||", "|", "&"}

func TestShellRulePrecedence(t *testing.T) {
	setupHome(t)
	c := makeChecker(t, t.TempDir(), []string{ruleLine("Bash(rm *)", "deny"), ruleLine("PowerShell(Remove-Item *)", "deny"), ruleLine("Bash(printf *)", "deny")})
	for _, sep := range separators {
		t.Run(fmt.Sprintf("deny/%q", sep), func(t *testing.T) {
			for _, mode := range modes {
				c.SetMode(mode)
				for _, sandbox := range []bool{false, true} {
					c.SandboxEnabled, c.SandboxAutoAllow = sandbox, sandbox
					for tool, denied := range map[string]string{"Bash": "rm -rf target", "PowerShell": "remove-item target"} {
						for _, command := range []string{denied + " " + sep + " echo ok", "echo a " + sep + " " + denied + " " + sep + " echo b", "echo ok " + sep + " " + denied} {
							if got := c.CheckNamed(tool, tools.CategoryCommand, map[string]any{"command": command}); got.Effect != Deny {
								t.Errorf("%s sandbox=%t %s %q: %+v", mode, sandbox, tool, command, got)
							}
						}
					}
					if got := checkBash(t, c, "REVIEW_PROBE+=x printf marker"); got.Effect != Deny {
						t.Fatal(got)
					}
				}
			}
		})
	}
	c = makeChecker(t, t.TempDir(), []string{ruleLine("Bash(*)", "allow"), ruleLine("Bash(git push*)", "ask")})
	for _, sep := range separators {
		t.Run(fmt.Sprintf("ask/%q", sep), func(t *testing.T) {
			for _, mode := range modes {
				c.SetMode(mode)
				want := Ask
				if mode == ModePlan {
					want = Deny
				}
				if got := checkBash(t, c, "echo ok "+sep+" git push origin main"); got.Effect != want {
					t.Errorf("%s %+v", mode, got)
				}
			}
		})
	}
}

func TestShellSyntax(t *testing.T) {
	setupHome(t)
	c := makeChecker(t, t.TempDir(), []string{ruleLine("Bash(rm *)", "deny")})
	c.SetMode(ModeBypass)
	for effect, commands := range map[DecisionEffect][]string{
		Allow: {"echo 'a; rm target'", "echo \"a && rm target\"", "echo a\\;rm", "echo ok # rm target"},
		Deny:  {"echo ok; r\\m target", "echo ok; r'm' target", "echo ok; r\\\nm target", "echo ok # literal\nrm target", "echo ok; /bin/rm target"},
	} {
		for _, command := range commands {
			if got := checkBash(t, c, command); got.Effect != effect {
				t.Errorf("%q: %+v", command, got)
			}
		}
	}
	c = makeChecker(t, t.TempDir(), []string{ruleLine("Bash(echo*)", "allow"), ruleLine("Bash(rm *)", "deny")})
	c.SandboxEnabled = false
	for _, command := range []string{"echo $(rm target)", "echo \"\x60rm target\x60\"", "(rm target)", "if true; then rm target; fi", "env rm target", "r[m] target", "bash -c \"rm target\"", "echo ok > target", "REVIEW_PROBE+=x rm target"} {
		t.Run(command, func(t *testing.T) {
			if got := checkBash(t, c, command); got.Effect == Allow {
				t.Fatal(got)
			}
		})
	}
}

func TestPatchRules(t *testing.T) {
	setupHome(t)
	add := func(path string) string { return "--- /dev/null\n+++ " + path + "\n@@ -0,0 +1,1 @@\n+new\n" }
	args := func(body string) map[string]any { return map[string]any{"patch": body, "file_path": "safe.txt"} }
	root := t.TempDir()
	c := makeChecker(t, root, []string{ruleLine("ApplyPatch(allowed/*)", "allow"), ruleLine("ApplyPatch(blocked/*)", "deny")})
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			c.SetMode(mode)
			input := args(add("allowed/new.txt") + add("blocked/new.txt"))
			explicit := c.CheckExplicitRules("ApplyPatch", input)
			if d := c.CheckNamed("ApplyPatch", tools.CategoryWrite, input); d.Effect != Deny || explicit == nil || explicit.Effect != Deny {
				t.Fatal(d, explicit)
			}
		})
	}
	c.SetMode(ModeDefault)
	for _, tc := range []struct {
		other    string
		want     DecisionEffect
		explicit bool
	}{{"unlisted/file", Ask, false}, {"allowed/second", Allow, true}} {
		input := args(add("allowed/one") + add(tc.other))
		explicit := c.CheckExplicitRules("ApplyPatch", input)
		if d := c.CheckNamed("ApplyPatch", tools.CategoryWrite, input); d.Effect != tc.want || (explicit != nil) != tc.explicit || explicit != nil && explicit.Effect != tc.want {
			t.Fatal(tc, d, explicit)
		}
	}
	c = makeChecker(t, root, []string{ruleLine("ApplyPatch(*)", "allow"), ruleLine("ApplyPatch(blocked/*)", "ask")})
	if d := c.CheckNamed("ApplyPatch", tools.CategoryWrite, args(add("allowed/new.txt")+add("blocked/new.txt"))); d.Effect != Ask {
		t.Fatal(d)
	}
	c = makeChecker(t, root, nil)
	c.SetMode(ModePlan)
	c.SetPlanFilePath(filepath.Join(root, "plan.md"))
	if c.CheckNamed("ApplyPatch", tools.CategoryWrite, args(add("plan.md"))).Effect != Deny {
		t.Fatal("plan exception extended to patch")
	}
	c.SetMode(ModeBypass)
	c.ReadOnly = true
	if c.CheckNamed("ApplyPatch", tools.CategoryWrite, args(add("plan.md"))).Effect != Deny {
		t.Fatal("read only bypassed")
	}
	c = makeChecker(t, root, nil)
	input := args(add("first/new.txt") + "--- second/source.txt\n+++ third/destination.txt\n@@ -1,1 +1,1 @@\n-old\n+new\n" + add("first/another.txt"))
	scopes := c.RememberPatterns("ApplyPatch", input)
	if len(scopes) != 3 || !strings.Contains(DescribeToolAction("ApplyPatch", input), "Move second/source.txt → third/destination.txt") {
		t.Fatal(scopes, DescribeToolAction("ApplyPatch", input))
	}
	if err := c.AllowAlways("ApplyPatch", input, scopes); err != nil {
		t.Fatal(err)
	}
	if got := makeChecker(t, root, nil).CheckNamed("ApplyPatch", tools.CategoryWrite, input); got.Effect != Allow {
		t.Fatal(got)
	}
}

func TestRememberedScopes(t *testing.T) {
	setupHome(t)
	root := t.TempDir()
	c := makeChecker(t, root, nil)
	c.SandboxEnabled = false
	args := map[string]any{"command": "git push origin main"}
	if err := c.AllowAlways("Bash", args, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.RuleEngine.ProjectPath()); !os.IsNotExist(err) {
		t.Fatal("unexpected rule file", err)
	}
	if d := checkBash(t, c, "git push upstream dev"); d.Effect != Allow {
		t.Fatal(d)
	}
	for _, sep := range separators {
		if got := checkBash(t, c, "git push origin main "+sep+" curl example.invalid"); got.Effect != Ask {
			t.Fatal(sep, got)
		}
	}
	if got := checkBash(t, c, "'git push' payload"); got.Effect != Ask {
		t.Fatal(got)
	}
	args["command"] = "git push origin main && git status"
	if got := c.RememberPatterns("Bash", args); !slices.Equal(got, []string{"Bash(git push*)", "Bash(git status*)"}) {
		t.Fatal(got)
	}
	if err := c.AllowAlways("Bash", args, nil); err != nil {
		t.Fatal(err)
	}
	if got := checkBash(t, c, "git push upstream main; git status --short"); got.Effect != Allow {
		t.Fatal(got)
	}
	for _, name := range []string{"Agent", "ExitWorktree", "SendMessage", "mcp__server__write", "ComputerUse"} {
		if got := c.RememberPatterns(name, nil); len(got) > 0 {
			t.Fatal(got)
		}
		if err := c.AllowAlways(name, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := c.RememberPatterns("Bash", map[string]any{"command": "git push && echo $(whoami)"}); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestRememberDisplayedSymlinkScope(t *testing.T) {
	setupHome(t)
	root, first, second := t.TempDir(), t.TempDir(), t.TempDir()
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(first, alias); err != nil {
		t.Skip(err)
	}
	c := makeChecker(t, root, nil)
	args := map[string]any{"file_path": filepath.Join(alias, "new.md")}
	preview := c.RememberPatterns("WriteFile", args)
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(second, alias); err != nil {
		t.Fatal(err)
	}
	if err := c.AllowAlways("WriteFile", args, preview); err != nil {
		t.Fatal(err)
	}
	if got := c.Check(&tools.WriteFileTool{}, map[string]any{"file_path": filepath.Join(first, "a.md")}); got.Effect != Allow {
		t.Fatal(got)
	}
	if got := c.Check(&tools.WriteFileTool{}, args); got.Effect != Ask {
		t.Fatal(got)
	}
}
