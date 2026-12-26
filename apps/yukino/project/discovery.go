package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/parallel"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type ManifestKind string

const (
	KindConfig    ManifestKind = "config"
	KindMcp       ManifestKind = "mcp"
	KindExtension ManifestKind = "extension"
	KindPrompts   ManifestKind = "prompts"
	KindSkills    ManifestKind = "skills"
	KindWorkflow  ManifestKind = "workflow"
)

type ManifestEntry struct {
	Kind   ManifestKind `json:"kind"`
	Path   string       `json:"path"`
	Digest string       `json:"digest"`
}

type ResourcePaths struct {
	Prompts  []string
	Skills   []string
	Workflow []string
}

func (r ResourcePaths) kind(kind ManifestKind) []string {
	switch kind {
	case KindPrompts:
		return r.Prompts
	case KindSkills:
		return r.Skills
	case KindWorkflow:
		return r.Workflow
	}
	return nil
}

type ExtensionRef struct {
	Name string
	Path string
}

type ProjectDiscovery struct {
	Cwd         string
	Identity    string
	Fingerprint string
	Manifest    []ManifestEntry
	ConfigPath  string
	Config      *ProjectConfig
	McpServers  []config.MCPServerConfig
	McpSources  map[string]string
	Resources   ResourcePaths
	Extensions  []ExtensionRef
}

func Digest(value string) string {
	return DigestBytes([]byte(value))
}

func DigestBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ProjectResourcePath resolves a project-relative path and rejects escapes and
// symlinked components inside the canonical project.
func ProjectResourcePath(cwd, base, path string) (string, error) {
	absolute := filepath.Clean(path)
	if !filepath.IsAbs(absolute) {
		absolute = filepath.Clean(filepath.Join(base, path))
	}
	rel, err := filepath.Rel(cwd, absolute)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) || filepath.Join(cwd, rel) != absolute {
		return "", configError(UnsafePathError)
	}
	current := cwd
	for _, segment := range strings.Split(rel, string(filepath.Separator)) {
		if segment == "" || segment == "." {
			continue
		}
		current = filepath.Join(current, segment)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", configError(UnsafePathError)
		}
	}
	return absolute, nil
}

func readResource(cwd, path string) ([]byte, error) {
	if _, err := ProjectResourcePath(cwd, cwd, path); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, configError(UnsafePathError)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, configError(BoundedFileError)
	}
	if !info.Mode().IsRegular() || info.Size() > MaxResourceBytes {
		return nil, configError(BoundedFileError)
	}
	var data bytes.Buffer
	data.Grow(int(info.Size()) + bytes.MinRead)
	if _, err := data.ReadFrom(io.LimitReader(file, MaxResourceBytes+1)); err != nil || data.Len() > MaxResourceBytes {
		return nil, configError(BoundedFileError)
	}
	return data.Bytes(), nil
}

func allRegular(entries []os.DirEntry) bool {
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			return false
		}
	}
	return true
}

func collectRegularFiles(cwd, dir string, entries []os.DirEntry, kind ManifestKind, manifest *[]ManifestEntry) error {
	type result struct {
		entry ManifestEntry
		err   error
	}
	// Keep errors and manifest entries in directory order regardless of worker completion.
	results := make([]result, len(entries))
	parallel.For(len(entries), func(i int) {
		path := filepath.Join(dir, entries[i].Name())
		data, err := readResource(cwd, path)
		results[i].err = err
		if data != nil {
			results[i].entry = ManifestEntry{Kind: kind, Path: path, Digest: DigestBytes(data)}
		}
	})
	for _, result := range results {
		if result.err != nil {
			return result.err
		}
		if result.entry.Path != "" {
			*manifest = append(*manifest, result.entry)
			if len(*manifest) > MaxResourceFiles {
				return configError(TooManyFilesError)
			}
		}
	}
	return nil
}

type skillScanState struct {
	linkRoots  *[]string
	linkedScan LinkedSkillScan
}

