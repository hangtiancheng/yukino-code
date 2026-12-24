import { createInstance, type TFunction } from "i18next";

import en from "./locales/en.json";

declare module "i18next" {
  interface CustomTypeOptions {
    resources: { translation: typeof en };
    strictKeyChecks: true;
  }
}

export type ErrorKey = keyof typeof en.errors;

export const i18n = createInstance();
void i18n.init({
  resources: { en: { translation: en } },
  supportedLngs: ["en"],
  lng: "en",
  fallbackLng: "en",
  initAsync: false,
  interpolation: { escapeValue: false },
});

export function statusLabel(t: TFunction, value: string): string {
  return Object.hasOwn(en.status, value)
    ? t(`status.${value as keyof typeof en.status}`)
    : value;
}
