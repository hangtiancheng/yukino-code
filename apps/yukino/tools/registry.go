package tools

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
)

type Registry struct {
	parent          *Registry
	policy          ToolPolicy
	restored        map[string]Tool
	mu              sync.RWMutex
	tools           map[string]Tool
	order           []string
	owned           map[Tool]bool
	discoveredTools map[string]bool
	cleanup         []func() error
	disposed        bool
	disposal        chan struct{}
	disposalError   error
	loadingMode     McpLoadingMode
}

func NewRegistry() *Registry {
	return &Registry{tools: map[string]Tool{}, owned: map[Tool]bool{}, discoveredTools: map[string]bool{}, loadingMode: McpLoadingEager}
}

type ToolPolicy struct {
	Allow, Exclude map[string]bool
}

func (p ToolPolicy) Clone() ToolPolicy {
	return ToolPolicy{Allow: maps.Clone(p.Allow), Exclude: maps.Clone(p.Exclude)}
}

func (p ToolPolicy) Explicit() bool { return p.Allow != nil || p.Exclude != nil }

func (p ToolPolicy) Allows(name string) bool {
	return (p.Allow == nil || p.Allow[name]) && !p.Exclude[name]
}

func (r *Registry) SetPolicy(p ToolPolicy) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.policy = p.Clone()
}

func (r *Registry) MarkDiscovered(name string) {
	tool := r.Get(name)
	if tool == nil || !IsDeferred(tool) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lookupLocked(name) == tool && (r.loadingMode == McpLoadingNative || !strings.HasPrefix(name, MCPToolPrefix)) {
		r.discoveredTools[name] = true
	}
}
func (r *Registry) IsDiscovered(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.discoveredTools[name] && r.lookupLocked(name) != nil
}
func (r *Registry) Register(t Tool)         { r.register(t, true) }
func (r *Registry) RegisterBorrowed(t Tool) { r.register(t, false) }
func (r *Registry) register(t Tool, owned bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.disposed {
		panic("Cannot register tools on a disposed registry")
	}
	if previous, exists := r.tools[t.Name()]; !exists {
		r.order = append(r.order, t.Name())
	} else if previous != t {
		delete(r.discoveredTools, t.Name())
	}
	r.tools[t.Name()] = t
	if owned {
		r.owned[t] = true
	}
}
func (r *Registry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.tools, name)
	delete(r.discoveredTools, name)
	for i, key := range r.order {
		if key == name {
			r.order = append(r.order[:i], r.order[i+1:]...)
			break
		}
	}
}
func (r *Registry) lookupLocked(name string) Tool {
	if r.disposed || !r.policy.Allows(name) {
		return nil
	}
	t := r.tools[name]
	if r.restored != nil && r.restored[name] != t {
		return nil
	}
	if t != nil && r.parent != nil && !r.owned[t] && r.parent.Get(name) != t {
		return nil
	}
	return t
}
func (r *Registry) Get(name string) Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.lookupLocked(name)
}
func (r *Registry) Owns(tool Tool) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.owned[tool]
}
func (r *Registry) ListTools() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Tool, 0, len(r.order))
	for _, name := range r.order {
		if tool := r.lookupLocked(name); tool != nil {
			out = append(out, tool)
		}
	}
	return out
}
func (r *Registry) NewChild() *Registry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	child := NewRegistry()
	child.parent = r
	child.policy = r.policy
	child.loadingMode = r.loadingMode
	child.discoveredTools = maps.Clone(r.discoveredTools)
	return child
}
func (r *Registry) TakeOwnershipFrom(source *Registry) {
	r.mu.RLock()
	disposed := r.disposed
	r.mu.RUnlock()
	source.mu.RLock()
	sourceDisposed := source.disposed
	source.mu.RUnlock()
	if disposed || sourceDisposed {
		panic("Cannot transfer tools from or to a disposed registry")
	}
	for _, tool := range r.ListTools() {
		source.mu.Lock()
		if source.disposed {
			source.mu.Unlock()
			panic("Cannot transfer tools from or to a disposed registry")
		}
		owned := source.owned[tool]
		delete(source.owned, tool)
		source.mu.Unlock()
		r.mu.Lock()
		if r.disposed {
			r.mu.Unlock()
			panic("Cannot transfer tools from or to a disposed registry")
		}
		if owned {
			r.owned[tool] = true
		}
		r.mu.Unlock()
	}
}
func (r *Registry) AddCleanup(cleanup func() error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.disposed {
		panic("Cannot add cleanup to a disposed registry")
	}
	r.cleanup = append(r.cleanup, cleanup)
}
func (r *Registry) Dispose() error {
	r.mu.Lock()
	if r.disposal != nil {
		done := r.disposal
		r.mu.Unlock()
		<-done
		return r.disposalError
	}
	r.disposed = true
	r.disposal = make(chan struct{})
	done := r.disposal
	cleanup := append([]func() error(nil), r.cleanup...)
	for tool := range r.owned {
		if disposable, ok := tool.(interface{ Dispose() error }); ok {
			cleanup = append(cleanup, disposable.Dispose)
		}
	}
	r.mu.Unlock()
	var wg sync.WaitGroup
	errs := make(chan error, len(cleanup))
	for _, fn := range cleanup {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if failure := recover(); failure != nil {
					errs <- fmt.Errorf("%v", failure)
				}
			}()
			if err := fn(); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	var failures []error
	for err := range errs {
		failures = append(failures, err)
	}
	r.mu.Lock()
	clear(r.restored)
	clear(r.tools)
	clear(r.owned)
	clear(r.discoveredTools)
	r.order = nil
	r.cleanup = nil
	r.disposalError = errors.Join(failures...)
	close(done)
	r.mu.Unlock()
	return r.disposalError
}
func CanExpose(t Tool, codeMode bool) bool {
	if t == nil {
		return false
	}
	if scoped, ok := t.(interface{ MCPExposure() string }); ok {
		switch scoped.MCPExposure() {
		case "hidden":
			return false
		case "code-mode":
			return codeMode
		}
	}
	return true
}
func (r *Registry) CanInvokeDirect(t Tool) bool {
	if !CanExpose(t, false) {
		return false
	}
	if !IsDeferred(t) {
		return true
	}
	return r.IsDiscovered(t.Name()) && (!strings.HasPrefix(t.Name(), MCPToolPrefix) || r.LoadingMode() == McpLoadingNative)
}

