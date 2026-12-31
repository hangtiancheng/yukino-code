package permissions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

var modes = []PermissionMode{ModeDefault, ModeAcceptEdits, ModeBypass, ModePlan}

func TestDelegatedModes(t *testing.T) {
	setupHome(t)
	for _, teammate := range []bool{true, false} {
		for configured, want := range map[PermissionMode][4]PermissionMode{
			"":              {ModeDefault, ModeAcceptEdits, ModeBypass, ModeDefault},
			ModeDefault:     {ModeDefault, ModeAcceptEdits, ModeBypass, ModeDefault},
			ModeAcceptEdits: {ModeAcceptEdits, ModeAcceptEdits, ModeBypass, ModeAcceptEdits},
			ModeBypass:      {ModeBypass, ModeBypass, ModeBypass, ModeBypass},
			ModePlan:        {ModePlan, ModeAcceptEdits, ModeBypass, ModePlan},
		} {
			t.Run(fmt.Sprintf("configured=%s/teammate=%t", configured, teammate), func(t *testing.T) {
				parent := makeChecker(t, t.TempDir(), nil)
				child := parent.ForSubagent(t.TempDir(), configured)
				child.Teammate = teammate
				scoped := child.ForCwd(t.TempDir())
				if scoped.Teammate != teammate {
					t.Fatal("lost role on cwd change")
				}
				for i, mode := range modes {
					parent.SetMode(mode)
					if child.Mode() != want[i] || scoped.Mode() != want[i] {
						t.Fatalf("parent %q: child %q, scoped %q, want %q", mode, child.Mode(), scoped.Mode(), want[i])
					}
				}
			})
		}
		t.Run(fmt.Sprintf("local transitions/teammate=%t", teammate), func(t *testing.T) {
			parent := makeChecker(t, t.TempDir(), nil)
			parent.SandboxEnabled = false
			child := parent.ForSubagent(t.TempDir(), ModePlan)
			child.Teammate = teammate
			sibling := parent.ForSubagent(t.TempDir(), "")
			child.SetMode(ModeAcceptEdits)
			if sibling.Mode() != ModeDefault || parent.Mode() != ModeDefault {
				t.Fatal("child mode escaped")
			}
			child.SetMode(ModeBypass)
			for _, mode := range modes {
				parent.SetMode(mode)
				if child.Mode() != ModeBypass || checkBash(t, child, "pnpm test").Effect != Allow || child.Check(&tools.WriteFileTool{}, map[string]any{"file_path": "a.ts"}).Effect != Allow {
					t.Fatal(mode)
				}
				if (mode == ModePlan || mode == ModeDefault) && sibling.Mode() != ModeDefault {
					t.Fatal("sibling mode escaped")
				}
			}
		})
	}
}

