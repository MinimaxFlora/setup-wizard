# AGENTS.md

Instructions for AI agents working in this repository.

## What this project is

`setup-wizard` is the ZeroWrt terminal setup wizard: a Go program
(`cmd/zerowrt`, installed as `/usr/bin/zerowrt` plus a `ZeroWrt` symlink)
packaged by an OpenWrt `Makefile`. It offers basic settings, network
configuration, a plugin market, an acceleration-source picker, self-update,
and appearance settings, all through `uci`. The UI components and styling
are adapted from EasySB, the same author's project (attribution headers in
the adapted files). Read [docs/design.md](docs/design.md) before changing
behavior.

## Layout

- `cmd/zerowrt` — Cobra entry point, appearance/render flags, subcommands
  (including the hidden `rollback-watch`).
- `internal/domain` — pure validation (network plan, ports, netmask,
  version compare), no I/O; `internal/mirror` — acceleration-source
  allowlist and download URL wrapping; `internal/system` —
  uci/exec/download/arch/port helpers; `internal/features` — business
  logic (basic, network, rollback, plugins, update, feeds, connectivity).
- `internal/theme` + `internal/ui` + `internal/icons` — EasySB skins,
  UI kit components, and icon sets; `internal/tui` — the single
  full-screen App (navigation stack, menu/form/task/report screens) built
  on them. There is no separate legacy UI package; new screens go in
  `internal/tui`.
- `Makefile` — OpenWrt package definition; runtime dependency is
  `ca-bundle` only; build deps golang1.27/host, vendor/ for offline builds.
- `internal/*/*_test.go` — unit tests per package; extend with behavior
  changes.
- `README.md` + `README.zh-CN.md` / `README.zh-TW.md` / `README.ja.md` /
  `README.ko.md` — five-language user docs; keep all five in sync, fully
  translated, no English fallback.
- `docs/` — English design documentation.

## Hard rules

- Run every shell command that touches this tree with `umask 022`.
- QC must pass before anything is presented as done: `gofmt -l cmd
  internal` (empty), `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, linux amd64 + arm64 cross-compilation
  (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64|arm64 go build -mod=vendor
  ./cmd/zerowrt`), vendor consistency (`go mod tidy && go mod vendor`
  produces no diff in `go.mod`/`go.sum`/`vendor`), version consistency
  (`Makefile` `PKG_VERSION` equals the version in code), and
  `shellcheck scripts/*.sh`. Keep `vendor/` in sync via
  `go mod tidy && go mod vendor`.
- Comments: Clean Code style, one line, English, explaining **Why** not
  What; only for complex logic, compatibility quirks, risks, and decisions.
  Preserve license/security headers (including the EasySB attribution).
  Comment cleanups never change logic.
- Configuration changes go through `uci`, never by editing `/etc/config/*`
  directly (the rollback watcher restoring its own backups is the sole
  exception).
- Any change that can cut the user's connection must go through the
  network backup + detached (`setsid`) rollback watcher
  (`rollback-watch <generation>`) so the 120-second rollback stays armed
  even if the wizard exits or SSH drops; validate all input before the
  first `uci` write, and revert staged writes on failure.
- Preserve these invariants unless the task explicitly changes them:
  LAN addresses in CIDR list form (`add_list network.lan.ipaddr=<ip>/<prefix>`);
  PPPoE writes an explicit `wan6` on `@wan`; feed restore stays idempotent
  and keeps upstream lines; self-update requires a matching SHA-256 and
  keeps `zerowrt.bak`; plugin `.run` installers run only after SHA-256
  verification, whichever acceleration source served them.
- Never record or commit secrets (passwords, tokens, subscription URLs),
  including in tests, docs, and commit messages; secrets must not appear
  in error messages either.
- Do not push, trigger CI beyond the QC workflow, tag, or publish a release
  without the maintainer's explicit instruction for that step; pushing and
  releasing are separate gates.
- Report honestly what was verified and what was not (for example, real
  hardware vs. mocked tests). Never claim a fix is confirmed on a device
  when only local tests ran.