func collectFiles(cwd, path string, kind ManifestKind, manifest *[]ManifestEntry, skill *skillScanState, untrackedDepth int) error {
	if _, err := ProjectResourcePath(cwd, cwd, path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		if len(entries) > MaxResourceFiles {
			return configError(TooManyFilesError)
		}
		if len(entries) > 1 && allRegular(entries) {
			return collectRegularFiles(cwd, path, entries, kind, manifest)
		}
		childSkill := skill
		if skill != nil && skill.linkRoots != nil {
			childSkill = &skillScanState{}
		}
		for _, entry := range entries {
			child := filepath.Join(path, entry.Name())
			childInfo, err := os.Lstat(child)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if skill != nil && childInfo.Mode()&os.ModeSymlink != 0 {
				if skill.linkRoots == nil {
					continue
				}
				target, err := resolveSkillLink(cwd, child)
				if err != nil {
					return err
				}
				if target == "" {
					continue
				}
				*skill.linkRoots = append(*skill.linkRoots, target)
				scan := createLinkedSkillScan(cwd, target)
				if err := collectFiles(cwd, target, kind, manifest, &skillScanState{linkedScan: scan}, 0); err != nil {
					return err
				}
				continue
			}
			depth := 0
			if skill != nil && skill.linkedScan != nil && childInfo.IsDir() {
				next, ok := skill.linkedScan(path, child, untrackedDepth)
				if !ok {
					continue
				}
				depth = next
			}
			if err := collectFiles(cwd, child, kind, manifest, childSkill, depth); err != nil {
				return err
			}
		}
		return nil
	}
	data, err := readResource(cwd, path)
	if err != nil {
		return err
	}
	if data != nil {
		*manifest = append(*manifest, ManifestEntry{Kind: kind, Path: path, Digest: DigestBytes(data)})
		if len(*manifest) > MaxResourceFiles {
			return configError(TooManyFilesError)
		}
	}
	return nil
}

