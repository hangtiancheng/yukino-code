package project

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
)

const singleExtensionConfig = "extensions:\n  - name: demo\n    path: ext.mjs\n"

func extensionProject(t *testing.T, cfg, source string) string {
	t.Helper()
	cwd := canonical(t, t.TempDir())
	writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), cfg)
	writeFile(t, filepath.Join(cwd, ".yukino", "ext.mjs"), source)
	return cwd
}

func trustedExtensionProject(t *testing.T, cwd string) *ResolvedProjectContext {
	t.Helper()
	resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustOnce})
	if err != nil {
		t.Fatal(err)
	}
	if !resolved.Project.Trusted() {
		t.Fatal("expected trusted context")
	}
	return resolved.Project
}

func activatedRuntime(t *testing.T, c *ResolvedProjectContext) *extensionRuntime {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, state := range c.owners {
		if state.extension != nil {
			return state.extension
		}
	}
	t.Fatal("no extension runtime attached")
	return nil
}

func evalGuest(t *testing.T, vm *js_vm.VM, code string) js_vm.Value {
	t.Helper()
	v, err := vm.Eval(code, "<test>")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestExtensionActivationContextAndDisposer(t *testing.T) {
	isolateHome(t)
	source := `export async function activate(context) {
  globalThis.__seen = {
    keys: Object.keys(context).sort().join(","),
    register: typeof context.registerMcpServer,
    unregister: typeof context.unregisterMcpServer,
    frozen: Object.isFrozen(context),
  };
  globalThis.__disposed = false;
  await context.registerMcpServer({ name: "probe", command: "echo", args: ["hi"] });
  return async function () {
    globalThis.__disposed = true;
    await context.unregisterMcpServer("probe");
  };
}`
	cwd := extensionProject(t, singleExtensionConfig, source)
	c := trustedExtensionProject(t, cwd)
	registered := map[string]string{}
	var scope, owner string
	var disposerRan bool
	var rt *extensionRuntime
	hooks := ProjectResourceHooks{
		RegisterMcpServer: func(server config.MCPServerConfig, registration ProjectMcpRegistration) error {
			registered[server.Name] = registration.Source
			scope, owner = registration.Scope, registration.Owner
			return nil
		},
		UnregisterMcpServer: func(name, owner string) error {
			if rt != nil && !rt.closed {
				flag := rt.vm.GetProp(rt.vm.Global(), "__disposed")
				disposerRan = rt.vm.Bool(flag)
				rt.vm.Free(flag)
			}
			delete(registered, name)
			return nil
		},
	}
	if err := c.LoadExtensions(hooks); err != nil {
		t.Fatal(err)
	}
	rt = activatedRuntime(t, c)
	seen := evalGuest(t, rt.vm, "globalThis.__seen")
	keys := rt.vm.GetProp(seen, "keys")
	if got := rt.vm.String(keys); got != "registerMcpServer,unregisterMcpServer" {
		t.Fatalf("context keys = %q", got)
	}
	rt.vm.Free(keys)
	for _, field := range []string{"register", "unregister"} {
		v := rt.vm.GetProp(seen, field)
		if got := rt.vm.String(v); got != "function" {
			t.Fatalf("context.%s type = %q", field, got)
		}
		rt.vm.Free(v)
	}
	frozen := rt.vm.GetProp(seen, "frozen")
	if !rt.vm.Bool(frozen) {
		t.Fatal("context must be frozen")
	}
	rt.vm.Free(frozen)
	rt.vm.Free(seen)
	extPath := filepath.Join(cwd, ".yukino", "ext.mjs")
	if registered["probe"] != extPath || scope != "project" || !strings.HasPrefix(owner, "project:") {
		t.Fatalf("registration = %v scope=%q owner=%q", registered, scope, owner)
	}
	if err := c.LoadExtensions(hooks); err != nil {
		t.Fatal("second load must be a no-op")
	}
	if len(registered) != 1 {
		t.Fatalf("second load re-registered: %v", registered)
	}
	if err := c.Revoke(); err != nil {
		t.Fatal(err)
	}
	if !disposerRan {
		t.Fatal("disposer must run on revoke before cleanup unregisters")
	}
	if len(registered) != 0 || !rt.closed || c.Trusted() {
		t.Fatalf("revoke must dispose extensions: registered=%v closed=%v", registered, rt.closed)
	}
	record, err := ReadTrust(Digest(cwd))
	if err != nil || record != nil {
		t.Fatalf("grant survived revoke: %+v %v", record, err)
	}
}

func TestExtensionModuleForms(t *testing.T) {
	probe := `ctx.registerMcpServer({ name: "probe", command: "echo" });`
	forms := []struct {
		name   string
		source string
	}{
		{"named-function", `export function activate(ctx) { ` + probe + ` return () => {}; }`},
		{"named-const", `export const activate = (ctx) => { ` + probe + ` return () => {}; };`},
		{"export-list", `function activate(ctx) { ` + probe + ` return () => {}; }` + "\nexport { activate };"},
		{"export-alias", `function run(ctx) { ` + probe + ` return () => {}; }` + "\nexport { run as activate };"},
		{"default-object", `export default { activate(ctx) { ` + probe + ` return () => {}; } };`},
		{"default-function-object", `const api = { activate(ctx) { ` + probe + ` return () => {}; } };` + "\nexport default api;"},
		{"cjs-module-exports", `module.exports = { activate(ctx) { ` + probe + ` return () => {}; } };`},
		{"cjs-exports", `exports.activate = function (ctx) { ` + probe + ` return () => {}; };`},
		{"async-named", `export async function activate(ctx) { await ctx.registerMcpServer({ name: "probe", command: "echo" }); return async () => {}; }`},
		{"multi-declarator", `const helper = 1;` + "\n" + `export const activate = (ctx) => { ` + probe + ` return () => {}; }, other = helper;`},
		{"disposer-object", `export function activate(ctx) { ` + probe + ` return { dispose() { ctx.unregisterMcpServer("probe"); } }; }`},
		{"strings-and-comments", `// export default fake` + "\n" + `const text = "export function fake() {}";` + "\n" + `export function activate(ctx) { ` + probe + ` return () => {}; }`},
		{"default-arrow", `export default { activate: (ctx) => { ` + probe + ` return () => {}; } };`},
		{"default-function-expr", `export default { activate: function (ctx) { ` + probe + ` return () => {}; } };`},
		{"template-literal", "const text = `export default fake ${1 + 1}`;\n" + `export function activate(ctx) { ` + probe + ` return () => {}; }`},
		{"regex-literal", `const re = /export default fake/;` + "\n" + `export function activate(ctx) { ` + probe + ` return () => {}; }`},
		{"no-semicolon-asi", `export const activate = (ctx) => { ` + probe + ` return () => {}; }` + "\n" + `const trailing = 1;`},
	}
	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			isolateHome(t)
			cwd := extensionProject(t, singleExtensionConfig, form.source)
			c := trustedExtensionProject(t, cwd)
			hooks, registered := recordingHooks()
			if err := c.LoadExtensions(hooks); err != nil {
				t.Fatal(err)
			}
			if len(*registered) != 1 {
				t.Fatalf("activation did not register probe: %v", *registered)
			}
			if err := c.Dispose(); err != nil {
				t.Fatal(err)
			}
			if len(*registered) != 0 {
				t.Fatalf("dispose must unregister: %v", *registered)
			}
		})
	}
}

