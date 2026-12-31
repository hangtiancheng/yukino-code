package project

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
)

// extensionTimeout bounds one activate or dispose call so a misbehaving
// extension is interrupted instead of hanging the host.
var extensionTimeout = 30 * time.Second

const extensionJobBatches = 100

// Guest functions are invoked through eval drivers, never vm.Call: re-entering
// qjs_call from a host callback that was itself entered via qjs_call corrupts
// the wazero stack. Eval entry keeps host callbacks (ToGo, promise settlement)
// re-entrant-safe.
const extensionActivateDriver = `(async function () {
  var ns = globalThis.__yukinoModule;
  delete globalThis.__yukinoModule;
  var register = globalThis.__yukinoRegisterMcpServer;
  var unregister = globalThis.__yukinoUnregisterMcpServer;
  delete globalThis.__yukinoRegisterMcpServer;
  delete globalThis.__yukinoUnregisterMcpServer;
  var activate = ns && typeof ns.activate === "function" ? ns.activate
    : ns && ns.default && typeof ns.default.activate === "function" ? ns.default.activate
    : null;
  if (!activate) throw new Error("` + ActivateRequiredError + `");
  var context = Object.freeze({ registerMcpServer: register, unregisterMcpServer: unregister });
  var result = await activate(context);
  if (typeof result === "function") return result;
  if (result && typeof result.dispose === "function") return function () { return result.dispose(); };
  throw new Error("` + DisposeRequiredError + `");
})()`

const extensionDisposeDriver = `(async function () {
  var disposer = globalThis.__yukinoDisposer;
  delete globalThis.__yukinoDisposer;
  return await disposer();
})()`

type extensionRuntime struct {
	vm       *js_vm.VM
	disposer js_vm.Value
	closed   bool
}

func (rt *extensionRuntime) close() {
	if rt == nil || rt.closed {
		return
	}
	rt.closed = true
	if rt.disposer != 0 {
		rt.vm.Free(rt.disposer)
		rt.disposer = 0
	}
	rt.vm.Close()
}

func (rt *extensionRuntime) dispose() (err error) {
	if rt == nil || rt.closed {
		return nil
	}
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("extension dispose: %v", p)
		}
		rt.close()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), extensionTimeout)
	defer cancel()
	stop := js_vm.InterruptOnCancel(ctx, rt.vm)
	defer stop()
	if rt.disposer == 0 {
		return nil
	}
	rt.vm.SetProp(rt.vm.Global(), "__yukinoDisposer", rt.disposer)
	result, err := rt.vm.Eval(extensionDisposeDriver, "<yukino-dispose>")
	if err != nil {
		return settleError(ctx, err)
	}
	result, err = rt.settle(ctx, result)
	if err != nil {
		return settleError(ctx, err)
	}
	if result != 0 {
		rt.vm.Free(result)
	}
	return nil
}

// settle pumps microtasks until the guest promise settles, mirroring await.
func (rt *extensionRuntime) settle(ctx context.Context, v js_vm.Value) (js_vm.Value, error) {
	if !rt.vm.IsPromise(v) {
		return v, nil
	}
	for batch := 0; batch < extensionJobBatches; batch++ {
		if err := ctx.Err(); err != nil {
			rt.vm.Free(v)
			return 0, err
		}
		if err := rt.vm.DrainJobs(js_vm.JobsPerBatch); err != nil {
			rt.vm.Free(v)
			return 0, err
		}
		switch rt.vm.PromiseState(v) {
		case 1:
			result := rt.vm.PromiseResult(v)
			rt.vm.Free(v)
			return result, nil
		case 2:
			reason := rt.vm.PromiseResult(v)
			message := rt.vm.String(reason)
			rt.vm.Free(reason)
			rt.vm.Free(v)
			return 0, errors.New(message)
		}
	}
	rt.vm.Free(v)
	return 0, errors.New("extension returned an unresolved promise")
}

func settleError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("extension timed out: %w", ctx.Err())
	}
	return err
}