func DiscoverProject(cwd string, disabled bool) (*ProjectDiscovery, error) {
	absolute, err := filepath.Abs(cwd)
	if err != nil {
		return nil, err
	}
	canonicalCwd, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(canonicalCwd)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, configError(InvalidCwdError)
	}
	configPath := filepath.Join(canonicalCwd, DirName, ConfigFilename)
	if disabled {
		return &ProjectDiscovery{
			Cwd:         canonicalCwd,
			Identity:    Digest(canonicalCwd),
			Fingerprint: Digest("disabled"),
			Manifest:    []ManifestEntry{},
			ConfigPath:  configPath,
			Config:      &ProjectConfig{},
			McpSources:  map[string]string{},
			Resources:   ResourcePaths{Prompts: []string{}, Skills: []string{}, Workflow: []string{}},
		}, nil
	}
	base, err := ProjectResourcePath(canonicalCwd, canonicalCwd, DirName)
	if err != nil {
		return nil, err
	}
	manifest := []ManifestEntry{}
	var configData []byte
	globalPath, err := utils.CanonicalPath(config.GlobalConfigPath(), 0)
	if err != nil {
		return nil, err
	}
	projectPath, err := utils.CanonicalPath(configPath, 0)
	if err != nil {
		return nil, err
	}
	if projectPath != globalPath {
		if configData, err = readResource(canonicalCwd, configPath); err != nil {
			return nil, err
		}
	}
	project := &ProjectConfig{}
	if configData != nil {
		if project, err = ParseProjectConfig(configData, configPath); err != nil {
			return nil, err
		}
		manifest = append(manifest, ManifestEntry{Kind: KindConfig, Path: configPath, Digest: DigestBytes(configData)})
	}
	mcpPath := filepath.Join(canonicalCwd, config.ProjectMCPFilename)
	if err := validateMcpServers(project.McpServers); err != nil {
		return nil, err
	}
	mcpServers := append([]config.MCPServerConfig(nil), project.McpServers...)
	mcpSources := map[string]string{}
	for _, server := range mcpServers {
		mcpSources[server.Name] = configPath
	}
	mcpData, err := readResource(canonicalCwd, mcpPath)
	if err == nil && mcpData != nil {
		var servers []config.MCPServerConfig
		servers, err = parseMcpFile(mcpData, mcpPath, mcpSources)
		if len(servers) > 0 {
			mcpServers = append(mcpServers, servers...)
			manifest = append(manifest, ManifestEntry{Kind: KindMcp, Path: mcpPath, Digest: DigestBytes(mcpData)})
		}
	}
	if err != nil {
		projectLog.Warn(map[string]any{"path": mcpPath}, "Skipping unreadable or invalid .mcp.json.")
	}
	ancestors := utils.ProjectAncestorDirs(canonicalCwd)
	resources := ResourcePaths{
		Prompts:  []string{filepath.Join(base, PromptsDir)},
		Skills:   []string{},
		Workflow: []string{filepath.Join(base, WorkflowsDir)},
	}
	for _, kind := range []ManifestKind{KindPrompts, KindSkills, KindWorkflow} {
		var settings *config.ResourceSettings
		switch kind {
		case KindPrompts:
			settings = project.Prompts
		case KindSkills:
			settings = project.Skills
		case KindWorkflow:
			settings = project.Workflow
		}
		if kind != KindPrompts && settings != nil && len(settings.Paths) > 0 {
			return nil, configError(fmt.Sprintf("Project %s resources use their single canonical directory.", kind))
		}
		if kind == KindPrompts && settings != nil && settings.PathsSet {
			resources.Prompts = []string{}
			for _, path := range settings.Paths {
				resolved, err := ProjectResourcePath(canonicalCwd, base, path)
				if err != nil {
					return nil, err
				}
				resources.Prompts = append(resources.Prompts, resolved)
			}
		}
		if kind == KindSkills {
			for _, dir := range ancestors {
				path := filepath.Join(dir, SkillsDir)
				resources.Skills = append(resources.Skills, path)
				if err := collectFiles(ancestors[0], path, kind, &manifest, &skillScanState{linkRoots: &resources.Skills}, 0); err != nil {
					return nil, err
				}
			}
			continue
		}
		for _, path := range resources.kind(kind) {
			if err := collectFiles(canonicalCwd, path, kind, &manifest, nil, 0); err != nil {
				return nil, err
			}
		}
	}
	extensions := []ExtensionRef{}
	extensionNames := map[string]bool{}
	for _, extension := range project.Extensions {
		if extensionNames[extension.Name] {
			return nil, configError(DuplicateExtensionError)
		}
		extensionNames[extension.Name] = true
		if extension.Enabled != nil && !*extension.Enabled {
			continue
		}
		if extension.Path == "" {
			return nil, configError(ExtensionPathRequiredError)
		}
		path, err := ProjectResourcePath(canonicalCwd, base, extension.Path)
		if err != nil {
			return nil, err
		}
		data, err := readResource(canonicalCwd, path)
		if err != nil {
			return nil, err
		}
		if !esmExtensions[filepath.Ext(path)] || data == nil {
			return nil, configError(EsmRequiredError)
		}
		extensions = append(extensions, ExtensionRef{Name: extension.Name, Path: path})
		// Hash sibling dependencies too, not only the entrypoint.
		if err := collectFiles(canonicalCwd, filepath.Dir(path), KindExtension, &manifest, nil, 0); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(manifest, func(i, j int) bool {
		if manifest[i].Path != manifest[j].Path {
			return manifest[i].Path < manifest[j].Path
		}
		return manifest[i].Kind < manifest[j].Kind
	})
	fingerprint, err := executionFingerprint(mcpServers, project, manifest)
	if err != nil {
		return nil, err
	}
	return &ProjectDiscovery{
		Cwd:         canonicalCwd,
		Identity:    Digest(canonicalCwd),
		Fingerprint: fingerprint,
		Manifest:    manifest,
		ConfigPath:  configPath,
		Config:      project,
		McpServers:  mcpServers,
		McpSources:  mcpSources,
		Resources:   resources,
		Extensions:  extensions,
	}, nil
}

type executionMcpServer struct {
	Name         string                   `json:"name"`
	Enabled      *bool                    `json:"enabled,omitempty"`
	Command      string                   `json:"command,omitempty"`
	Args         []string                 `json:"args,omitempty"`
	URL          string                   `json:"url,omitempty"`
	Transport    string                   `json:"transport,omitempty"`
	Headers      map[string]string        `json:"headers,omitempty"`
	Env          map[string]string        `json:"env,omitempty"`
	Exposure     string                   `json:"exposure,omitempty"`
	ToolExposure []config.MCPExposureRule `json:"tool_exposure,omitempty"`
}

type executionProvider struct {
	Name            string  `json:"name"`
	Protocol        *string `json:"protocol,omitempty"`
	BaseURL         *string `json:"base_url,omitempty"`
	Model           *string `json:"model,omitempty"`
	Thinking        *string `json:"thinking,omitempty"`
	ContextWindow   *int    `json:"context_window,omitempty"`
	MaxOutputTokens *int    `json:"max_output_tokens,omitempty"`
}

