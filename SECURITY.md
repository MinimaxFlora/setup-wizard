# Security Policy

## Supported versions

Only the latest release of the wizard is supported with security fixes.
Because the script can update itself in place (main menu → script update),
please update before reporting an issue to check whether it is already fixed.

| Version | Supported |
| --- | --- |
| Latest release | ✅ |
| Older releases | ❌ |

## Reporting a vulnerability

Please **do not open a public issue** for a security problem.

Report it privately through GitHub's private vulnerability reporting:
**Security → Report a vulnerability** on this repository
(<https://github.com/MinimaxFlora/setup-wizard/security/advisories/new>).

Include as much of the following as you can:

- Wizard version (`zerowrt version`), firmware version, and architecture
- The menu path or subcommand involved
- Steps to reproduce, and the impact you believe it has
- Relevant output or logs, **with secrets removed** — PPPoE passwords, root
  passwords, tokens, and subscription URLs must never be included

You can expect an acknowledgement, an assessment of the report, and — for
confirmed issues — a fix in a new release, with credit in the release notes
unless you prefer to stay anonymous. Please give the maintainer a reasonable
window to ship a fix before disclosing publicly.

## Security model notes

The wizard runs as root on the router and, by design, can reset the root
password, factory-reset the device, rewrite network configuration through
`uci`, install packages with `apk`, and replace itself from a GitHub release.
That makes the following properties part of the security boundary:

- **Self-update is checksum-verified.** The new script is only installed when
  its SHA-256 matches the release `zerowrt.sha256`; a mismatch aborts the
  update and keeps the running version.
- **Plugin downloads are verified when upstream ships a checksum**, and are
  fetched over HTTPS from the upstream project's GitHub releases or from the
  signed ZeroWrt package feeds.
- **Network changes roll back automatically** after 120 seconds unless the
  user confirms them, so a bad change cannot permanently lock the owner out.
- **Passwords are never echoed** while typing, and the wizard never prints
  stored credentials back to the terminal or into logs.

Reports that a feature behaves as documented above are not vulnerabilities;
reports that one of these properties can be bypassed very much are.
