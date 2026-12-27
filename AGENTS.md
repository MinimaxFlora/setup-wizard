# AGENTS.md

Instructions for AI agents working in this repository.

## What this project is

`setup-wizard` is the ZeroWrt terminal setup wizard: a Go program
(`cmd/zerowrt`, installed as `/usr/bin/zerowrt` plus a `ZeroWrt` symlink)
packaged by an OpenWrt `Makefile`. It offers basic settings, network
configuration, a plugin market, and self-update, all through `uci`. Read
[docs/design.md](docs/design.md) before changing behavior.

## Layout

- `cmd/zerowrt` — Cobra entry point and subcommands.
- `internal/system` — uci/exec/download/arch helpers; `internal/features`
  — business logic; `internal/ui` — Bubble Tea/Lip Gloss/Huh TUI.
- `Makefile` — OpenWrt package definition; runtime dependency is
  `ca-bundle` only; build deps golang1.27/host, vendor/ for offline builds.
- `internal/features/*_test.go` — unit tests; extend with behavior changes.
- `README.md` + `README.zh-CN.md` / `README.zh-TW.md` / `README.ja.md` /
  `README.ko.md` — five-language user docs; keep all five in sync, fully
  translated, no English fallback.
- `docs/` — English design documentation.

## Hard rules

- Run every shell command that touches this tree with `umask 022`.
- Format with `gofmt`, lint with `go vet ./...`, and `go test ./...`
  must pass before anything is presented as done. Keep `vendor/` in sync
  via `go mod tidy && go mod vendor`.
- Comments: Clean Code style, one line, English, explaining **Why** not
  What; only for complex logic, compatibility quirks, risks, and decisions.
  Preserve license/security headers. Comment cleanups never change logic.
- Configuration changes go through `uci`, never by editing `/etc/config/*`
  directly (the rollback watcher restoring its own backups is the sole
  exception).
- Any change that can cut the user's connection must go through
  `backup_network` + `apply_network` so the 120-second rollback stays
  armed; validate all input before the first `uci` write.
- Preserve these invariants unless the task explicitly changes them:
  LAN addresses in CIDR list form (`add_list network.lan.ipaddr=<ip>/<prefix>`);
  PPPoE writes an explicit `wan6` on `@wan`; feed restore stays idempotent
  and keeps upstream lines; self-update requires a matching SHA-256 and
  keeps `zerowrt.bak`.
- Never record or commit secrets (passwords, tokens, subscription URLs),
  including in tests, docs, and commit messages.
- Do not push, trigger CI beyond the QC workflow, tag, or publish a release
  without the maintainer's explicit instruction for that step; pushing and
  releasing are separate gates.
- Report honestly what was verified and what was not (for example, real
  hardware vs. mocked tests). Never claim a fix is confirmed on a device
  when only local tests ran.
