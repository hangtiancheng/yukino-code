package tools

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

var errToolDeclarations = errors.New("invalid tool declarations")

func declareTool(tool Tool, source func(Tool) string) (session.ToolDeclaration, error) {
	d := session.ToolDeclaration{Name: tool.Name(), SchemaFingerprint: session.Fingerprint(tool.Schema()), SourceFingerprint: source(tool)}
	if !d.Valid() {
		return session.ToolDeclaration{}, errToolDeclarations
	}
	return d, nil
}

func (r *Registry) SnapshotDeclarations(source func(Tool) string) ([]session.ToolDeclaration, error) {
	tools := r.ListTools()
	snapshots := make([]session.ToolDeclaration, 0, len(tools))
	for _, tool := range tools {
		if !CanExpose(tool, true) {
			continue
		}
		if len(snapshots) >= session.MaxToolDeclarations {
			return nil, errToolDeclarations
		}
		d, err := declareTool(tool, source)
		if err != nil {
			return nil, err
		}
		if r.Get(d.Name) == tool {
			snapshots = append(snapshots, d)
		}
	}
	slices.SortFunc(snapshots, func(a, b session.ToolDeclaration) int { return strings.Compare(a.Name, b.Name) })
	return snapshots, nil
}

func (r *Registry) RestoreDiscovered(saved []session.ToolDeclaration, source func(Tool) string) ([]string, error) {
	invalid := func() ([]string, error) {
		r.mu.Lock()
		clear(r.discoveredTools)
		r.mu.Unlock()
		return nil, errToolDeclarations
	}
	if len(saved) > session.MaxToolDeclarations {
		return invalid()
	}
	seen := make(map[string]bool, len(saved))
	for _, d := range saved {
		if seen[d.Name] || !d.Valid() {
			return invalid()
		}
		seen[d.Name] = true
	}
	return r.restoreTools(saved, seen, source, false, false), nil
}

// RestoreDeclarations limits the registry to matching live implementations.
// An explicit host tool selection takes precedence over the saved allowlist.
func (r *Registry) RestoreDeclarations(state *session.RuntimeState, source func(Tool) string, explicit bool) []string {
	var saved []session.ToolDeclaration
	names := map[string]bool{}
	if state != nil {
		if state.Valid() {
			saved = state.Tools
			for _, name := range state.Discovered {
				names[name] = true
			}
		}
	}
	return r.restoreTools(saved, names, source, true, state != nil && !explicit)
}

// RevalidateRestoredTools rebinds saved declarations after resource reload.
// New sessions and explicit host selections have no restored allowlist.
func (r *Registry) RevalidateRestoredTools(state *session.RuntimeState, source func(Tool) string) {
	r.mu.RLock()
	if r.restored == nil {
		r.mu.RUnlock()
		return
	}
	names := maps.Clone(r.discoveredTools)
	r.mu.RUnlock()
	var saved []session.ToolDeclaration
	if state != nil && state.Valid() {
		saved = state.Tools
	}
	r.restoreTools(saved, names, source, true, true)
}

func (r *Registry) restoreTools(saved []session.ToolDeclaration, discovered map[string]bool, source func(Tool) string, reset, restrict bool) []string {
	candidates := make(map[string]Tool, len(saved))
	for _, d := range saved {
		r.mu.RLock()
		var tool Tool
		if reset {
			tool = r.tools[d.Name]
		} else {
			tool = r.lookupLocked(d.Name)
		}
		r.mu.RUnlock()
		if tool == nil || !CanExpose(tool, true) {
			continue
		}
		current, err := declareTool(tool, source)
		if err != nil || current != d {
			continue
		}
		if discovered[d.Name] && !IsDeferred(tool) {
			if !reset {
				continue
			}
			delete(discovered, d.Name)
		}
		candidates[d.Name] = tool
	}
	// User callbacks run outside the lock. Recheck registration before publishing the complete set.
	r.mu.Lock()
	defer r.mu.Unlock()
	if reset {
		r.restored = nil
	}
	restored := make(map[string]bool, len(discovered))
	dropped := []string{}
	for _, d := range saved {
		if tool := candidates[d.Name]; tool == nil || r.lookupLocked(d.Name) != tool {
			delete(candidates, d.Name)
			dropped = append(dropped, d.Name)
		} else if discovered[d.Name] {
			restored[d.Name] = true
		}
	}
	if restrict {
		r.restored = candidates
	}
	r.discoveredTools = restored
	return dropped
}
