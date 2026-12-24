import { createInstance, type ParseKeys } from "i18next";
import en from "../locales/en.json" with { type: "json" };

declare module "i18next" {
  interface CustomTypeOptions {
    resources: { translation: typeof en };
  }
}

export type MessageKey = ParseKeys;
const i18n = createInstance();
void i18n.init({
  resources: { en: { translation: en } },
  supportedLngs: ["en"],
  lng: "en",
  fallbackLng: "en",
  initAsync: false,
  interpolation: { escapeValue: false },
});

export function t(
  key: MessageKey,
  params: Record<string, string | number> = {},
): string {
  return i18n.t(key, params);
}
