import {
  applicationActions,
  type ApplicationAction,
} from "@shared/application-actions";

export const isMac = navigator.userAgent.includes("Mac");

export function shortcutLabel(action: ApplicationAction): string | undefined {
  const { key } = applicationActions[action];
  return key ? `${isMac ? "⌘ " : "Ctrl+"}${key}` : undefined;
}

export function shortcutKeys(action: ApplicationAction): string | undefined {
  const { key } = applicationActions[action];
  return key ? `${isMac ? "Meta" : "Control"}+${key}` : undefined;
}
