import type { RuntimeStatus } from "@/runtime/status-schema.js";
import type { AgentRuntime } from "@/runtime/types.js";

export async function controlRuntimeWarming(
  runtime: AgentRuntime,
  action: string,
): Promise<string> {
  const command = action.trim().toLowerCase();
  if (command === "stop") {
    await runtime.cache.pause("user_stopped");
  } else if (command === "resume") {
    runtime.cache.resume();
  } else if (command !== "" && command !== "status") {
    throw new Error("Usage: /warming [status|stop|resume]");
  }
  const status = runtime.cache.getStatus();
  return `Warming: ${status.warmingMode} / ${status.warming.state}${status.warming.skipReason ? ` · ${status.warming.skipReason}` : ""}`;
}

export function formatRuntimeStatus(status: RuntimeStatus): string {
  const request = status.request;
  const lines = [
    `Context (last actual request): ${request?.inputTotalTokens === undefined || request.inputTotalTokens === null ? "unknown" : String(request.inputTotalTokens)} in / ${request?.usage?.outputTokens === undefined ? "unknown" : String(request.usage.outputTokens)} out${request ? ` · ${request.usageComplete ? "complete" : "partial"}` : ""}`,
    `Cache prefix: ${request?.cachePrefixTokens === undefined || request.cachePrefixTokens === null ? "unknown" : String(request.cachePrefixTokens)} tokens`,
    `Cache: ${status.cache.policy.mode}${status.cache.policy.ttlSeconds ? ` · TTL ${String(status.cache.policy.ttlSeconds)}s` : ""}`,
    `Warming: ${status.cache.warmingMode} / ${status.cache.warming.state}${status.cache.warming.skipReason ? ` · ${status.cache.warming.skipReason}` : ""}`,
  ];
  return lines.join("\n");
}

export function getRuntimeStatus(runtime: AgentRuntime): RuntimeStatus {
  const request = runtime.cache.requests.getObservation();
  const total = (...tokens: (number | undefined)[]): number | null =>
    tokens.every((value) => Number.isSafeInteger(value) && (value ?? -1) >= 0)
      ? tokens.reduce<number>((sum, value) => sum + (value ?? 0), 0)
      : null;
  return {
    observedAt: Date.now(),
    sessionId: runtime.sessionId,
    model: runtime.provider.model,
    contextWindow: runtime.contextWindow,
    request: request
      ? {
          ...request,
          inputTotalTokens: total(
            request.usage?.inputTokens,
            request.usage?.cacheReadInputTokens,
            request.usage?.cacheCreationInputTokens,
          ),
          cachePrefixTokens: total(
            request.usage?.cacheReadInputTokens,
            request.usage?.cacheCreationInputTokens,
          ),
          contextTokens: total(
            request.usage?.inputTokens,
            request.usage?.outputTokens,
            request.usage?.cacheReadInputTokens,
            request.usage?.cacheCreationInputTokens,
          ),
        }
      : null,
    cache: runtime.cache.getStatus(),
  };
}
