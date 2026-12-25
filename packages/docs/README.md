# Yukino documentation site

Run these commands from the repository root after [workspace setup](../../README.md#development).

```sh
pnpm --filter docs dev
pnpm --filter docs build
pnpm --filter docs check
pnpm --filter docs preview
```

Vite serves development at `/`. Builds and previews default to `/yukino-code/`. Set `DOCS_BASE` for a different deployment path. [CI](../../.github/workflows/ci.yml) publishes `dist/` to GitHub Pages after checks pass on `main`.

The [contribution guide](../../CONTRIBUTING.md) covers hooks and package checks. CI checks all five pnpm packages, both Go modules and commit messages. Only a successful push to `main` deploys Pages.

## Localization

The site uses i18next with a single [English catalog](./src/locales/en.json). Use `t()` for interface text and `{{variables}}` for interpolation.

## Editing the reference

Edit the [CLI README](../yukino/README.md) to update the reference. [reference.ts](./reference.ts) turns level-two headings into chapters and level-three headings into topics. It omits Overview and Terminal Rendering Tests. Keep headings unique and use local heading links so the site can map them to `#ref-…` anchors.

For homepage changes, check [commands and feature lists](./src/lib/content.ts), the English catalog and [mode links](./src/components/modes.tsx) together. The version comes from the CLI package manifest at build time. Verify that the installation commands match the [root README](../../README.md#installation).

Keep the runtime requirements and optional dependency guidance in the homepage installation copy consistent with the [CLI installation section](../yukino/README.md#installation). The [image guide](../yukino/README.md#images-and-screenshots) owns the size limits, worker diagnostic and platform troubleshooting. Keep the native module in the Node host. The docs browser renders the example as text.

After `pnpm --filter docs build`, use the preview to check the installation card, `#ref-images-and-screenshots` and `#ref-verify-an-image-installation`. Check both the section navigation and links from other chapters. The reference builder rejects duplicate headings and unresolved local anchors.
