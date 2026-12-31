import react from "@vitejs/plugin-react";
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

export default defineConfig(({ command, isPreview, isSsrBuild }) => ({
  base:
    process.env.DOCS_BASE ??
    (command === "build" || isPreview ? DEFAULT_BASE : "/"),
  build: { copyPublicDir: !isSsrBuild },
  define: {
    __YUKINO_VERSION__: JSON.stringify(yukinoPackage.version),
  },
  plugins: [
    react(),
    {
      name: "docs-ssr",
      apply: "serve",
      async transformIndexHtml(html, { server }) {
        if (!server) return html;
        const { render } = await server.ssrLoadModule("/src/entry-server.tsx");
        return render(html);
      },
    },
    tailwindcss(),
    yukinoReference(),
  ],

  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
}));
