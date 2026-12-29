# AGENTS.md

Instructions for AI agents working in this repository.

## What this project is

`zerotools` is the ZeroWrt terminal setup wizard: a Go program
(`cmd/zerowrt`, installed as `/usr/bin/zerowrt` plus `ZeroWrt` and `z` symlinks)
packaged by an OpenWrt `Makefile`. The root menu is network settings,
plugin market, basic settings (language first, then acceleration source,
self-update, password, firmware, package feeds, diagnostics, log capture,
ttyd, HTTPS certificate, factory reset), and
appearance; configuration changes go through `uci`. The UI components and styling
are adapted from EasySB, the same author's project (attribution headers in
the adapted files; both projects are the maintainer MinimaxFlora's own and
the licensing decision is settled: MIT here, EasySB components authorized
by the author). Read [docs/design.md](docs/design.md) and
[docs/standards.md](docs/standards.md) before changing behavior.

## Layout

- `cmd/zerowrt` — Cobra entry point, appearance/render flags, subcommands
.
- `internal/i18n` — every user-visible string in embedded per-language
  JSON (`locales/<luci-code>.json`, 43 LuCI languages); no hard-coded UI
  text anywhere else. Business logic returns coded errors
  (`i18n.Errf`/`Wrap`), the presentation layer formats them.
- `internal/domain` — pure validation (network plan, ports, netmask,
  version compare), no I/O; `internal/mirror` — acceleration-source
  allowlist and download URL wrapping; `internal/system` —
  uci/exec/download/arch/port helpers; `internal/features` — business
  logic (basic, network, restore, plugins, update, feeds, connectivity).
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
- `tools/build-packages` — Go release packager (apk/ipk); the project
  uses Go only, no shell scripts.
- `docs/` — English design documentation.

## Hard rules

- Run every shell command that touches this tree with `umask 022`.
- QC must pass before anything is presented as done: `gofmt -l cmd
  internal` (empty), `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, linux amd64 + arm64 cross-compilation
  (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64|arm64 go build -mod=vendor
  ./cmd/zerowrt`), vendor consistency (`go mod tidy && go mod vendor`
  produces no diff in `go.mod`/`go.sum`/`vendor`), version consistency
  (`Makefile` `PKG_VERSION` equals the version in code). Keep `vendor/`
  in sync via `go mod tidy && go mod vendor`.
- Comments: Clean Code style, one line, English, explaining **Why** not
  What; only for complex logic, compatibility quirks, risks, and decisions.
  Preserve license/security headers (including the EasySB attribution).
  Comment cleanups never change logic.
- Configuration changes go through `uci`, never by editing `/etc/config/*`
  directly.
- Maintainer decision: everything applies immediately, with no rollback
  timer of any kind — no watcher, no confirm-to-keep entry. Correctness
  is enforced inside the software instead: validate all input (parameters,
  subnets, port existence, at least one LAN port) before the first `uci`
  write, show a summary confirmation stating what will change and which
  address to reconnect at, revert staged writes on failure, and never
  swallow errors. If a configuration is messed up, the recovery path is
  **Restore default network configuration**, which returns
  network/dhcp/firewall to the official OpenWrt default structure (LAN at
  ZeroWrt's factory 10.0.0.1/24). There is deliberately no "restore last
  configuration": the previous state may itself be broken.
- Preserve these invariants unless the task explicitly changes them:
  LAN addresses in CIDR list form (`add_list network.lan.ipaddr=<ip>/<prefix>`);
  PPPoE writes an explicit `wan6` on `@wan`; feed restore stays idempotent
  and keeps upstream lines; self-update installs the arch-matched release apk only after
  SHA-256 verification against `sha256sums`; plugin `.run` installers run only after SHA-256
  verification, whichever acceleration source served them.
- Never record or commit secrets (passwords, tokens, subscription URLs),
  including in tests, docs, and commit messages; secrets must not appear
  in error messages either.
- Single-release policy (maintainer decision): the version stays 1.0.0;
  fixes and features are published by overwriting the v1.0.0 release
  assets, not by stacking new version tags. Code `Version`, `Makefile`
  `PKG_VERSION`, README/docs/CHANGELOG must all say 1.0.0; record the
  full feature set in CHANGELOG.md under v1.0.0.
- Menu layout is deliberate and must not drift: root = network, plugins,
  basic, appearance; network starts with the standalone per-port
  LAN/WAN binding page, then the network guide (never mixed together);
  basic settings starts with language (follow-LuCI first, then native
  names); dark/light lives only on the footer `d` key, never as a
  duplicate menu item; no entry appears in two places.
- Long tasks never leave the TUI frame: plugin installs show one
  download progress bar plus stage status in the task card (raw installer
  output is kept only to extract error lines on failure; Esc cancels and
  kills the child); no `tea.ExecProcess` suspension. Never rewrite LuCI
  controller/menu files by deleting lines — a deleted parent entry()
  crashed LuCI on a real device; neutralise in place or abort the rewrite.
- Do not push, trigger CI beyond the QC workflow, tag, or publish a release
  without the maintainer's explicit instruction for that step; pushing and
  releasing are separate gates.
- Report honestly what was verified and what was not (for example, real
  hardware vs. mocked tests). Never claim a fix is confirmed on a device
  when only local tests ran.
