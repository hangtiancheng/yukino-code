import { AsyncLocalStorage } from "node:async_hooks";

import type { EXECUTION_PURPOSES } from "@/runtime/constants.js";

export interface ExecutionScope {
  sessionId: string;
}

export interface ExecutionContext {
  sessionId: string;
  runId: string;
  parentRunId?: string;
  agentId: string;
  purpose: (typeof EXECUTION_PURPOSES)[number];
  scope: ExecutionScope;
}

const executionContext = new AsyncLocalStorage<ExecutionContext>();

export function getExecutionContext(): ExecutionContext | undefined {
  return executionContext.getStore();
}

export function withExecutionContext<T>(
  context: ExecutionContext,
  fn: () => T,
): T {
  return executionContext.run(Object.freeze({ ...context }), fn);
}

/** Async generator bodies are lazy; bind each iterator operation, not just creation. */
export function bindExecutionContext<T>(
  iterator: AsyncGenerator<T>,
  context = getExecutionContext(),
): AsyncGenerator<T> {
  const owner = context ? Object.freeze({ ...context }) : undefined;
  const invoke = <R>(fn: () => R): R =>
    owner ? executionContext.run(owner, fn) : fn();
  return {
    next: (...args) => invoke(() => iterator.next(...args)),
    return: (value) => invoke(() => iterator.return(value)),
    throw: (error) => invoke(() => iterator.throw(error)),
    [Symbol.asyncIterator]() {
      return this;
    },
    [Symbol.asyncDispose]: () =>
      invoke(() => iterator.return(undefined).then(() => undefined)),
  };
}
