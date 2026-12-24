package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/commands"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/memory"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
	"github.com/hangtiancheng/yukino-code/apps/yukino/skills"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"github.com/hangtiancheng/yukino-code/apps/yukino/workflow"
)

// TrustAsker poses one single-select question and returns the chosen label.
type TrustAsker func(ctx context.Context, question tools.Question) (string, error)

type ProjectTrustOptions struct {
	Trust             project.TrustDecision
	AuthorizedProject *project.AuthorizedProject
	Ask               TrustAsker
	Overrides         *project.Overrides
	Disabled          bool
}

// TrustQuestion mirrors requestProjectTrust: cwd plus a kind-count summary of
// the execution manifest.
func TrustQuestion(request project.ProjectTrustRequest) tools.Question {
	counts := map[string]int{}
	var order []string
	for _, entry := range request.Manifest {
		kind := string(entry.Kind)
		if _, exists := counts[kind]; !exists {
			order = append(order, kind)
		}
		counts[kind]++
	}
	parts := make([]string, 0, len(order))
	for _, kind := range order {
		parts = append(parts, fmt.Sprintf("%s: %d", kind, counts[kind]))
	}
	lines := []string{"Trust project resources?", request.Cwd, strings.Join(parts, " · ")}
	var kept []string
	for _, line := range lines {
		if line != "" {
			kept = append(kept, line)
		}
	}
	return tools.Question{Text: strings.Join(kept, "\n"), Options: []tools.QuestionOption{
		{Label: "once", Description: "Use project resources for this run"},
		{Label: "persistent", Description: "Trust these resources until they change"},
		{Label: "deny", Description: "Skip project resources"},
	}}
}

func trustResolveOptions(ctx context.Context, opts ProjectTrustOptions) project.ResolveOptions {
	resolve := project.ResolveOptions{
		Trust:             opts.Trust,
		AuthorizedProject: opts.AuthorizedProject,
		Overrides:         opts.Overrides,
		Disabled:          opts.Disabled,
	}
	if opts.Ask != nil {
		resolve.OnTrustRequest = func(request project.ProjectTrustRequest) (project.TrustDecision, error) {
			answer, err := opts.Ask(ctx, TrustQuestion(request))
			if err != nil {
				return project.TrustDeny, err
			}
			switch answer {
			case "once":
				return project.TrustOnce, nil
			case "persistent":
				return project.TrustPersistent, nil
			default:
				return project.TrustDeny, nil
			}
		}
	}
	return resolve
}

// ResolveProjectResources discovers the project, runs the trust ask flow when
// needed and merges project settings only after approval.
func ResolveProjectResources(ctx context.Context, cwd string, global *config.AppConfig, opts ProjectTrustOptions) (*project.ResolvedProject, error) {
	return project.ResolveProjectConfig(cwd, global, trustResolveOptions(ctx, opts))
}

func ProjectInstructions(cwd string, trusted bool) string {
	if trusted {
		return memory.LoadInstructions(cwd)
	}
	return memory.LoadGlobalInstructions(cwd)
}

func InvocationTrust(approved bool) project.TrustDecision {
	if approved {
		return project.TrustOnce
	}
	return ""
}

// ReloadProjectResources re-resolves trust, carrying the previous invocation
// grant so a rebuild only re-asks when the execution declarations changed.
func ReloadProjectResources(ctx context.Context, previous *project.ResolvedProject, opts ProjectTrustOptions) (*project.ResolvedProject, error) {
	return previous.Project.Reload(trustResolveOptions(ctx, opts))
}

// LoadSkillCatalog loads project skills only while the project stays trusted
// and unchanged; otherwise only user-level skill directories are scanned.
func LoadSkillCatalog(resolved *project.ResolvedProject) (*skills.Catalog, error) {
	proj := resolved.Project
	cfg := proj.ConfigSnapshot()
	opts := skills.CatalogOptions{AdditionalPaths: cfg.Skills.Paths, Disabled: cfg.Skills.Disabled, ProjectPaths: []string{}, ProjectFileDigests: map[string]string{}}
	if proj.Trusted() {
		if err := proj.AssertCurrent(); err != nil {
			return nil, err
		}
		opts.ProjectPaths = append(opts.ProjectPaths, proj.GetResourcePaths(project.KindSkills)...)
		for _, entry := range proj.Manifest() {
			if entry.Kind == project.KindSkills {
				opts.ProjectFileDigests[entry.Path] = entry.Digest
			}
		}
	}
	catalog := skills.NewCatalog()
	catalog.Configure(proj.Cwd, opts)
	return catalog, nil
}

// LoadPromptCommands loads user prompts plus trusted project prompts.
func LoadPromptCommands(resolved *project.ResolvedProject) ([]*commands.Command, error) {
	return resolved.Project.LoadCommands()
}

// NamedWorkflowDir returns the project workflow directory only while trusted
// and unchanged; an empty string means named workflows stay disabled.
func NamedWorkflowDir(resolved *project.ResolvedProject) (string, error) {
	proj := resolved.Project
	if !proj.Trusted() {
		return "", nil
	}
	if err := proj.AssertCurrent(); err != nil {
		return "", err
	}
	return filepath.Join(proj.Cwd, workflow.WorkflowDirName), nil
}

func ListNamedWorkflows(resolved *project.ResolvedProject) ([]string, error) {
	dir, err := NamedWorkflowDir(resolved)
	if err != nil || dir == "" {
		return nil, err
	}
	return workflow.ListNamedWorkflows(dir), nil
}

func LoadNamedWorkflow(resolved *project.ResolvedProject, name string) (path, content string, ok bool, err error) {
	dir, err := NamedWorkflowDir(resolved)
	if err != nil || dir == "" {
		return "", "", false, err
	}
	path, content, ok = workflow.ResolveNamedWorkflow(dir, name)
	return path, content, ok, nil
}
