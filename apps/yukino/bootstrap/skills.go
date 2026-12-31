package bootstrap

import (
	"context"
	"errors"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func RunSkillSubagent(ctx context.Context, prompt string, client llm.Client, registry *tools.Registry, provider *config.ProviderConfig, cwd string, checker *permissions.Checker) (string, error) {
	execution, _ := tools.RuntimeContext(ctx)
	if execution.Plan != nil {
		if scoped, ok := execution.Plan.Owner.(*permissions.Checker); ok {
			checker = scoped
		}
	}
	if checker == nil || client == nil {
		return "", errors.New("RunSubagent: agent is not ready")
	}
	definition := subagent.BuiltinSpecs["general-purpose"].Definition()
	return subagent.SpawnSubagent(ctx, definition, prompt, client, registry, provider, cwd, nil, nil, "", checker.ForCwd(cwd), subagent.SubagentRunOptions{})
}

type runtimeSkillHost struct {
	current func() (*agent.Agent, *config.ProviderConfig)
	conv    *conversation.Manager
}

func (h runtimeSkillHost) ActivateSkill(name, body string) {
	ag, _ := h.current()
	ag.ActivateSkill(name, body)
}

func (h runtimeSkillHost) SnapshotParentMessages(count int) string {
	return h.conv.SnapshotParentMessages(count)
}

func (h runtimeSkillHost) RunSubagent(ctx context.Context, prompt string) (string, error) {
	ag, p := h.current()
	return RunSkillSubagent(ctx, prompt, ag.Client, ag.Registry, p, ag.CurrentCwd(), ag.Checker)
}

func BindSkills(registry *tools.Registry, cwd string, conv *conversation.Manager, catalog *skills.Catalog, install bool, allowed func(string) bool, current func() (*agent.Agent, *config.ProviderConfig)) {
	if allowed("LoadSkill") {
		host := runtimeSkillHost{current, conv}
		registry.RegisterBorrowed(&skills.LoadSkillTool{Catalog: catalog, Host: host, ForkHost: host})
	}
	if install && allowed("InstallSkill") {
		registry.RegisterBorrowed(&skills.InstallSkillTool{Cwd: cwd, Catalog: catalog})
	} else {
		registry.Unregister("InstallSkill")
	}
}
