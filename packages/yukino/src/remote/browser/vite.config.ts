import { defineConfig } from "vite";
import { VitePWA } from "vite-plugin-pwa";

import { PALETTES } from "../../theme/palettes.ts";

export default defineConfig(({ mode }) => ({
  resolve: { tsconfigPaths: true },
  build: {
    assetsDir: "static",
    rolldownOptions: { checks: { moduleLevelDirective: false } },
    target: "es2020",
    sourcemap: mode === "development",
    minify: mode !== "development",
  },
  plugins: [
    VitePWA({
      disable: mode === "development",
      includeAssets: [
        "favicon.ico",
        "apple-touch-icon-180x180.png",
        "h-*.{svg,png}",
      ],
      registerType: "autoUpdate",
      manifest: {
        name: "Yukino Remote",
        short_name: "Yukino",
        description: "Chat with your Yukino agent and review tool requests.",
        id: "/",
        start_url: "/",
        scope: "/",
        display: "standalone",
        theme_color: PALETTES.dark.background,
        background_color: PALETTES.dark.background,
        icons: [
          { src: "/pwa-64x64.png", sizes: "64x64", type: "image/png" },
          { src: "/pwa-192x192.png", sizes: "192x192", type: "image/png" },
          { src: "/pwa-512x512.png", sizes: "512x512", type: "image/png" },
          {
            src: "/maskable-icon-512x512.png",
            sizes: "512x512",
            type: "image/png",
            purpose: "maskable",
          },
        ],
      },
      workbox: {
        navigateFallbackDenylist: [/^\/(?:auth|health|ws|static)(?:[/?]|$)/],
      },
    }),
  ],
}));