type executionHookAction struct {
	Type    string `json:"type"`
	Command string `json:"command,omitempty"`
	URL     string `json:"url,omitempty"`
	Method  string `json:"method,omitempty"`
	Prompt  string `json:"prompt,omitempty"`
}

type executionHook struct {
	ID        string               `json:"id"`
	Event     string               `json:"event,omitempty"`
	Condition string               `json:"condition,omitempty"`
	Action    *executionHookAction `json:"action,omitempty"`
	Reject    *bool                `json:"reject,omitempty"`
	Once      *bool                `json:"once,omitempty"`
	Async     *bool                `json:"async,omitempty"`
	OnError   string               `json:"on_error,omitempty"`
	Enabled   *bool                `json:"enabled,omitempty"`
}

type executionExtension struct {
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
}

// executionPayload mirrors the TS execution object; field order is part of the
// fingerprint contract.
type executionPayload struct {
	McpServers         []executionMcpServer `json:"mcpServers"`
	Providers          *[]executionProvider `json:"providers,omitempty"`
	Model              *string              `json:"model,omitempty"`
	Endpoint           *string              `json:"endpoint,omitempty"`
	Hooks              []executionHook      `json:"hooks"`
	Extensions         []executionExtension `json:"extensions"`
	Env                map[string]string    `json:"env"`
	ShellPath          *string              `json:"shell_path,omitempty"`
	ShellCommandPrefix *string              `json:"shell_command_prefix,omitempty"`
	Files              []ManifestEntry      `json:"files"`
}

func executionJSON(mcpServers []config.MCPServerConfig, project *ProjectConfig, manifest []ManifestEntry) ([]byte, error) {
	payload := executionPayload{
		McpServers: make([]executionMcpServer, 0, len(mcpServers)),
		Hooks:      make([]executionHook, 0, len(project.Hooks)),
		Extensions: make([]executionExtension, 0, len(project.Extensions)),
		Env:        map[string]string{},
		Files:      make([]ManifestEntry, 0),
	}
	for _, server := range mcpServers {
		payload.McpServers = append(payload.McpServers, executionMcpServer{
			Name: server.Name, Enabled: server.Enabled, Command: server.Command, Args: server.Args,
			URL: server.URL, Transport: server.Transport, Headers: server.Headers, Env: server.Env,
			Exposure: server.Exposure, ToolExposure: server.ToolExposure,
		})
	}
	if project.ProvidersSet {
		providers := make([]executionProvider, 0, len(project.Providers))
		for _, selection := range project.Providers {
			providers = append(providers, executionProvider{
				Name: selection.Name, Protocol: selection.Protocol, BaseURL: selection.BaseURL,
				Model: selection.Model, Thinking: selection.Thinking,
				ContextWindow: selection.ContextWindow, MaxOutputTokens: selection.MaxOutputTokens,
			})
		}
		payload.Providers = &providers
	}
	payload.ShellPath = project.ShellPath
	payload.ShellCommandPrefix = project.ShellCommandPrefix
	payload.Model = project.Model
	payload.Endpoint = project.Endpoint
	for _, hook := range project.Hooks {
		entry := executionHook{
			ID: hook.ID, Event: hook.Event, Condition: hook.Condition,
			Reject: hook.Reject, Once: hook.Once, Async: hook.Async, OnError: hook.OnError, Enabled: hook.Enabled,
		}
		if hook.Action != nil {
			entry.Action = &executionHookAction{
				Type: hook.Action.Type, Command: hook.Action.Command, URL: hook.Action.URL,
				Method: hook.Action.Method, Prompt: hook.Action.Prompt,
			}
		}
		payload.Hooks = append(payload.Hooks, entry)
	}
	for _, extension := range project.Extensions {
		payload.Extensions = append(payload.Extensions, executionExtension{Name: extension.Name, Path: extension.Path, Enabled: extension.Enabled})
	}
	for key, value := range project.Env {
		payload.Env[key] = value
	}
	for _, entry := range manifest {
		if entry.Kind == KindExtension || entry.Kind == KindWorkflow || entry.Kind == KindSkills {
			payload.Files = append(payload.Files, entry)
		}
	}
	return json.Marshal(payload)
}

func executionFingerprint(mcpServers []config.MCPServerConfig, project *ProjectConfig, manifest []ManifestEntry) (string, error) {
	data, err := executionJSON(mcpServers, project, manifest)
	if err != nil {
		return "", err
	}
	return DigestBytes(data), nil
}
