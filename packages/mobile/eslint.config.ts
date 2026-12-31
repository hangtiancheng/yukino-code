import eslint from "@eslint/js";
import { defineConfig, globalIgnores } from "eslint/config";
import expo from "eslint-config-expo/flat.js";
import { reactRefresh } from "eslint-plugin-react-refresh";
import unicorn from "eslint-plugin-unicorn";
import globals from "globals";
import { version } from "react";
import { configs } from "typescript-eslint";

export default defineConfig(
  globalIgnores([
    "modules/*/android/build/**",
    "dist/**",
    ".expo/**",
    "expo-env.d.ts",
    "ios/**",
    "android/**",
  ]),
  expo,
  {
    settings: {
      react: { version },
      "import/resolver": {
        typescript: { project: `${import.meta.dirname}/tsconfig.json` },
      },
    },
  },
  {
    files: ["**/*.{js,mjs,mts}", "tests/**/*.ts"],
    languageOptions: { ecmaVersion: "latest", globals: globals.node },
  },
  {
    files: ["**/*.{ts,tsx,mts}"],
    extends: [
      eslint.configs.recommended,
      configs.strictTypeChecked,
      configs.stylisticTypeChecked,
    ],
    languageOptions: {
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
      },
    },
    plugins: { unicorn },
    rules: { "unicorn/filename-case": ["error", { case: "kebabCase" }] },
  },
  {
    files: ["src/**/*.tsx"],
    extends: [reactRefresh.configs.recommended()],
  },
);
