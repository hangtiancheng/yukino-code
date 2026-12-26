# Reporting a security issue

Report suspected vulnerabilities privately. This policy covers the TypeScript and Go agents, SDKs, desktop and mobile clients, Remote, MCP servers, installers and release infrastructure.

## Choose a reporting channel

| Situation                                                                                           | Where to report                                                                                      |
| --------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| Suspected unauthorized access, unexpected tool execution, disclosure of data or a malicious release | [Private vulnerability report](https://github.com/hangtiancheng/yukino-code/security/advisories/new) |
| Non-sensitive setup issue, broken example or ordinary bug                                           | [Issue tracker](https://github.com/hangtiancheng/yukino-code/issues)                                 |
| Harassment, threats or other conduct concerns                                                       | [Code of conduct](CODE_OF_CONDUCT.md#reporting-concerns)                                             |

## Contact

Use [GitHub private vulnerability reporting](https://github.com/hangtiancheng/yukino-code/security/advisories/new) when available. If the form is unavailable, contact a maintainer through a private contact method on their GitHub profile. If needed, ask publicly for a private channel without sharing the issue details.

Keep technical details out of public issues, discussions, pull requests and CI logs until disclosure is coordinated.

## What to include

- The affected package, release or commit, operating system and relevant runtime versions.
- The entry point, trust and permission settings, prerequisites, expected behavior and observed impact.
- A minimal reproduction using a disposable local workspace and synthetic data. Include only redacted logs or screenshots.
- A safe way to reach you and your preference for attribution.

Never send real provider keys, OAuth credentials, Remote invitations, private repository contents, session databases or unredacted environment files. Revoke any exposed credentials. Test only systems and data you are authorized to use.

### Details by component

| Component                 | Useful evidence                                                                                                                    |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| Agent or SDK              | Entry point, selected permission mode, trust decision, relevant tool rules and whether a hook or sandbox was active                |
| Remote, browser or mobile | Host implementation, client platform, local or proxied connection and whether the action came from a user control or an agent tool |
| MCP                       | Server implementation, transport, tool or resource name, exposure setting and the backend role without its credentials             |
| Installer or release      | Installation method, package name, version, platform and the source of the artifact                                                |

### Redact before sharing

Replace sensitive values consistently so the sequence stays readable. For Remote, remove the token fragment, credentials in query parameters and any QR code containing the invitation. For SDK or MCP traces, inspect tool arguments, returned content, headers and nested error messages. Check file paths and terminal scrollback in screenshots.

## Image and native runtime reports

For a decoder crash or unexpectedly high memory use, identify the input path (attachment, screenshot or MCP), file format, byte length, pixel dimensions and whether the image is animated. Include the host architecture and installation method. For Node, include the sharp and libvips versions if available. For Go, record the build target and cgo setting.

Use a synthetic input where possible. Describe the failure privately before sharing a file that can trigger it. Screenshots and original attachments may contain account details, location metadata or private workspace content. Redact or recreate them before sharing.

## Triage and disclosure

Maintainers assess the report, reproduce it privately and check related clients and both harnesses. They coordinate a fix, regression tests, release guidance and public disclosure with the reporter. Please allow time to prepare a fix before publishing details.

Include the exact affected version even if the issue occurs on an older release. If safe, check the latest release or `main` as well. The project targets the current codebase and does not guarantee backports.
