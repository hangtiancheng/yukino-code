import { setImmediate as yieldTurn } from "node:timers/promises";
import { parentPort, workerData } from "node:worker_threads";

import { Intrinsics, JSException, QuickJS } from "quickjs-wasi";
import type { Deferred, HostFunction, JSValueHandle } from "quickjs-wasi";
import { stringify } from "safe-stable-stringify";

import type {
  CodeModeCall,
  CodeModeVmResult,
  CodeModeWorkerData,
  CodeModeWorkerDelivery,
} from "./types.js";

type OutputBlock =
  | { type: "text"; text: string }
  | {
      type: "image";
      source: { type: "base64"; data: string; media_type: string };
    };
type Completion = { ok: true; value?: unknown } | { ok: false; error: string };
type WorkerMessage =
  | ({ type: "call" | "workflow_call" } & CodeModeCall)
  | { type: "output"; block: OutputBlock }
  | { type: "idle"; seq: number; issued: number }
  | ({
      type: "result";
      during: CodeModeVmResult["during"];
      store?: Record<string, unknown>;
    } & Completion);

if (!parentPort) {
  throw new Error("CodeMode requires a worker thread");
}

const port = parentPort;
// eslint-disable-next-line @typescript-eslint/no-unsafe-assignment
const {
  start,
  wasm,
  prelude,
  script,
  limits,
  control: controlBuffer,
}: CodeModeWorkerData = workerData;
const control = new Int32Array(controlBuffer);
const pending = new Map<number, Deferred>();
const deliveries: CodeModeWorkerDelivery[] = [];
const transientHandles: JSValueHandle[] = [];
const store = new Map(
  Object.entries(start.store).map(([key, value]) => [
    key,
    JSON.stringify(value),
  ]),
);
// Count each entry with a trailing comma and one shared brace.
let storeChars = store.size ? JSON.stringify(start.store).length : 1;
const toolNames = new Set(start.tools.map((tool) => tool.name));
let vm: QuickJS | undefined;
let controls: JSValueHandle | undefined;
let advanceClock: JSValueHandle | undefined;
let serialize: JSValueHandle | undefined;
let task: JSValueHandle | undefined;
let seq = 0;
let issued = 0;
let outputChars = 0;
let callChars = 0;
let outputItems = 0;
let fatal: string | undefined;
let exited = false;
let finished = false;
let ready = false;
let pumping = false;

function interrupted() {
  return (
    Atomics.load(control, 0) !== 0 ||
    Date.now() >= start.deadline ||
    fatal !== undefined ||
    exited
  );
}
function check() {
  discardTransients();
  if (Atomics.load(control, 0) !== 0) {
    throw new Error("CodeMode cancelled");
  }
  if (Date.now() >= start.deadline) {
    throw new Error("CodeMode deadline exceeded");
  }
  if (fatal !== undefined) {
    throw new Error(fatal);
  }
  if (exited) {
    throw new Error("CodeMode exited");
  }
}
function limit(message: string): never {
  fatal = message;
  throw new Error(message);
}
function plain(value: unknown): value is Record<string, unknown> {
  return (
    value !== null &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    (Object.getPrototypeOf(value) === Object.prototype ||
      Object.getPrototypeOf(value) === null)
  );
}
function isOutputBlock(block: unknown): block is OutputBlock {
  return (
    plain(block) &&
    ((block.type === "text" && typeof block.text === "string") ||
      (block.type === "image" &&
        plain(block.source) &&
        block.source.type === "base64" &&
        typeof block.source.data === "string" &&
        typeof block.source.media_type === "string" &&
        ["image/jpeg", "image/png", "image/gif", "image/webp"].includes(
          block.source.media_type,
        )))
  );
}
function string(handle: JSValueHandle | undefined) {
  if (!handle?.isString) {
    throw new Error("Invalid CodeMode bridge argument");
  }
  return handle.toString();
}
function discardTransients() {
  for (const handle of transientHandles.splice(0)) {
    handle.dispose();
  }
}
function currentStore(): Record<string, unknown> {
  return Object.fromEntries(
    [...store].map(([key, value]) => [key, JSON.parse(value)]),
  );
}
function errorText(error: unknown) {
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}
function clean() {
  if (!vm) {
    return;
  }
  try {
    for (const deferred of pending.values()) {
      const error = vm.newError("CodeMode cancelled");
      try {
        deferred.reject(error);
      } finally {
        error.dispose();
        deferred.handle.dispose();
      }
    }
  } catch {
    // A trapped or exhausted VM is only safe to dispose; never execute cleanup jobs.
  } finally {
    pending.clear();
    discardTransients();
    task?.dispose();
    advanceClock?.dispose();
    serialize?.dispose();
    controls?.dispose();
    vm.dispose();
  }
}
function postMessage(message: WorkerMessage) {
  port.postMessage(message);
}

