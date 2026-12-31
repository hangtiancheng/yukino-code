## What changed and why

<!-- Describe the problem, the user-visible result and any related issue. For a bug, include a short reproduction. -->

## How to verify

<!-- Give reviewers the steps, expected result and commands you ran. Include redacted screenshots for UI changes. -->

| Check or scenario | Result | Platform or notes |
| ----------------- | ------ | ----------------- |
|                   |        |                   |

<!-- Identify skipped checks and untested targets. For native changes, include OS, architecture, libc or target SDK and compiler settings. Distinguish cross-compilation from running the artifact. Include the installed worker check for image changes. -->

## Compatibility and rollout

<!-- Describe breaking changes, migration steps, configuration defaults, stored data impact and any release work. Omit this section if it does not apply. -->

## Review checklist

- [ ] I added regression coverage or explained why tests do not apply.
- [ ] For harness changes, I updated and verified both agents and both MCP implementations.
- [ ] I reviewed affected generated files, dependencies, lockfiles, platform binaries and Nix hashes.
- [ ] I updated affected documentation, examples and homepage copy.
- [ ] I removed credentials, invitations and private data from the diff, logs and attachments.
