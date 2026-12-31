package project

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/tests/interop"
)

func TestProjectFingerprintContracts(t *testing.T) {
	interop.Require(t)
	isolateHome(t)
	var dirs []string
	var fingerprints []string
	for _, settings := range []string{
		"{}",
		"providers: []",
		"providers: [{name: main, sampling_params: {'10': 'ten', '2': 'two', '雪': '😺', '😺': true, '\ue000': 0.125}}]",
		"env: {MESSAGE: \"a\\u2028b\\u2029c\"}",
		"mcp_servers: [{name: demo, enabled: false, tool_exposure: []}]",
		"hooks: [{id: lint, enabled: false}]",
		"extensions: [{name: lint, enabled: false}]",
		"env: {Z: 'x & y', A: '<test>'}",
		"mcp_servers: [{name: demo, command: test, args: [], env: {B: b, A: a}}]",
		"mcp_servers: [{name: demo, url: 'https://example.org', headers: {Z: z, A: a}}]",
		"hooks: [{id: check, event: pre_send, action: {type: command, command: 'a && b'}}]",
		"providers: [{name: main, sampling_params: {}, sampling_params_by_thinking_level: {}}]",
		"providers: [{name: main, protocol: openai, model: gpt, thinking: high, sampling_params: {top_p: 0.8, temperature: 0.5, stop: [a, b]}, sampling_params_by_thinking_level: {low: {k: 4}, high: {b: true, a: null}}, context_window: 2048}]",
	} {
		cwd := canonical(t, t.TempDir())
		writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), settings)
		for _, file := range []string{"a.js", "Z.js", "雪.js", "😺.js", "\ue000.js"} {
			writeFile(t, filepath.Join(cwd, ".yukino", "workflows", file), "export default {}")
		}
		found, err := DiscoverProject(cwd, false)
		if err != nil {
			t.Fatal(settings, err)
		}
		fingerprints = append(fingerprints, found.Fingerprint)
		dirs = append(dirs, cwd)
	}
	var expected []string
	interop.Run(t, "../tests/check-project.ts", &expected, dirs...)
	if len(expected) != len(fingerprints) {
		t.Fatalf("got %d fingerprints, want %d", len(expected), len(fingerprints))
	}
	for i, fingerprint := range fingerprints {
		if expected[i] != fingerprint {
			t.Errorf("project %d: got %s, want %s", i, fingerprint, expected[i])
		}
	}
}

func TestSamplingChangesRequireNewTrust(t *testing.T) {
	isolateHome(t)
	cwd := canonical(t, t.TempDir())
	path := filepath.Join(cwd, ".yukino", "config.yaml")
	var previous string
	for _, selection := range []string{"sampling_params: {top_p: 0.8}", "sampling_params: {top_p: 0.9}", "sampling_params_by_thinking_level: {low: {top_p: 0.9}}", "sampling_params_by_thinking_level: {low: {top_p: 0.8}}"} {
		writeFile(t, path, "providers: [{name: main, "+selection+"}]")
		discovery, err := DiscoverProject(cwd, false)
		if err != nil || discovery.Fingerprint == previous {
			t.Fatal(selection, err)
		}
		previous = discovery.Fingerprint
	}
}

func TestProjectConfigContracts(t *testing.T) {
	var cases []struct {
		Input json.RawMessage
		Valid bool
	}
	interop.Run(t, "../tests/check-config.ts", &cases, "--project")
	for _, c := range cases {
		_, err := ParseProjectConfig(c.Input, "config.yaml")
		if (err == nil) != c.Valid {
			t.Errorf("%s: expected valid=%t, got %v", c.Input, c.Valid, err)
		}
	}
	t.Logf("%d project configuration cases", len(cases))
}
