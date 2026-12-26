import type { Configuration } from "lint-staged";

const lint = (directory: string): string =>
  `pnpm --dir ${directory} exec eslint --fix --quiet --no-warn-ignored`;

const config = {
  "packages/yukino/{src,tests}/**/*.{ts,tsx}": lint("packages/yukino"),
  "packages/mcp/{src,tests,scripts}/**/*.{ts,tsx}": lint("packages/mcp"),
  "packages/app/**/*.{ts,tsx}": lint("packages/app"),
  "packages/mobile/**/*.{js,mjs,ts,tsx}": lint("packages/mobile"),
  "apps/yukino/{scripts,tests}/*.ts": lint("apps/yukino"),
  "*.go": "gofmt -w",
  "*.{json,jsonc,js,cjs,mjs,jsx,ts,cts,mts,tsx,html,css,scss,md,mdx,yaml,yml}":
    "prettier --write",
} satisfies Configuration;

export default config;