function finish(completion: Completion) {
  if (finished) {
    return;
  }
  finished = true;
  deliveries.length = 0;
  postMessage({
    type: "result",
    during: { seq, issued },
    ...(completion.ok
      ? {
          ok: true,
          store: currentStore(),
          ...(completion.value === undefined
            ? {}
            : { value: completion.value }),
        }
      : { ok: false, error: completion.error.slice(0, limits.maxOutputChars) }),
  });
  clean();
  port.close();
}
function fail(error: unknown) {
  let message;
  try {
    message =
      fatal ??
      (Date.now() >= start.deadline
        ? "CodeMode deadline exceeded"
        : errorText(error));
  } catch {
    message = "CodeMode execution failed";
  }
  if (error instanceof JSException) {
    error.dispose();
  }
  if (
    exited &&
    fatal === undefined &&
    Atomics.load(control, 0) === 0 &&
    Date.now() < start.deadline
  ) {
    finish({ ok: true });
  } else {
    finish({ ok: false, error: message });
  }
}

function installBridge(vm: QuickJS) {
  const callbacks: Record<string, HostFunction> = {
    __codeModeCall(nameHandle, argsHandle) {
      check();
      if (start.workflow) {
        throw new Error("VM bridge isolation violation");
      }
      const name = string(nameHandle);
      const encoded = string(argsHandle);
      callChars += encoded.length;
      if (callChars > limits.maxBridgeChars) {
        limit("CodeMode tool bridge limit exceeded");
      }
      const args: unknown = JSON.parse(encoded);
      if (!toolNames.has(name) || !plain(args)) {
        throw new Error("Invalid CodeMode tool call");
      }
      if (issued >= limits.maxCalls) {
        limit("CodeMode call limit exceeded");
      }
      if (pending.size >= limits.maxPendingCalls) {
        limit("VM pending call limit exceeded");
      }
      const deferred = vm.newPromise();
      const id = ++issued;
      Atomics.store(control, 2, issued);
      pending.set(id, deferred);
      postMessage({ type: "call", id, name, args });
      return deferred.handle;
    },
    __workflowCall(nameHandle, argsHandle) {
      check();
      if (!start.workflow) {
        throw new Error("VM bridge isolation violation");
      }
      const name = string(nameHandle);
      const encoded = string(argsHandle);
      callChars += encoded.length;
      if (callChars > limits.maxBridgeChars) {
        limit("Workflow bridge limit exceeded");
      }
      const args: unknown = JSON.parse(encoded);
      if (
        !["agent", "workflow", "phase", "log"].includes(name) ||
        !plain(args)
      ) {
        throw new Error("Invalid Workflow call");
      }
      if (issued >= limits.maxCalls) {
        limit("Workflow call limit exceeded");
      }
      if (pending.size >= limits.maxPendingCalls) {
        limit("VM pending call limit exceeded");
      }
      const deferred = vm.newPromise();
      const id = ++issued;
      Atomics.store(control, 2, issued);
      pending.set(id, deferred);
      postMessage({ type: "workflow_call", id, name, args });
      return deferred.handle;
    },
    __codeModeOutput(blockHandle) {
      check();
      const encoded = string(blockHandle);
      const block: unknown = JSON.parse(encoded);
      if (!isOutputBlock(block)) {
        throw new Error("Invalid CodeMode output block");
      }
      if (
        outputItems >= limits.maxOutputItems ||
        outputChars + encoded.length > limits.maxOutputChars
      ) {
        limit("CodeMode output limit exceeded");
      }
      outputItems++;
      outputChars += encoded.length;
      postMessage({ type: "output", block });
      return vm.undefined;
    },
    __codeModeStore(keyHandle, valueHandle) {
      check();
      const key = string(keyHandle);
      const value = valueHandle?.isUndefined ? undefined : string(valueHandle);
      if (value !== undefined && value.length > limits.maxStoreValueChars) {
        limit("CodeMode store value limit exceeded");
      }
      const previous = store.get(key);
      if (value === undefined) {
        if (previous !== undefined) {
          storeChars -= JSON.stringify(key).length + 2 + previous.length;
          store.delete(key);
        }
      } else {
        const delta =
          previous === undefined
            ? JSON.stringify(key).length + 2 + value.length
            : value.length - previous.length;
        if (storeChars + delta > limits.maxStoreChars) {
          limit("CodeMode store limit exceeded");
        }
        storeChars += delta;
        store.set(key, value);
      }
      return vm.undefined;
    },
    __codeModeLoad(keyHandle) {
      check();
      const value = store.get(string(keyHandle));
      if (value === undefined) {
        return vm.undefined;
      }
      const handle = vm.newString(value);
      transientHandles.push(handle);
      return handle;
    },
    __codeModeExit() {
      check();
      exited = true;
      return vm.undefined;
    },
  };
  vm.withScope(() => {
    for (const [name, callback] of Object.entries(callbacks)) {
      if (
        start.workflow ? name !== "__workflowCall" : name === "__workflowCall"
      ) {
        continue;
      }
      vm.setProp(vm.global, name, vm.newFunction(name, callback));
    }
  });
}

