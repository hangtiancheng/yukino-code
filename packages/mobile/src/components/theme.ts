import geistMono from "../../assets/fonts/GeistMono-Regular.ttf";
import Constants from "expo-constants";
import { useFonts } from "expo-font";
import { createContext } from "react";
import { useColorScheme } from "react-native";
import { fallbackMono } from "~/lib/typography";

export const MonoFont = createContext("monospace");

export function useMonoFamily() {
  const [loaded] = useFonts({
    "Geist Mono": geistMono,
  });
  if (loaded) return "Geist Mono";
  const ios = process.env.EXPO_OS === "ios";
  return fallbackMono(ios, ios ? Constants.systemFonts : []);
}

const light = {
  dark: false,
  tint: "#036789",
  muted: "#586a80",
  danger: "#b42338",
  paper: "#f3f6fa",
  markdown: {
    colors: {
      text: "#101a2a",
      code: "#e0f2fe",
      link: "#036789",
      border: "#cbd5e1",
    },
  },
};
const dark = {
  dark: true,
  tint: "#7dd3fc",
  muted: "#a5b4c8",
  danger: "#fda4af",
  paper: "#0b1220",
  markdown: {
    colors: {
      text: "#e2e8f0",
      code: "#1e334d",
      link: "#7dd3fc",
      border: "#334155",
    },
  },
};

export function usePalette() {
  return useColorScheme() === "dark" ? dark : light;
}

export const body = "text-base leading-6 text-ink dark:text-slate-100";
export const hint = "text-sm leading-5 text-slate-600 dark:text-slate-400";
export const panel =
  "rounded-3xl border border-slate-200 bg-white dark:border-slate-700 dark:bg-slab";
export const errorText = "text-sm leading-5 text-rose-700 dark:text-rose-300";
export const singleLine = "min-h-12 py-0 text-[16px]";
