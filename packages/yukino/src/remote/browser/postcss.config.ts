import { fileURLToPath } from "node:url";

import tailwindcss from "@tailwindcss/postcss";
import type { Plugin } from "postcss";

import { PALETTES } from "../../theme/palettes.ts";

const palettesFile = fileURLToPath(
  new URL("../../theme/palettes.ts", import.meta.url),
);
const palettePlugin: Plugin = {
  postcssPlugin: "yukino-palette",
  Once(root, { postcss, result }) {
    result.messages.push({
      type: "dependency",
      plugin: "yukino-palette",
      file: palettesFile,
    });
    root.walkAtRules("yukino-palette", (rule) => {
      rule.replaceWith(
        ...Object.entries(PALETTES).map(([mode, palette]) => {
          const scheme = postcss.rule({
            selector:
              mode === "dark"
                ? ':root, :root[data-theme="dark"]'
                : ':root[data-theme="light"]',
          });
          scheme.append({ prop: "color-scheme", value: mode });
          for (const [token, value] of Object.entries(palette)) {
            scheme.append({
              prop: `--yukino-${token.replace(/[A-Z]/gu, (letter) => `-${letter.toLowerCase()}`)}`,
              value,
            });
          }
          return scheme;
        }),
      );
    });
  },
};

export default {
  plugins: [palettePlugin, tailwindcss()],
};
