import { defineConfig } from "vite";

import { alias } from "./vite.shared.config.ts";

export default defineConfig({
  resolve: { alias },
  build: {
    target: "node24",
    outDir: ".vite/preload",
    emptyOutDir: true,
    copyPublicDir: false,
    rolldownOptions: {
      input: "src/preload/index.ts",
      external: ["electron"],
      output: {
        format: "cjs",
        codeSplitting: false,
        entryFileNames: "index.cjs",
      },
    },
  },
});
