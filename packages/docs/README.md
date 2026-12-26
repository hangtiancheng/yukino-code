# Yukino documentation site

The [published site](https://hangtiancheng.github.io/yukino-code/) combines a Backbone homepage with a CLI and Node SDK reference generated from Markdown. Edit the source that owns each part. Changes to the package README also appear in the npm package.

## Run and preview

Use the [workspace prerequisites](../../CONTRIBUTING.md#set-up-a-checkout). Run commands from the repository root.

```sh
pnpm install --frozen-lockfile
pnpm dev:docs
```

Vite prints the development URL and serves at `/`. After editing, stop the dev server and check the production build.

```sh
pnpm --filter docs check
pnpm --filter docs preview
```

Use `pnpm build:docs` for a production build or `pnpm --filter docs typecheck` for TypeScript alone. The package check runs tests before building. The build writes `packages/docs/dist/`. Preview and production default to `/yukino-code/`. Set `DOCS_BASE` consistently for build and preview if deploying elsewhere. The [Vite configuration](vite.config.ts) also reads the displayed version from the [CLI manifest](../yukino/package.json).

## Where to edit

| Change                                                | Source                                                                     | Verify                                                                                      |
| ----------------------------------------------------- | -------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| Reference text and examples                           | [CLI README](../yukino/README.md)                                          | Rendered chapters, navigation and links                                                     |
| Homepage descriptions, labels and FAQ                 | [English catalog](src/locales/en.json)                                     | Short and long labels, interpolation and narrow screens                                     |
| Install commands, feature ordering and quick commands | [Content definitions](src/lib/content.ts)                                  | Copy the command and compare it with the [installation guide](../../README.md#installation) |
| Run mode destinations                                 | [Mode cards](src/components/modes.tsx)                                     | Each card opens the matching reference topic                                                |
| Markdown processing and navigation                    | [Reference builder](reference.ts) and [view](src/components/reference.tsx) | Chapter order, unique IDs and anchor resolution                                             |

For user-facing changes, update the homepage and CLI reference together. Keep installer options, Node versions and starter YAML aligned with [Bash](../../install.sh) and [PowerShell](../../install.ps1). The [image guide](../yukino/README.md#images-and-screenshots) owns limits, optional dependency guidance and worker diagnostics. The browser displays those examples as text.

## Editing the reference

1. Use `##` for a chapter and `###` for a topic in its navigation. Place introductory text that should appear on the site inside a rendered chapter. The builder skips the preamble, Overview and Terminal Rendering Tests.
2. Give every heading from level two down a unique title after punctuation removal and case folding. For example, `### First session` becomes `#ref-first-session` on the site.
3. Use `[First session](#first-session)` inside the CLI README. The builder adds `ref-` to local links and resolves relative file links against the README on GitHub. Raw HTML is escaped.
4. When renaming a topic, update links from other documents and hard-coded homepage destinations. Keep examples in fenced blocks. The [installer tests](../yukino/tests/install-config-template.test.ts) parse the starter, annotated configuration and sampling YAML under Configuration before Telemetry.

For configuration and installer edits, also run `pnpm --filter @yukino.js/yukino exec vitest run tests/install-config-template.test.ts`. Install Bash and PowerShell (`pwsh`) on macOS or Linux to exercise both scripts. The site check alone covers rendering and localization.

## Localization

The [i18next instance](src/lib/i18n.ts) uses a single English catalog. Call `t()` for interface copy and interpolate values with `{{variable}}` placeholders. Run `pnpm --filter docs test` for a fast check of labels, interpolation, duplicate headings and internal reference links.

## Publication checklist

- Verify the Node and Go install tabs, runtime requirements and copy buttons. Follow the run mode cards in the preview. Navigate directly to `#ref-first-session`, `#ref-images-and-screenshots` and `#ref-verify-an-image-installation`. Check cross-chapter links as well as the sidebar.
- Check code blocks and long option tables at phone and desktop widths. Verify that both themes keep links and keyboard focus visible.
- [CI](../../.github/workflows/ci.yml) checks repository metadata, commits, all five pnpm packages and both Go modules. A successful push to `main` publishes the built artifact through GitHub Pages.