func IsDeferred(t Tool) bool {
	if !CanExpose(t, false) {
		return false
	}
	if deferred, ok := t.(DeferrableTool); ok {
		return deferred.ShouldDefer()
	}
	return false
}
func isOpenAIProtocol(protocol string) bool {
	return protocol == "openai" || protocol == "openai-compat"
}
func SchemaName(schema map[string]any) string {
	if function, ok := schema["function"].(map[string]any); ok {
		name, _ := function["name"].(string)
		return name
	}
	name, _ := schema["name"].(string)
	return name
}
func providerSchema(base map[string]any, protocol string, deferred bool) map[string]any {
	strict, _ := base["strict"].(bool)
	switch protocol {
	case "openai":
		return map[string]any{"type": "function", "name": base["name"], "description": base["description"], "parameters": base["input_schema"], "strict": strict}
	case "openai-compat":
		return map[string]any{"type": "function", "function": map[string]any{"name": base["name"], "description": base["description"], "parameters": base["input_schema"], "strict": strict}}
	default:
		out := make(map[string]any, len(base)+2)
		for key, value := range base {
			out[key] = value
		}
		out["type"] = "custom"
		if deferred {
			out["defer_loading"] = true
		}
		return out
	}
}
func (r *Registry) DirectFilter(filter func(string) bool) func(string) bool {
	policy, ok := r.Get("CodeMode").(interface{ AllowsDirect(string) bool })
	if !ok {
		return filter
	}
	if filter == nil {
		return policy.AllowsDirect
	}
	return func(name string) bool { return policy.AllowsDirect(name) && filter(name) }
}

