import { resolve } from "node:path";
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: {
    dedupe: ["react"],
    alias: {
      "@": resolve(import.meta.dirname, "../yukino/src"),
      "#": resolve(import.meta.dirname, "../yukino/src/remote/browser/src"),
      "~": resolve(import.meta.dirname, "src"),
    },
  },
  test: { include: ["tests/**/*.test.ts"] },
});
