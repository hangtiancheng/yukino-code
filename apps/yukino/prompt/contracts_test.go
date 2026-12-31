package prompt

import (
	"strings"
	"testing"
)

func TestAvailableToolGuidance(t *testing.T) {
	if BuildToolGuidance(nil, false) != "" {
		t.Fatal("guidance without tools")
	}
	names := []string{"Bash", "ReadFile", "ReadFile", "TodoWrite", "Goal", "TeamCreate", "SendMessage", "Agent", "ToolSearch", "McpCall", "TaskOutput", "TaskStop", "WebFetch", "Workflow"}
	guidance := BuildToolGuidance(names, true)
	for _, rule := range []string{READFILE_OFFSETS_RULE, TODO_WRITE_RULE, GOAL_RULE, WORKFLOW_RULE, MCP_DISPATCH_RULE, "plan_approval_response"} {
		if !strings.Contains(guidance, rule) {
			t.Errorf("missing %q", rule)
		}
	}
	if strings.Contains(guidance, `"ReadFile","ReadFile"`) {
		t.Fatal("duplicate name")
	}
	if BuildDeferredToolGuidance([]string{"mcp__a"}, []string{"ToolSearch"}, true) != "" {
		t.Fatal("disclosed inaccessible MCP tool")
	}
	if !strings.Contains(BuildDeferredToolGuidance([]string{"mcp__a"}, names, true), DEFERRED_MCP_DISPATCH_RULE) {
		t.Fatal("missing dispatch rule")
	}
}
func TestSystemPromptAndPlan(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	env := DetectEnvironment(t.TempDir())
	env.Model = "test-model"
	text := BuildSystemPrompt(env)
	for _, value := range []string{env.WorkDir, env.OS, "/bin/sh", "test-model"} {
		if !strings.Contains(text, value) {
			t.Error(value)
		}
	}
	if got := NewBuilder().Add(Section{Content: " abc "}).Add(Section{Content: "abc"}).Build(); got != "abc" {
		t.Fatal(got)
	}
	for _, caps := range []PlanCapabilities{{ReadOnly: true}, {IsCoordinator: true}, {CanWriteFile: true, CanAskUser: true, CanExitPlanMode: true}, {IsTeammate: true, CanSendMessage: true, RequiresLeaderPlanApproval: true}} {
		if BuildPlanModeReminder("p.md", true, 1, caps) == "" {
			t.Fatal(caps)
		}
	}
	if !strings.Contains(BuildTeammatePrompt("one", "alice", "task"), "alice") {
		t.Fatal("missing teammate")
	}
}