func TestExtensionActivationErrors(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   string
	}{
		{"throw-sync", `export function activate() { throw new Error("boom-marker"); }`, "boom-marker"},
		{"throw-async", `export async function activate() { throw new Error("async-boom"); }`, "async-boom"},
		{"no-activate", `export const value = 1;`, ActivateRequiredError},
		{"empty-module", `const hidden = 1;`, ActivateRequiredError},
		{"no-disposer", `export function activate() {}`, DisposeRequiredError},
		{"bad-disposer", `export function activate() { return 42; }`, DisposeRequiredError},
		{"static-import", `import { dep } from "./dep.js";` + "\n" + `export function activate() { return () => {}; }`, "single-file"},
		{"export-from", `export { activate } from "./dep.js";`, "single-file"},
		{"export-star", `export * from "./dep.js";`, "single-file"},
		{"destructuring-export", `export const { activate } = { activate() { return () => {}; } };`, "single-file"},
		{"top-level-throw", `throw new Error("module-boom");`, "module-boom"},
		{"syntax-error", `export function activate( {`, "failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateHome(t)
			cwd := extensionProject(t, singleExtensionConfig, tc.source)
			c := trustedExtensionProject(t, cwd)
			hooks, registered := recordingHooks()
			err := c.LoadExtensions(hooks)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			var cfgErr *config.ConfigError
			if !errors.As(err, &cfgErr) {
				t.Fatalf("expected ConfigError, got %T", err)
			}
			if !c.Trusted() {
				t.Fatal("activation failure must not revoke trust")
			}
			c.mu.Lock()
			owners := len(c.owners)
			c.mu.Unlock()
			if owners != 0 || len(*registered) != 0 {
				t.Fatalf("failed activation must clean up: owners=%d registered=%v", owners, *registered)
			}
		})
	}
}