func activationError(ctx context.Context, ref ExtensionRef, err error) error {
	if ctx.Err() != nil {
		return configError(fmt.Sprintf("Project extension %q timed out: %v", ref.Name, ctx.Err()))
	}
	var cfgErr *config.ConfigError
	if errors.As(err, &cfgErr) {
		return cfgErr
	}
	return configError(fmt.Sprintf("Project extension %q failed: %v", ref.Name, err))
}

func (c *ResolvedProjectContext) activateExtension(owner string, ref ExtensionRef) (rt *extensionRuntime, err error) {
	data, err := readResource(c.Cwd, ref.Path)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, configError(EsmRequiredError)
	}
	script, err := transformExtensionModule(string(data), ref.Path)
	if err != nil {
		return nil, configError(fmt.Sprintf("Project extension %q: %v", ref.Name, err))
	}
	vm, err := js_vm.New()
	if err != nil {
		return nil, configError(fmt.Sprintf("Project extension %q: %v", ref.Name, err))
	}
	rt = &extensionRuntime{vm: vm}
	defer func() {
		if p := recover(); p != nil {
			err = configError(fmt.Sprintf("Project extension %q: %v", ref.Name, p))
		}
		if err != nil {
			rt.close()
			rt = nil
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), extensionTimeout)
	defer cancel()
	stop := js_vm.InterruptOnCancel(ctx, vm)
	defer stop()

	ns, err := vm.Eval(script, ref.Path)
	if err != nil {
		return nil, activationError(ctx, ref, err)
	}
	vm.SetProp(vm.Global(), "__yukinoModule", ns)
	vm.Free(ns)
	if err := c.bindExtensionHostFunctions(vm, owner, ref.Path); err != nil {
		return nil, err
	}
	result, err := vm.Eval(extensionActivateDriver, ref.Path)
	if err != nil {
		return nil, activationError(ctx, ref, err)
	}
	disposer, err := rt.settle(ctx, result)
	if err != nil {
		return nil, activationError(ctx, ref, err)
	}
	rt.disposer = disposer
	return rt, nil
}

// bindExtensionHostFunctions mirrors the TS ProjectExtensionContext: only
// registerMcpServer/unregisterMcpServer, surfaced as async host callbacks. The
// activate driver moves them onto a frozen context object.
func (c *ResolvedProjectContext) bindExtensionHostFunctions(vm *js_vm.VM, owner, source string) error {
	c.mu.Lock()
	state := c.owners[owner]
	c.mu.Unlock()
	if state == nil {
		return configError(NotTrustedError)
	}
	vm.SetHostFunction("__yukinoRegisterMcpServer", func(this js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		var err error
		if len(args) == 0 {
			err = configError(InvalidMcpError)
		} else {
			err = c.registerExtensionServer(vm, state, owner, source, args[0])
		}
		return settledPromise(vm, err)
	})
	vm.SetHostFunction("__yukinoUnregisterMcpServer", func(this js_vm.Value, args []js_vm.Value) (js_vm.Value, error) {
		var err error
		if len(args) == 0 {
			err = configError(ExtensionOwnershipError)
		} else {
			err = c.unregisterExtensionServer(vm, state, owner, args[0])
		}
		return settledPromise(vm, err)
	})
	return nil
}

func (c *ResolvedProjectContext) registerExtensionServer(vm *js_vm.VM, state *ownerState, owner, source string, arg js_vm.Value) error {
	if c.ownerClosing(state) {
		return configError(NotTrustedError)
	}
	if err := c.AssertCurrent(); err != nil {
		return err
	}
	if c.ownerClosing(state) {
		return configError(NotTrustedError)
	}
	raw, err := vm.ToGo(arg)
	if err != nil {
		return configError(InvalidMcpError)
	}
	record, ok := raw.(map[string]any)
	if !ok {
		return configError(InvalidMcpError)
	}
	server, err := projectMcpServerFromRecord(record)
	if err != nil {
		return configError(fmt.Sprintf("%s %v", InvalidMcpError, err))
	}
	if c.mcpNameTaken(state, server.Name) {
		return configError(ExtensionNameConflictError)
	}
	prepared, err := PrepareProjectMcpServer(server, c.discovery.Config.Env)
	if err != nil {
		return err
	}
	if prepared.Enabled != nil && !*prepared.Enabled {
		return configError(ExtensionDisabledError)
	}
	c.mu.Lock()
	state.names[prepared.Name] = true
	c.mu.Unlock()
	if err := state.hooks.RegisterMcpServer(prepared, ProjectMcpRegistration{Owner: owner, Source: source, Scope: "project"}); err != nil {
		_ = state.hooks.UnregisterMcpServer(prepared.Name, owner)
		c.mu.Lock()
		delete(state.names, prepared.Name)
		c.mu.Unlock()
		return err
	}
	if !c.Trusted() || c.ownerClosing(state) {
		_ = state.hooks.UnregisterMcpServer(prepared.Name, owner)
		c.mu.Lock()
		delete(state.names, prepared.Name)
		c.mu.Unlock()
		return configError(NotTrustedError)
	}
	return nil
}

