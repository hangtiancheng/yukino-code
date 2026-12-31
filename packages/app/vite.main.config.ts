import { builtinModules } from "node:module";
import { fileURLToPath } from "node:url";

import { defineConfig } from "vite";

import manifest from "./package.json" with { type: "json" };
import { sharedAlias } from "./vite.shared.config.ts";

export default defineConfig(({ command }) => ({
  define:
    command === "build" ? { MAIN_WINDOW_VITE_DEV_SERVER_URL: "undefined" } : {},
  resolve: {
    alias: {
      ...sharedAlias,
      "@main": fileURLToPath(new URL("src/main", import.meta.url)),
    },
  },
  build: {
    target: "node24",
    sourcemap: command === "serve",
    outDir: ".vite/main",
    emptyOutDir: true,
    copyPublicDir: false,
    lib: {
      entry: {
        index: "src/main/index.ts",
        "session-list": "src/main/session-list.ts",
      },
      formats: ["cjs"],
      fileName: (_format, name) => `${name}.cjs`,
    },
    rolldownOptions: {
      external: [
        ...builtinModules,
        /^node:/u,
        "electron",
        ...Object.keys(manifest.dependencies).map(
          (name) => new RegExp(`^${name.replaceAll(".", "[.]")}(?:/|$)`, "u"),
        ),
      ],
    },
  },
}));