func TestExtensionRegistrationGuards(t *testing.T) {
	t.Run("config-name-conflict", func(t *testing.T) {
		isolateHome(t)
		cfg := "mcp_servers:\n  - name: dup\n    command: echo\n" + singleExtensionConfig
		cwd := extensionProject(t, cfg, `export async function activate(ctx) { await ctx.registerMcpServer({ name: "dup", command: "echo" }); return () => {}; }`)
		c := trustedExtensionProject(t, cwd)
		hooks, _ := recordingHooks()
		err := c.LoadExtensions(hooks)
		if err == nil || !strings.Contains(err.Error(), ExtensionNameConflictError) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("cross-extension-conflict", func(t *testing.T) {
		isolateHome(t)
		cwd := canonical(t, t.TempDir())
		cfg := "extensions:\n  - name: first\n    path: ext.mjs\n  - name: second\n    path: ext2.mjs\n"
		writeFile(t, filepath.Join(cwd, ".yukino", "config.yaml"), cfg)
		register := `export async function activate(ctx) { await ctx.registerMcpServer({ name: "same", command: "echo" }); return () => {}; }`
		writeFile(t, filepath.Join(cwd, ".yukino", "ext.mjs"), register)
		writeFile(t, filepath.Join(cwd, ".yukino", "ext2.mjs"), register)
		c := trustedExtensionProject(t, cwd)
		hooks, registered := recordingHooks()
		err := c.LoadExtensions(hooks)
		if err == nil || !strings.Contains(err.Error(), ExtensionNameConflictError) {
			t.Fatalf("err = %v", err)
		}
		if len(*registered) != 0 {
			t.Fatalf("failed load must unregister the first extension too: %v", *registered)
		}
	})
	t.Run("disabled", func(t *testing.T) {
		isolateHome(t)
		cwd := extensionProject(t, singleExtensionConfig, `export async function activate(ctx) { await ctx.registerMcpServer({ name: "off", command: "echo", enabled: false }); return () => {}; }`)
		c := trustedExtensionProject(t, cwd)
		hooks, _ := recordingHooks()
		err := c.LoadExtensions(hooks)
		if err == nil || !strings.Contains(err.Error(), ExtensionDisabledError) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("ownership", func(t *testing.T) {
		isolateHome(t)
		cwd := extensionProject(t, singleExtensionConfig, `export async function activate(ctx) { await ctx.unregisterMcpServer("not-owned"); return () => {}; }`)
		c := trustedExtensionProject(t, cwd)
		hooks, _ := recordingHooks()
		err := c.LoadExtensions(hooks)
		if err == nil || !strings.Contains(err.Error(), ExtensionOwnershipError) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("invalid-server", func(t *testing.T) {
		isolateHome(t)
		cwd := extensionProject(t, singleExtensionConfig, `export async function activate(ctx) { await ctx.registerMcpServer({ name: "bad" }); return () => {}; }`)
		c := trustedExtensionProject(t, cwd)
		hooks, _ := recordingHooks()
		err := c.LoadExtensions(hooks)
		if err == nil || !strings.Contains(err.Error(), InvalidMcpError) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestExtensionInfiniteLoopBounded(t *testing.T) {
	isolateHome(t)
	previous := extensionTimeout
	extensionTimeout = 150 * time.Millisecond
	defer func() { extensionTimeout = previous }()
	cwd := extensionProject(t, singleExtensionConfig, `export function activate() { while (true) {} }`)
	c := trustedExtensionProject(t, cwd)
	hooks, _ := recordingHooks()
	err := c.LoadExtensions(hooks)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout", err)
	}
	if !c.Trusted() {
		t.Fatal("timeout must not revoke trust")
	}
}

func TestExtensionDisposerErrorSurfaces(t *testing.T) {
	isolateHome(t)
	cwd := extensionProject(t, singleExtensionConfig, `export function activate() { return () => { throw new Error("disposer-marker"); }; }`)
	c := trustedExtensionProject(t, cwd)
	hooks, _ := recordingHooks()
	if err := c.LoadExtensions(hooks); err != nil {
		t.Fatal(err)
	}
	rt := activatedRuntime(t, c)
	err := c.Revoke()
	if err == nil || !strings.Contains(err.Error(), "disposer-marker") || !strings.Contains(err.Error(), CleanupFailedError) {
		t.Fatalf("err = %v", err)
	}
	if !rt.closed {
		t.Fatal("VM must be closed even when the disposer throws")
	}
}

func TestExtensionObjectDisposerError(t *testing.T) {
	isolateHome(t)
	cwd := extensionProject(t, singleExtensionConfig, `export function activate() { return { dispose() { throw new Error("object-dispose-marker"); } }; }`)
	c := trustedExtensionProject(t, cwd)
	hooks, _ := recordingHooks()
	if err := c.LoadExtensions(hooks); err != nil {
		t.Fatal(err)
	}
	err := c.Dispose()
	if err == nil || !strings.Contains(err.Error(), "object-dispose-marker") {
		t.Fatalf("err = %v", err)
	}
}

func TestExtensionUntrustedAndDrift(t *testing.T) {
	t.Run("untrusted-noop", func(t *testing.T) {
		isolateHome(t)
		cwd := extensionProject(t, singleExtensionConfig, `export function activate(ctx) { ctx.registerMcpServer({ name: "probe", command: "echo" }); return () => {}; }`)
		resolved, err := ResolveProjectConfig(cwd, testGlobalConfig(), ResolveOptions{Trust: TrustDeny})
		if err != nil {
			t.Fatal(err)
		}
		hooks, registered := recordingHooks()
		if err := resolved.Project.LoadExtensions(hooks); err != nil {
			t.Fatal(err)
		}
		if len(*registered) != 0 {
			t.Fatalf("untrusted context activated extensions: %v", *registered)
		}
	})
	t.Run("drift-before-load", func(t *testing.T) {
		isolateHome(t)
		cwd := extensionProject(t, singleExtensionConfig, `export function activate() { return () => {}; }`)
		c := trustedExtensionProject(t, cwd)
		writeFile(t, filepath.Join(cwd, ".yukino", "ext.mjs"), `export function activate() { return () => {}; } // changed`)
		hooks, _ := recordingHooks()
		err := c.LoadExtensions(hooks)
		if err == nil || !strings.Contains(err.Error(), ChangedError) {
			t.Fatalf("err = %v", err)
		}
		if c.Trusted() {
			t.Fatal("drift must revoke trust")
		}
	})
	t.Run("drift-during-registration", func(t *testing.T) {
		isolateHome(t)
		cwd := extensionProject(t, singleExtensionConfig, `export async function activate(ctx) { await ctx.registerMcpServer({ name: "probe", command: "echo" }); return () => {}; }`)
		c := trustedExtensionProject(t, cwd)
		hooks := ProjectResourceHooks{
			RegisterMcpServer: func(server config.MCPServerConfig, registration ProjectMcpRegistration) error {
				writeFile(t, filepath.Join(cwd, ".yukino", "ext.mjs"), `export function activate() { return () => {}; } // drift`)
				return nil
			},
			UnregisterMcpServer: func(name, owner string) error { return nil },
		}
		err := c.LoadExtensions(hooks)
		if err == nil || !strings.Contains(err.Error(), ChangedError) {
			t.Fatalf("err = %v", err)
		}
		if c.Trusted() {
			t.Fatal("mid-activation drift must revoke trust")
		}
	})
}