func TestAgentPaths(t *testing.T) {
	setupHome(t)
	outside := filepath.Join(filepath.VolumeName(t.TempDir())+string(os.PathSeparator), "outside-yukino-project", "file.ts")
	args := map[string]any{"file_path": outside}
	for _, role := range []string{"main", "subagent", "teammate"} {
		t.Run(role, func(t *testing.T) {
			for _, rule := range []string{"", "ask", "deny", "allow"} {
				t.Run("rule="+rule, func(t *testing.T) {
					var rules []string
					if rule != "" {
						rules = []string{ruleLine("ReadFile(*)", rule), ruleLine("WriteFile(*)", rule)}
					}
					parent := makeChecker(t, t.TempDir(), rules)
					c := parent
					if role != "main" {
						c = parent.ForSubagent(t.TempDir(), "")
						c.Teammate = role == "teammate"
					}
					for _, mode := range modes {
						t.Run(string(mode), func(t *testing.T) {
							parent.SetMode(mode)
							expectedMode := mode
							if mode == ModePlan && role != "main" {
								expectedMode = ModeDefault
							}
							if c.Mode() != expectedMode {
								t.Fatal(c.Mode())
							}
							read, write := Allow, Ask
							if mode == ModeBypass {
								write = Allow
							}
							if rule != "" {
								read = DecisionEffect(rule)
								write = DecisionEffect(rule)
							}
							if expectedMode == ModePlan {
								write = Deny
							}
							got := c.Check(&tools.ReadFileTool{}, args)
							if got.Effect != read || rule != "" && got.Reason != "Permission rule: "+rule {
								t.Errorf("read %+v want %s", got, read)
							}
							got = c.Check(&tools.WriteFileTool{}, args)
							reason := ""
							switch {
							case expectedMode == ModePlan:
								reason = "Plan mode forbids mutations"
							case rule != "":
								reason = "Permission rule: " + rule
							case write == Ask:
								reason = "Path " + outside + " is outside allowed directories"
							}
							if got.Effect != write || reason != "" && got.Reason != reason {
								t.Errorf("write %+v want %s %s", got, write, reason)
							}
							if rule == "" {
								for _, name := range []string{"Glob", "Grep"} {
									if d := c.CheckNamed(name, tools.CategoryRead, map[string]any{"path": outside, "pattern": "**/*"}); d.Effect != Allow {
										t.Fatal(d)
									}
								}
								if d := c.Check(&tools.EditFileTool{}, args); d.Effect != write {
									t.Fatal(d)
								}
								if d := c.CheckNamed("WriteProbe", tools.CategoryWrite, map[string]any{"path": outside}); d.Effect != write {
									t.Fatal(d)
								}
							}
						})
					}
				})
			}
		})
	}
	for _, mode := range modes {
		t.Run("plan override/"+string(mode), func(t *testing.T) {
			parent := makeChecker(t, t.TempDir(), nil)
			parent.SetMode(mode)
			for _, teammate := range []bool{false, true} {
				c := parent.ForSubagent(t.TempDir(), ModePlan)
				c.Teammate = teammate
				c.SetPlanFilePath(outside + ".plan.md")
				want, plan := Deny, Allow
				if mode == ModeAcceptEdits {
					want, plan = Ask, Ask
				}
				if mode == ModeBypass {
					want = Allow
				}
				if c.Check(&tools.WriteFileTool{}, args).Effect != want || c.Check(&tools.WriteFileTool{}, map[string]any{"file_path": c.CurrentPlanPath()}).Effect != plan || c.Check(&tools.ReadFileTool{}, args).Effect != Allow {
					t.Fatal(c.Mode())
				}
			}
		})
	}
}
func TestPlanAndSandboxPrecedence(t *testing.T) {
	setupHome(t)
	for _, effect := range []string{"allow", "ask"} {
		t.Run(effect, func(t *testing.T) {
			c := makeChecker(t, t.TempDir(), []string{ruleLine("WriteFile(*)", effect), ruleLine("Bash(*)", effect), ruleLine("ExitPlanMode(*)", "deny")})
			c.SetMode(ModePlan)
			if c.Check(&tools.WriteFileTool{}, map[string]any{"file_path": "a.ts"}).Effect != Deny || checkBash(t, c, "touch a.ts").Effect != Deny || c.CheckNamed("ExitPlanMode", tools.CategoryCommand, nil).Effect != Deny || c.CheckNamed("Agent", tools.CategoryCommand, nil).Effect != Allow {
				t.Fatal("unexpected plan exception")
			}
		})
	}
	for _, command := range []string{"touch docker ps", "rm docker images", "mydocker ps"} {
		t.Run(command, func(t *testing.T) {
			c := makeChecker(t, t.TempDir(), nil)
			c.SandboxEnabled = false
			if checkBash(t, c, command).Effect != Ask {
				t.Fatal("false read-only classification")
			}
			c.SetMode(ModePlan)
			if checkBash(t, c, command).Effect != Deny {
				t.Fatal("write allowed in plan")
			}
		})
	}
	t.Run("home", func(t *testing.T) {
		s := NewPathSandbox(t.TempDir(), false)
		s.AddRoot("~/allowed")
		for _, name := range []string{"~", "~/private.txt", "~/allowed-extra/file.txt"} {
			if d := s.Check(name); d == nil || d.Effect != Deny {
				t.Fatal(name, d)
			}
		}
		if s.Check("~/allowed/file.txt") != nil {
			t.Fatal("declared root rejected")
		}
	})
	t.Run("outside root", func(t *testing.T) {
		root, outside := t.TempDir(), t.TempDir()
		c := NewChecker(NewPathSandbox(root, false), NewRuleEngine(root), ModeDefault)
		args := map[string]any{"file_path": filepath.Join(outside, "MEMORY.md")}
		if !strings.Contains(c.Check(&tools.WriteFileTool{}, args).Reason, "outside allowed directories") {
			t.Fatal("not outside")
		}
		c.Sandbox.AddRoot(outside)
		if strings.Contains(c.Check(&tools.WriteFileTool{}, args).Reason, "outside allowed directories") {
			t.Fatal("root not added")
		}
	})
}
