import { defineConfig } from "eslint/config";

import reference from "../../packages/yukino/eslint.config.mts";

export default defineConfig(
  reference,
  {
    files: ["scripts/generate-host-failures.ts"],
    rules: {
      "@typescript-eslint/dot-notation": [
        "error",
        { allowPrivateClassPropertyAccess: true },
      ],
    },
  },
  {
    files: ["scripts/**/*.ts", "tests/**/*.ts"],
    languageOptions: {
      parserOptions: { tsconfigRootDir: import.meta.dirname },
    },
  },
);
