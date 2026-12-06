export const DEFAULT_WARMING_FREQUENCY_MS = 60_000;
export const DEFAULT_WARMING_MAX_IDLE_MS = 300_000;
export const WARMING_MAX_OUTPUT_TOKENS = 1;
export const CACHE_STATUS_REASONS = new Set([
  "disabled",
  "disposed",
  "paused",
  "budget_limited",
  "user_stopped",
  "host_exit",
  "trust_revoked",
  "no_main_request",
  "thinking_change",
  "output_change",
  "system_change",
  "branch_change",
  "schema_change",
  "unsafe_schema",
  "compaction",
  "request_failed",
  "interrupted",
  "run_not_successful",
  "foreground_active",
  "mode_mismatch",
  "unsafe_snapshot",
  "unsupported_replay",
  "below_min_length",
  "max_idle",
  "expired_or_unknown_cache",
  "unknown_price_or_currency",
  "below_threshold",
  "deduplicated",
  "cancelling_previous",
  "unconfirmed_cache",
  "cancelled",
  "model_change",
]);
export const CACHE_IDENTITY_FIELDS = [
  "provider",
  "endpoint",
  "model",
  "system",
  "tools",
  "project",
  "branch",
] as const;

export const TOKENS_PER_PRICE_UNIT = 1_000_000;
