# Yukino documentation site

Run these commands from the repository root after [workspace setup](../../README.md#development).

```sh
pnpm --filter docs dev
pnpm --filter docs build
pnpm --filter docs preview
```

Vite serves development at `/`. Builds and previews default to `/yukino-code/`. Set `DOCS_BASE` for a different deployment path. [CI](../../.github/workflows/ci.yml) publishes `dist/` to GitHub Pages after checks pass on `main`.

## Editing the reference

Edit [the CLI README](../yukino/README.md) to change the reference. [reference.ts](./reference.ts) turns level-two headings into chapters and level-three headings into topics. It omits Overview and Terminal Rendering Tests. Keep headings unique and update any `#ref-…` links when renaming a section.

For homepage changes, check [commands and feature lists](./src/lib/content.ts), [English copy](./src/locales/en.json) and [mode links](./src/components/modes.tsx) together. The version comes from the CLI package manifest at build time. Verify that the installation commands match the [root README](../../README.md#installation).
