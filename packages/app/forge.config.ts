import { fileURLToPath } from "node:url";

import { FuseV1Options, FuseVersion } from "@electron/fuses";
import type { MakerRpmConfig } from "@electron-forge/maker-rpm";
import { FusesPlugin } from "@electron-forge/plugin-fuses";
import { VitePlugin } from "@electron-forge/plugin-vite";
import type { PublisherGitHubConfig } from "@electron-forge/publisher-github";
import type { ForgeConfig } from "@electron-forge/shared-types";
import electronChecksums from "electron/checksums.json" with { type: "json" };

import { stageProductionDependencies } from "./scripts/stage-production-dependencies.ts";

const appIcon = fileURLToPath(new URL("./resources/icon", import.meta.url));

export default {
  packagerConfig: {
    appBundleId: "com.github.hangtiancheng.yukino-app",
    executableName: "yukino-app",
    icon: appIcon,
    download: { checksums: electronChecksums },
    extraResource: [
      // "resources/catppuccin-icons.LICENSE.txt",
      "resources/dock-dark.png",
      "resources/dock-light.png",
      // "resources/lucide-icons.LICENSE.txt",
      "resources/icon.png",
    ],
    // The SDK launches the bundled ripgrep binary directly from node_modules.
    asar: false,
    prune: false,
    osxSign: {
      identity: "-",
      identityValidation: false,
      preAutoEntitlements: false,
      optionsForFile: () => ({ hardenedRuntime: false }),
      continueOnError: false,
    },
    extendInfo: {
      NSCameraUsageDescription:
        "Application requests access to the device's camera.",
      NSMicrophoneUsageDescription:
        "Application requests access to the device's microphone.",
      NSDocumentsFolderUsageDescription:
        "Application requests access to the user's Documents folder.",
      NSDownloadsFolderUsageDescription:
        "Application requests access to the user's Downloads folder.",
    },
  },
  hooks: {
    packageAfterCopy: stageProductionDependencies,
  },
  makers: [
    {
      name: "@electron-forge/maker-zip",
      platforms: ["darwin", "linux", "win32"],
      config: {},
    },
    {
      name: "@electron-forge/maker-rpm",
      platforms: ["linux"],
      enabled: process.platform === "linux",
      config: {
        options: {
          name: "yukino-app",
          bin: "yukino-app",
          license: "MIT",
          categories: ["Development"],
          icon: `${appIcon}.png`,
        },
      } satisfies MakerRpmConfig,
    },
  ],
  plugins: [
    new VitePlugin({
      hotRestart: true,
      build: [
        {
          entry: "src/main/index.ts",
          config: "vite.main.config.ts",
          target: "main",
        },
        {
          entry: "src/preload/index.ts",
          config: "vite.preload.config.ts",
          target: "preload",
        },
      ],
      renderer: [{ name: "main-window", config: "vite.renderer.config.ts" }],
    }),
    new FusesPlugin({
      version: FuseVersion.V1,
      [FuseV1Options.EnableCookieEncryption]: true,
      [FuseV1Options.EnableNodeCliInspectArguments]: false,
    }),
  ],
  publishers: [
    {
      name: "@electron-forge/publisher-github",
      config: {
        repository: { owner: "hangtiancheng", name: "yukino-code" },
        authToken: process.env.GITHUB_TOKEN || process.env.GH_TOKEN,
      } satisfies PublisherGitHubConfig,
    },
  ],
} satisfies ForgeConfig;
