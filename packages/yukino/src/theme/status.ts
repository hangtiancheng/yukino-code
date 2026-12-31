import { MODE_DISPLAY, PERMISSION_MODE_CYCLE } from "@/theme/constants.js";
import { formatTokens } from "@/utils/format.js";

export function nextPermissionMode(current: string) {
  const index = PERMISSION_MODE_CYCLE.findIndex((mode) => mode === current);
  return PERMISSION_MODE_CYCLE[(index + 1) % PERMISSION_MODE_CYCLE.length];
}

export function permissionModeStatus(mode: string) {
  const tone =
    mode === "acceptEdits"
      ? "success"
      : mode === "plan"
        ? "warning"
        : mode === "bypassPermissions"
          ? "error"
          : "dim";
  return {
    label: Object.hasOwn(MODE_DISPLAY, mode) ? MODE_DISPLAY[mode] : mode,
    tone,
  } as const;
}

export function contextStatus(tokens: number, window: number) {
  const percentage = window > 0 ? (tokens / window) * 100 : 0;
  return {
    label:
      window > 0 ? `${percentage.toFixed(1)}%/${formatTokens(window)}` : "",
    tone: percentage >= 90 ? "error" : percentage >= 70 ? "warning" : "dim",
  } as const;
}
