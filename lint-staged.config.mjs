/**
 * @param {string} directory
 * @returns {string}
 */
const lint = (directory) =>
  `pnpm --dir ${directory} exec eslint --fix --quiet --no-warn-ignored`;

/** @satisfies {import("lint-staged").Configuration} */
const config = {
  "packages/yukino/{src,tests}/**/*.{ts,tsx}": lint("packages/yukino"),
  "packages/mcp/{src,tests}/**/*.{ts,tsx}": lint("packages/mcp"),
  "packages/app/**/*.{ts,tsx}": lint("packages/app"),
  "packages/mobile/**/*.{js,mjs,ts,tsx}": lint("packages/mobile"),
  "apps/yukino/{scripts,tests}/*.ts": lint("apps/yukino"),
  "*.go": "gofmt -w",
  "*.{json,jsonc,js,cjs,mjs,jsx,ts,cts,mts,tsx,html,css,scss,md,mdx,yaml,yml}":
    "prettier --write",
};

export default config;
