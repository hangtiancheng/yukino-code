import backbone from "@yukino.js/backbone/react";
import tailwindcss from "@tailwindcss/vite";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import { yukinoReference } from "./reference.ts";

const DEFAULT_BASE = "/yukino-code/";

const yukinoPackage = JSON.parse(
  readFileSync(
    fileURLToPath(new URL("../yukino/package.json", import.meta.url)),
    "utf-8",
  ),
) as { version: string };

export default defineConfig(({ command, isPreview }) => ({
  base:
    process.env.DOCS_BASE ??
    (command === "build" || isPreview ? DEFAULT_BASE : "/"),
  define: {
    __YUKINO_VERSION__: JSON.stringify(yukinoPackage.version),
  },
  plugins: [backbone(), tailwindcss(), yukinoReference()],

  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
}));
