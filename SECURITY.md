# Reporting a security issue

Report suspected vulnerabilities privately. This policy covers the TypeScript and Go agents, SDKs, desktop and mobile clients, Remote, MCP servers, installers and release infrastructure.

## Contact

Use [GitHub private vulnerability reporting](https://github.com/hangtiancheng/yukino-code/security/advisories/new) when available. If the form is unavailable, contact a [maintainer](MAINTAINERS) through a private contact method on their GitHub profile. If needed, ask publicly for a private channel without sharing the issue details.

Keep technical details out of public issues, discussions, pull requests and CI logs until disclosure is coordinated. For a non-sensitive bug, use the [issue tracker](https://github.com/hangtiancheng/yukino-code/issues).

## What to include

- The affected package, release or commit, operating system and relevant runtime versions.
- The entry point, trust and permission settings, prerequisites, expected behavior and observed impact.
- A minimal reproduction using a disposable local workspace and synthetic data. Include only redacted logs or screenshots.
- A safe way to reach you and your preference for attribution.

Never send real provider keys, OAuth credentials, Remote invitations, private repository contents, session databases or unredacted environment files. Revoke any exposed credentials. Test only systems and data you are authorized to use.

## Image and native runtime reports

For a decoder crash or unexpectedly high memory use, identify the input path (attachment, screenshot or MCP), file format, byte length, pixel dimensions and whether the image is animated. Include the host architecture and installation method. For Node, include the sharp and libvips versions if available. For Go, record the build target and cgo setting.

Use a synthetic input where possible. Describe the failure privately before sharing a file that can trigger it. Screenshots and original attachments may contain account details, location metadata or private workspace content. Redact or recreate them before sharing.

## Triage and disclosure

Maintainers assess the report, reproduce it privately and check related clients and both harnesses. They coordinate a fix, regression tests, release guidance and public disclosure with the reporter. Please allow time to prepare a fix before publishing details.

Include the exact affected version even if the issue occurs on an older release. If safe, check the latest release or `main` as well. The project targets the current codebase and does not guarantee backports.