func (r *Registry) LoadingMode() McpLoadingMode {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.loadingMode
}
func (r *Registry) SetLoadingMode(mode McpLoadingMode) {
	r.mu.Lock()
	if r.loadingMode == McpLoadingNative && mode != McpLoadingNative {
		for name := range r.discoveredTools {
			if strings.HasPrefix(name, MCPToolPrefix) {
				delete(r.discoveredTools, name)
			}
		}
	}
	r.loadingMode = mode
	r.mu.Unlock()
}

type toolEntry struct {
	tool       Tool
	discovered bool
	deferred   bool
}

func (r *Registry) snapshot() ([]toolEntry, McpLoadingMode) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entries := make([]toolEntry, 0, len(r.order))
	for _, name := range r.order {
		if t := r.lookupLocked(name); t != nil {
			entries = append(entries, toolEntry{tool: t, discovered: r.discoveredTools[name]})
		}
	}
	return entries, r.loadingMode
}

func (r *Registry) visibleTools(protocol string, filter func(string) bool) []toolEntry {
	filter = r.DirectFilter(filter)
	entries, mode := r.snapshot()
	native := mode == McpLoadingNative && !isOpenAIProtocol(protocol)
	deferred := slices.ContainsFunc(entries, func(e toolEntry) bool { return IsDeferred(e.tool) })
	visible := entries[:0]
	for _, entry := range entries {
		name := entry.tool.Name()
		if !CanExpose(entry.tool, false) || filter != nil && !filter(name) || name == ToolSearchToolName && !deferred || name == McpCallToolName && (!deferred || mode == McpLoadingNative) {
			continue
		}
		entry.deferred = IsDeferred(entry.tool)
		if entry.deferred && !native && (!entry.discovered || strings.HasPrefix(name, MCPToolPrefix) && mode != McpLoadingNative) {
			continue
		}
		entry.deferred = entry.deferred && native
		visible = append(visible, entry)
	}
	return visible
}
func (r *Registry) GetAllSchemas(protocol string) []map[string]any {
	return r.FilteredSchemas(protocol, nil)
}
func (r *Registry) FilteredSchemas(protocol string, filter func(string) bool) []map[string]any {
	visible := r.visibleTools(protocol, filter)
	schemas := make([]map[string]any, len(visible))
	for i, entry := range visible {
		schemas[i] = providerSchema(entry.tool.Schema(), protocol, entry.deferred)
	}
	return schemas
}
func (r *Registry) ListVisibleToolNames(protocol string, filter func(string) bool) []string {
	visible := r.visibleTools(protocol, filter)
	names := make([]string, len(visible))
	for i, entry := range visible {
		names[i] = entry.tool.Name()
	}
	return names
}
func (r *Registry) GetDeferredTools() []Tool { return r.matchDeferred(0, nil) }
func (r *Registry) matchDeferred(limit int, match func(Tool) bool) []Tool {
	entries, _ := r.snapshot()
	var out []Tool
	for _, entry := range entries {
		if !entry.discovered && IsDeferred(entry.tool) && (match == nil || match(entry.tool)) {
			out = append(out, entry.tool)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}
func (r *Registry) GetDeferredToolNames() []string {
	var names []string
	for _, tool := range r.GetDeferredTools() {
		names = append(names, tool.Name())
	}
	sort.Strings(names)
	return names
}
func (r *Registry) SearchDeferred(query string, maxResults int) []Tool {
	query = strings.ToLower(query)
	return r.matchDeferred(min(50, max(1, maxResults)), func(t Tool) bool {
		return strings.Contains(strings.ToLower(t.Name()), query) || strings.Contains(strings.ToLower(t.Description()), query)
	})
}
func (r *Registry) FindDeferredByNames(names []string) []Tool {
	if len(names) == 0 {
		return nil
	}
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[strings.ToLower(name)] = true
	}
	return r.matchDeferred(50, func(tool Tool) bool { return wanted[strings.ToLower(tool.Name())] })
}
