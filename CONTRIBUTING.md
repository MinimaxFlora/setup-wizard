# Contributing to setup-wizard

Thanks for your interest in improving the ZeroWrt terminal setup wizard.
This document explains how to set up, what to check before opening a pull
request, and the conventions this repository follows.

## Repository layout

| Path | Purpose |
| --- | --- |
| `files/zerowrt` | The wizard itself: a single Bash script, installed as `/usr/bin/zerowrt` (with a `ZeroWrt` symlink) |
| `Makefile` | OpenWrt package definition (`setup-wizard`, `PKGARCH:=all`) |
| `tests/run.sh` | Self-contained test suite with mocked `uci`/`apk` |
| `docs/` | English design documentation, see [docs/design.md](docs/design.md) |
| `README*.md` | User documentation in five languages |

## Development setup

You need `bash`, [ShellCheck](https://www.shellcheck.net/), and
[shfmt](https://github.com/mvdan/sh). No router is required: the tests mock
`uci` and `apk` and drive the menus through numbered (non-TTY) input.

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git
cd setup-wizard
bash tests/run.sh
```

## Before you open a pull request

Run the same checks as CI (`.github/workflows/qc.yml`):

```sh
shellcheck -s bash files/zerowrt tests/run.sh
shfmt -d -i 0 files/zerowrt tests/run.sh   # -i 0 means tab indentation
bash tests/run.sh
```

All three must pass. If you change behavior, extend `tests/run.sh` so the new
behavior is covered — especially for anything that writes `uci` configuration.

## Code conventions

- **One script, no build step.** `files/zerowrt` must stay a single,
  self-contained Bash script that runs on a stock ZeroWrt system with only
  `bash`, `curl`, and `ca-bundle` guaranteed.
- **Tabs, formatted by shfmt.** Indentation is tabs (`shfmt -i 0`); do not
  hand-format around it.
- **Comments explain Why, not What.** One line, in English, only where the
  reasoning is not obvious from the code: complex logic, compatibility
  quirks, risks, and decisions. Keep license and security headers intact.
  Comment-only changes must never alter logic.
- **All configuration goes through `uci`.** Never edit `/etc/config/*`
  directly from a menu action; the only exception is the rollback watcher
  restoring its own backups.
- **Network changes must be rollback-safe.** Anything that can cut the user's
  connection goes through `backup_network` + `apply_network`, so the
  120-second automatic rollback stays armed. See
  [docs/design.md](docs/design.md#network-rollback).
- **Validate before writing.** Reject invalid IPs, netmasks, and empty
  credentials before the first `uci` write, so a typo never leaves a
  half-applied configuration.
- **Downloads are verified.** Self-update requires a matching SHA-256;
  plugin downloads verify whenever the upstream release ships a checksum.
  Do not weaken this.
- **No secrets in the repository.** Passwords, tokens, and subscription URLs
  never belong in code, tests, issues, or logs. Redact them from anything
  you paste.

## Documentation and translations

- `README.md` (English) is the source; `README.zh-CN.md`, `README.zh-TW.md`,
  `README.ja.md`, and `README.ko.md` are real translations of it. When you
  change user-facing behavior, update all five READMEs in the same pull
  request — no English fallback text left in a translated file.
- `docs/` is English-only and explains the design; update
  [docs/design.md](docs/design.md) when architecture, `uci` writes, rollback,
  or the update mechanism change.

## Pull requests

- Keep each pull request to one topic; batch related changes instead of
  stacking many small commits.
- Describe what changed, why, and how you tested it. For network changes,
  state explicitly how the rollback path was exercised.
- Fill in the pull request template checklist honestly — "not tested on real
  hardware" is a perfectly acceptable answer; claiming otherwise is not.

## Reporting bugs and requesting features

Use the [issue templates](https://github.com/MinimaxFlora/setup-wizard/issues/new/choose).
For bugs, include the wizard version (`zerowrt version`), firmware version,
architecture, the exact menu path, and what happened — with passwords and
subscription URLs removed. Security problems go through
[SECURITY.md](SECURITY.md), not a public issue.

## Code of conduct

Participation in this project is governed by the
[Code of Conduct](CODE_OF_CONDUCT.md).
