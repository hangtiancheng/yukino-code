## Change and motivation

<!-- Describe the user-visible result and link any related issue. -->

## Verification

<!-- List commands, results, untested platforms and redacted screenshots for UI changes. -->

<!-- For native changes, identify the OS, CPU, libc or target SDK and compiler settings. Distinguish cross-compilation from execution on the target. For image changes, include an installed worker check. -->

## Review checklist

- [ ] I covered the change with tests or explained why tests do not apply.
- [ ] I checked both harnesses and both MCP implementations for affected runtime behavior.
- [ ] I reviewed dependency, lockfile, platform binary and Nix hash changes where applicable.
- [ ] I updated affected docs, examples and generated files.
- [ ] I documented any breaking changes and removed secrets from the diff and attachments.
