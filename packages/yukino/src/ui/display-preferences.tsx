import { createContext, useContext } from "react";

import { DisplayPreferencesSchema } from "@/config/preferences.js";

export const DisplayPreferencesContext = createContext(
  DisplayPreferencesSchema.parse({}),
);
export function useDisplayPreferences() {
  return useContext(DisplayPreferencesContext);
}

export function outputLayout(columns: number, requestedPadding: number) {
  const padding = Math.min(
    requestedPadding,
    Math.max(0, Math.floor((columns - 1) / 2)),
  );
  return { padding, contentWidth: Math.max(1, columns - padding * 2) };
}