func (c *ResolvedProjectContext) unregisterExtensionServer(vm *js_vm.VM, state *ownerState, owner string, arg js_vm.Value) error {
	name := vm.String(arg)
	c.mu.Lock()
	owned := state.names[name]
	c.mu.Unlock()
	if !owned {
		return configError(ExtensionOwnershipError)
	}
	if err := state.hooks.UnregisterMcpServer(name, owner); err != nil {
		return err
	}
	c.mu.Lock()
	delete(state.names, name)
	c.mu.Unlock()
	return nil
}

func (c *ResolvedProjectContext) ownerClosing(state *ownerState) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return state.closing
}

func (c *ResolvedProjectContext) mcpNameTaken(state *ownerState, name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if state.names[name] {
		return true
	}
	for _, existing := range c.config.MCPServers {
		if existing.Name == name {
			return true
		}
	}
	for _, other := range c.owners {
		if other.names[name] {
			return true
		}
	}
	return false
}

// settledPromise exposes the synchronous host result as a Promise, matching the
// async TS context surface.
func settledPromise(vm *js_vm.VM, err error) (js_vm.Value, error) {
	promise, resolve, reject := vm.NewPromise()
	if err != nil {
		e := vm.NewError(err.Error())
		_, callErr := vm.Call(reject, vm.Undefined(), e)
		vm.Free(e)
		vm.Free(resolve)
		vm.Free(reject)
		if callErr != nil {
			vm.Free(promise)
			return 0, callErr
		}
		return promise, nil
	}
	_, callErr := vm.Call(resolve, vm.Undefined(), vm.Undefined())
	vm.Free(resolve)
	vm.Free(reject)
	if callErr != nil {
		vm.Free(promise)
		return 0, callErr
	}
	return promise, nil
}

func (c *ResolvedProjectContext) cleanupOwner(owner string) error {
	c.mu.Lock()
	state := c.owners[owner]
	c.mu.Unlock()
	if state == nil {
		return nil
	}
	return c.cleanupState(owner, state)
}

// cleanupState runs the extension disposer, unregisters the owner's MCP names
// and tears down its VM. The closing flag makes concurrent cleanup idempotent.
func (c *ResolvedProjectContext) cleanupState(owner string, state *ownerState) error {
	c.mu.Lock()
	if state.closing {
		c.mu.Unlock()
		return nil
	}
	state.closing = true
	rt := state.extension
	state.extension = nil
	c.mu.Unlock()
	var errs []error
	if rt != nil {
		if err := rt.dispose(); err != nil {
			errs = append(errs, err)
		}
	}
	c.mu.Lock()
	names := make([]string, 0, len(state.names))
	for name := range state.names {
		names = append(names, name)
	}
	c.mu.Unlock()
	for _, name := range names {
		if err := state.hooks.UnregisterMcpServer(name, owner); err != nil {
			errs = append(errs, err)
		}
		c.mu.Lock()
		delete(state.names, name)
		c.mu.Unlock()
	}
	c.mu.Lock()
	delete(c.owners, owner)
	c.mu.Unlock()
	if len(errs) > 0 {
		return fmt.Errorf("%s: %w", CleanupFailedError, errors.Join(errs...))
	}
	return nil
}
