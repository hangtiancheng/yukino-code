import { copyFileSync } from "node:fs";
import { join } from "node:path";

import { defineConfig } from "tsup";

const browserAssets = [
  "h-icon.svg",
  "h-icon.png",
  "h-mark.svg",
  "h-mark.png",
  "favicon.ico",
  "apple-touch-icon-180x180.png",
  "pwa-64x64.png",
  "pwa-192x192.png",
  "pwa-512x512.png",
  "maskable-icon-512x512.png",
  "theme-icon.js",
];

export default defineConfig((options) => ({
  entry: { index: "src/index.tsx" },
  format: ["esm"],
  splitting: true,
  platform: "browser",
  target: "es2020",
  outDir: "dist/static",
  outExtension: () => ({ js: ".js" }),
  clean: true,
  minify: !options.watch,
  sourcemap: !!options.watch,
  env: { NODE_ENV: options.watch ? "development" : "production" },
  onSuccess: async () => {
    await Promise.resolve();
    copyFileSync("index.html", "dist/index.html");
    for (const asset of browserAssets) {
      copyFileSync(asset, join("dist", asset));
    }
  },
}));