async function drain(
  vm: QuickJS,
  task: JSValueHandle,
  serialize: JSValueHandle,
) {
  const exports = vm._getExports();
  // 3.6.2's executePendingJobs() is unbounded. Use its pinned single-job exports.
  while (exports.qjs_is_job_pending()) {
    for (
      let i = 0;
      i < limits.jobsPerBatch && exports.qjs_is_job_pending();
      i++
    ) {
      check();
      if (exports.qjs_execute_pending_job() < 0) {
        const error = vm.getException();
        try {
          throw new Error(error.toString());
        } finally {
          error.dispose();
        }
      }
      discardTransients();
    }
    check();
    await yieldTurn();
  }
  if (exited) {
    finish({ ok: true });
    return;
  }
  check();
  const state = task.promiseState;
  if (state !== 0) {
    const result = await vm.resolvePromise(task);
    const handle = "value" in result ? result.value : result.error;
    try {
      if ("error" in result) {
        const message = handle.toString();
        check();
        finish({ ok: false, error: message });
      } else {
        const encoded = vm.callFunction(serialize, vm.undefined, handle);
        try {
          check();
          const json = encoded.isUndefined ? undefined : encoded.toString();
          if (
            json !== undefined &&
            outputChars + json.length > limits.maxOutputChars
          ) {
            limit("CodeMode output limit exceeded");
          }
          finish({
            ok: true,
            value: json === undefined ? undefined : JSON.parse(json),
          });
        } finally {
          encoded.dispose();
          discardTransients();
        }
      }
    } finally {
      handle.dispose();
    }
    return;
  }
  if (!pending.size) {
    throw new Error(
      "CodeMode stalled: unresolved promise with no pending tool calls",
    );
  }
  postMessage({ type: "idle", seq, issued });
}

async function pump() {
  if (
    !ready ||
    pumping ||
    finished ||
    !vm ||
    !advanceClock ||
    !task ||
    !serialize
  ) {
    return;
  }
  pumping = true;
  try {
    while (deliveries.length && !finished) {
      const message = deliveries.shift();
      check();
      const deferred = message && pending.get(message.id);
      if (
        message?.type !== "deliver" ||
        message.seq !== seq + 1 ||
        !Number.isFinite(message.now) ||
        !deferred
      ) {
        throw new Error("Invalid CodeMode delivery");
      }
      seq = message.seq;
      Atomics.store(control, 1, seq);
      const clock = vm.newNumber(message.now);
      try {
        vm.callFunction(advanceClock, vm.undefined, clock).dispose();
      } finally {
        clock.dispose();
      }
      pending.delete(message.id);
      const outcome = message.outcome;
      const value = outcome.ok
        ? vm.newString(
            start.workflow
              ? JSON.stringify(outcome.value)
              : stringify(outcome.value),
          )
        : vm.newError(outcome.error);
      try {
        if (start.workflow && !outcome.ok) {
          if (!("budgetSpent" in outcome)) {
            throw new Error("Invalid Workflow delivery");
          }
          const spent = vm.newNumber(outcome.budgetSpent);
          try {
            vm.setProp(value, "budgetSpent", spent);
          } finally {
            spent.dispose();
          }
        }
        if (outcome.ok) {
          deferred.resolve(value);
        } else {
          deferred.reject(value);
        }
      } finally {
        value.dispose();
        deferred.handle.dispose();
      }
      await drain(vm, task, serialize);
    }
  } catch (error) {
    fail(error);
  } finally {
    pumping = false;
  }
}

port.on("message", (message: CodeModeWorkerDelivery) => {
  if (finished) {
    return;
  }
  deliveries.push(message);
  void pump();
});

try {
  check();
  vm = await QuickJS.create({
    wasm,
    memoryLimit: limits.memoryBytes,
    maxStackSize: limits.stackBytes,
    timezoneOffset: 0,
    intrinsics: Intrinsics.ALL & ~Intrinsics.WEAK_REF & ~Intrinsics.PERFORMANCE,
    interruptHandler: interrupted,
  });
  if (vm.versions["quickjs-wasi"] !== "3.6.2") {
    throw new Error("CodeMode requires quickjs-wasi 3.6.2");
  }
  check();
  installBridge(vm);
  controls = vm.evalCode(prelude, "code-mode-prelude.js");
  advanceClock = controls.getProp("advanceClock");
  serialize = controls.getProp("serialize");
  task = vm.evalCode(script, "code-mode.js");
  discardTransients();
  await drain(vm, task, serialize);
  ready = true;
  await pump();
} catch (error) {
  fail(error);
}
