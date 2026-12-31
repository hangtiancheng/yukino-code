package tools

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

func TestRegistryUnregister(t *testing.T) {
	r := NewRegistry()
	const name = "deferred"
	tool := &mockDeferredTool{name: name}
	r.Register(tool)
	r.MarkDiscovered(name)
	r.Unregister("unknown")
	if r.Get(name) != tool || !r.IsDiscovered(name) {
		t.Fatal("unrelated discovery removed")
	}
	r.Unregister(name)
	if r.Get(name) != nil || r.IsDiscovered(name) || len(r.ListTools()) != 0 {
		t.Fatal("tool retained")
	}
	r.Register(tool)
	if !slices.Equal(r.GetDeferredToolNames(), []string{name}) {
		t.Fatal("re-registration retained discovery")
	}
}

func TestDeclarationSnapshots(t *testing.T) {
	r := NewRegistry()
	source := func(Tool) string { return strings.Repeat("a", 64) }
	for _, name := range []string{"valid", "removed", "schema", "source", "direct"} {
		r.Register(&mockDeferredTool{name: name, desc: "original"})
	}
	saved, err := r.SnapshotDeclarations(source)
	if err != nil || len(saved) != 5 || saved[0].Name != "direct" {
		t.Fatal(saved, err)
	}
	raw, err := json.Marshal(saved)
	if err != nil || strings.Contains(string(raw), "original") {
		t.Fatal(string(raw), err)
	}
	again, err := r.SnapshotDeclarations(source)
	if err != nil || !slices.Equal(saved, again) {
		t.Fatal(again, err)
	}
	r.Unregister("removed")
	r.Register(&mockDeferredTool{name: "schema", desc: "changed"})
	r.Register(&mockNormalTool{name: "direct"})
	r.Register(&mockDeferredTool{name: "outside"})
	r.MarkDiscovered("outside")
	dropped, err := r.RestoreDiscovered(saved, func(tool Tool) string {
		if tool.Name() == "source" {
			return strings.Repeat("d", 64)
		}
		return source(tool)
	})
	if err != nil || !slices.Equal(dropped, []string{"direct", "removed", "schema", "source"}) || !r.IsDiscovered("valid") || r.IsDiscovered("outside") {
		t.Fatal(dropped, err)
	}
}

func TestDiscoveryRevocation(t *testing.T) {
	root := NewRegistry()
	tool := &mockDeferredTool{name: "delegated"}
	root.Register(tool)
	child := root.NewChild()
	child.RegisterBorrowed(tool)
	source := func(Tool) string { return strings.Repeat("a", 64) }
	saved, err := root.SnapshotDeclarations(source)
	if err != nil {
		t.Fatal(err)
	}
	if dropped, err := child.RestoreDiscovered(saved, source); err != nil || len(dropped) != 0 || !child.IsDiscovered(tool.name) {
		t.Fatal(dropped, err)
	}
	dropped, err := child.RestoreDiscovered(saved, func(t Tool) string { root.Unregister(t.Name()); return source(t) })
	if err != nil || !slices.Equal(dropped, []string{tool.name}) || child.IsDiscovered(tool.name) {
		t.Fatal(dropped, err)
	}
	if current, err := child.SnapshotDeclarations(source); err != nil || len(current) != 0 {
		t.Fatal(current, err)
	}
}

func TestMalformedDeclarationsClearDiscovery(t *testing.T) {
	r := NewRegistry()
	tool := &mockDeferredTool{name: "deferred"}
	r.Register(tool)
	source := func(Tool) string { return strings.Repeat("a", 64) }
	badSource := func(Tool) string { return "Bearer secret" }
	saved, err := r.SnapshotDeclarations(source)
	if err != nil {
		t.Fatal(err)
	}
	bad := saved[0]
	bad.SourceFingerprint = "https://host?token=secret"
	for _, input := range [][]session.ToolDeclaration{{saved[0], saved[0]}, {bad}} {
		r.MarkDiscovered(tool.name)
		if _, err := r.RestoreDiscovered(input, source); err == nil || r.IsDiscovered(tool.name) {
			t.Fatal("accepted invalid declarations")
		}
	}
	if _, err := r.SnapshotDeclarations(badSource); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
	if dropped, err := r.RestoreDiscovered(saved, badSource); err != nil || !slices.Equal(dropped, []string{tool.name}) {
		t.Fatal(dropped, err)
	}
	r.MarkDiscovered(tool.name)
	if _, err := r.RestoreDiscovered(nil, source); err != nil || r.IsDiscovered(tool.name) {
		t.Fatal(err)
	}
}

func TestRestoreDeclarationsUsesLiveToolsAndHostPolicy(t *testing.T) {
	r := NewRegistry()
	r.Register(&mockDeferredTool{name: "matching"})
	r.Register(&mockDeferredTool{name: "changed"})
	source := func(Tool) string { return strings.Repeat("a", 64) }
	saved, err := r.SnapshotDeclarations(source)
	if err != nil {
		t.Fatal(err)
	}
	state := &session.RuntimeState{Provider: session.ProviderTarget{Name: "p", Model: "m", Protocol: "anthropic", EndpointFingerprint: strings.Repeat("f", 64)}, Thinking: "off", Tools: saved, Discovered: []string{"matching", "changed"}}
	r.Register(&mockDeferredTool{name: "changed", desc: "new"})
	r.Register(&mockDeferredTool{name: "new"})
	if dropped := r.RestoreDeclarations(state, source, false); !slices.Equal(dropped, []string{"changed"}) {
		t.Fatal(dropped)
	}
	if r.Get("changed") != nil || r.Get("new") != nil || !r.IsDiscovered("matching") || r.IsDiscovered("changed") {
		t.Fatal(r.ListTools())
	}
	r.RestoreDeclarations(state, source, true)
	if len(r.ListTools()) != 3 || !r.IsDiscovered("matching") || r.IsDiscovered("changed") {
		t.Fatal(r.ListTools())
	}
	r.RestoreDeclarations(nil, source, false)
	if len(r.ListTools()) != 3 || r.IsDiscovered("matching") {
		t.Fatal(r.ListTools())
	}
}

func TestToolPolicyAppliesToLateAndBorrowedRegistrations(t *testing.T) {
	root := NewRegistry()
	policy := ToolPolicy{Allow: map[string]bool{"a": true, "b": true}, Exclude: map[string]bool{"b": true}}
	root.SetPolicy(policy)
	delete(policy.Allow, "a")
	delete(policy.Exclude, "b")
	policy.Allow["c"] = true
	child := root.NewChild()
	for _, name := range []string{"a", "b", "c"} {
		tool := &mockDeferredTool{name: name}
		root.Register(tool)
		child.RegisterBorrowed(tool)
		for _, registry := range []*Registry{root, child} {
			if (registry.Get(name) != nil) != (name == "a") {
				t.Fatal(name, registry.ListTools())
			}
		}
	}
	root.SetPolicy(ToolPolicy{Allow: map[string]bool{}})
	if child.Get("a") != nil {
		t.Fatal("parent revocation did not reach child")
	}
}
