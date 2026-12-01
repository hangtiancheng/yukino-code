import { defineConfig, mergeConfig } from "vite";

import rendererConfig from "../vite.renderer.config.ts";

export default defineConfig((env) =>
  mergeConfig(rendererConfig(env), {
    server: { port: 5179, strictPort: true },
  }),
);
