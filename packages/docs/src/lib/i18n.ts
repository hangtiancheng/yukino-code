import { createInstance, type ParseKeys } from "i18next";
import en from "../locales/en.json" with { type: "json" };

declare module "i18next" {
  interface CustomTypeOptions {
    resources: { translation: typeof en };
  }
}

export type MessageKey = ParseKeys;
export const i18n = createInstance();
void i18n.init({
  resources: { en: { translation: en } },
  supportedLngs: ["en"],
  lng: "en",
  fallbackLng: "en",
  initAsync: false,
  interpolation: { escapeValue: false },
});
