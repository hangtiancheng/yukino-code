import { createInstance, type TFunction } from "i18next";
import { initReactI18next } from "react-i18next";
import en from "~/locales/en.json";

declare module "i18next" {
  interface CustomTypeOptions {
    resources: { translation: typeof en };
  }
}

export const i18n = createInstance();
void i18n.use(initReactI18next).init({
  resources: { en: { translation: en } },
  supportedLngs: ["en"],
  lng: "en",
  fallbackLng: "en",
  initAsync: false,
  interpolation: { escapeValue: false },
});

export function levelLabel(t: TFunction, level: string) {
  return Object.hasOwn(en.levels, level)
    ? t(`levels.${level as keyof typeof en.levels}`)
    : level;
}

export function statusLabel(t: TFunction, status: string) {
  return Object.hasOwn(en.status, status)
    ? t(`status.${status as keyof typeof en.status}`)
    : status;
}

export function modeLabel(t: TFunction, mode: string) {
  return Object.hasOwn(en.modes, mode)
    ? t(`modes.${mode as keyof typeof en.modes}`)
    : mode;
}
