// Ambient declarations for dependencies that ship without usable type definitions.
declare module "eslint-config-expo/flat.js" {
  import type { Linter } from "eslint";
  const config: Linter.Config[];
  export default config;
}

declare module "nativewind/dist/tailwind/index.js" {
  import type { Config } from "tailwindcss";
  const preset: (() => Config) & { nativewind: true };
  export default preset;
}
