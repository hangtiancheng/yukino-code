import { randomBytes } from "node:crypto";
import { fileURLToPath } from "node:url";

import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

import { sharedAlias } from "./vite.shared.config.ts";

export default defineConfig(({ command }) => {
  const nonce = randomBytes(16).toString("base64");
  return {
    root: fileURLToPath(new URL("src/renderer", import.meta.url)),
    base: "./",
    resolve: {
      alias: {
        ...sharedAlias,
        "@renderer": fileURLToPath(
          new URL("src/renderer/src", import.meta.url),
        ),
      },
      preserveSymlinks: false,
    },
    plugins: [
      react(),
      tailwindcss(),
      {
        name: "renderer-dev-csp",
        apply: "serve",
        transformIndexHtml: (html) =>
          html.replace(
            "script-src 'self';",
            `script-src 'self' 'nonce-${nonce}'; connect-src 'self' ws://127.0.0.1:*;`,
          ),
      },
    ],
    html: command === "serve" ? { cspNonce: nonce } : undefined,
    build: {
      outDir: fileURLToPath(new URL(".vite/renderer", import.meta.url)),
      emptyOutDir: true,
    },
    server: { host: "127.0.0.1" },
  };
});
