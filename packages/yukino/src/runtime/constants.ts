export const RUNTIME_DISPOSED_ERROR = "Agent runtime is disposed";
export const RUNTIME_BUSY_ERROR = "Agent runtime is already running";
export const RUNTIME_RELOAD_BUSY_ERROR =
  "Wait for background tasks before reloading resources";
export const RUNTIME_RELOAD_FAILED_ERROR = "Resource reload failed";
export const RUNTIME_PROVIDER_PROTOCOL_ERROR =
  "Client and provider protocols differ";
export const RUNTIME_PROVIDER_CLIENT_ERROR =
  "Provider updates require a new untracked client";

export const EXECUTION_PURPOSES = [
  "main",
  "subagent",
  "teammate",
  "workflow",
  "memory",
  "compaction",
  "cache_warming",
] as const;
