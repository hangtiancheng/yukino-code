import { bundledThemes } from "shiki";

const latteTokenColors = new Map([
  ["#7c7f93", "#65687e"],
  ["#6c6f85", "#65687e"],
  ["#40a02b", "#2f7021"],
  ["#ea76cb", "#983a75"],
  ["#fe640b", "#ae3c00"],
  ["#179299", "#0d6d73"],
  ["#1e66f5", "#1756c5"],
  ["#df8e1d", "#8b5400"],
  ["#e64553", "#a92d39"],
  ["#04a5e5", "#126c92"],
  ["#dd7878", "#9e4852"],
  ["#dc8a78", "#8f4f39"],
  ["#7287fd", "#485bc2"],
  ["#209fb5", "#0f6979"],
]);

export async function editorThemes() {
  const { default: latte } = await bundledThemes["catppuccin-latte"]();
  return [
    {
      ...latte,
      colors: {
        ...latte.colors,
        "editor.background": "#fafafd",
        "editor.lineHighlightBackground": "#efedf7",
      },
      tokenColors: latte.tokenColors?.map((token) => ({
        ...token,
        settings: {
          ...token.settings,
          foreground:
            latteTokenColors.get(token.settings.foreground ?? "") ??
            token.settings.foreground,
        },
      })),
    },
    "catppuccin-mocha",
  ] as const;
}
