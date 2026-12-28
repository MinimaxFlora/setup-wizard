# Standards

The maintenance, design, logic and code standards for this project, so any
agent or contributor can pick it up quickly and change it without breaking
the invariants users rely on. [AGENTS.md](../AGENTS.md) is the short form;
[design.md](design.md) describes the implementation. This document records
*why* things are done the way they are.

## Design standards

- **A TUI is a wizard, not a web page.** Flow is: choose mode → enter
  parameters → summary confirmation → apply immediately. Web-UI mechanisms
  (rollback countdowns, resident confirm-to-keep entries) do not belong
  here and must not be added.
- **Single-App asynchronous architecture.** One Bubble Tea model owns the
  navigation stack and form/task/report screens. Slow work runs as async
  commands off the UI goroutine; `View()` only renders memory and never
  executes commands or reads config.
- **Consistent keys everywhere.** ↑↓ select, Enter confirm, Esc back,
  `q` quit, `d` dark/light. The footer hint must always match the keys
  that actually work on the current screen.
- **Every terminal must stay readable:** ttyd, SSH, serial console, narrow
  windows, `NO_COLOR`, ASCII icon fallback. Icons and colour are never the
  only carrier of information; selected-row contrast must stay readable in
  every skin, dark and light.
- **Errors speak human language.** Tell the user what is wrong and how to
  fix it; never surface a raw backend error as the whole message.
- **Menu layout follows the setup journey.** Root: network settings,
  plugin market, basic settings, appearance. Network: port binding
  first (which cable is which), then the network guide (how the WAN
  side connects) — the two are separate pages with separate jobs and
  must never be merged into one wizard. Basic settings: language first
  (mirroring LuCI's System menu, so a user who cannot read the current
  language can fix that before anything else), then acceleration
  source, self-update, password, firmware, feeds, diagnostics, factory
  reset last. Appearance holds skins and icons only; dark/light lives
  solely on the footer `d` key. No function appears in two places.
- **Port binding is per-port and explicit (iKuai-style).** Every
  physical port is a row: name, link state (and speed when readable),
  current [LAN]/[WAN] role. ←/→/Enter/Space toggles that port in a
  staged assignment; promoting a port to WAN visibly demotes the old
  WAN to LAN; changed rows are marked `*`; Save/Cancel are explicit.
  Save validates at least one LAN, at most one WAN (all-LAN allowed
  for side-router wiring), single port LAN-only, then shows a change
  summary with the reconnect address before applying immediately.
- **Long tasks stay inside the frame.** Downloads, checksum checks and
  installer output stream line by line into the task card's log
  viewport; Esc cancels and kills the child process. The panel never
  suspends to the raw terminal (`tea.ExecProcess` is forbidden), and
  the conclusion plus log stay on screen until the user returns.

## Logic standards

- **Evidence before UCI writes.** Every setting maps to the official
  OpenWrt UCI form (LAN CIDR list form, PPPoE explicit `wan6` on `@wan`,
  side-router disabling dhcpv4/dhcpv6/ra, fw4 default zones, …). Check
  OpenWrt documentation/source first; do not change network logic by feel.
- **Validate fully, write once, apply immediately.** All input is validated
  before the first `uci` write, a summary confirmation states what will
  change and which address to reconnect at, staged writes are reverted on
  failure, and errors are never swallowed. No rollback timer of any kind:
  correctness is enforced inside the software.
- **Mode switches clean up residue.** DHCP/PPPoE/side-router transitions
  must remove the previous mode's leftovers (gateway/DNS, DHCP state,
  masq placement, `wan6` device) — the classic source of invisible bugs.
- **Recovery is one road: official defaults.** Restore default network
  configuration returns network/dhcp/firewall to the official OpenWrt
  default structure (LAN at ZeroWrt's factory 10.0.0.1/24). No
  "restore last configuration" — the previous state may itself be broken.
- **Configuration only through `uci`**, never by editing `/etc/config/*`
  directly.
- **Language follows LuCI.** The language list is LuCI's: the 42
  languages with `luci-i18n-base` packages on OpenWrt 25.12 plus
  built-in English. Priority: `--lang` flag, the user's saved wizard
  choice, `uci luci.main.lang` (`zh_cn` underscore form normalized),
  POSIX locale, then Simplified Chinese. The picker lives first in
  basic settings, offers "Follow LuCI (auto)" first, then native
  names with the current one checked; switching re-renders live and
  persists to the `zerowrt` UCI config. RTL languages (ar/fa/he)
  render in logical order without layout mirroring — terminals own
  bidi shaping; this limitation is stated, not hidden.
- **Verified downloads.** Anything downloaded and executed/installed is
  SHA-256-verified first, whichever acceleration source served it. A
  mirror is a transport, never a trust decision.

## Code standards

- **i18n is structural, not cosmetic.** All user-visible strings live
  in `internal/i18n/locales/<code>.json` embedded with `embed.FS`
  (zero new dependencies, vendor-offline friendly); code contains no
  hard-coded UI text. Tests assert every language file has the
  identical key set and placeholder signature as English and no empty
  values. en/zh-cn are hand-written; zh-tw/ja/ko are
  machine-translated then reviewed; the rest are machine-translated
  complete — coverage is reported honestly, never padded.
- **Layering:** `internal/domain` pure validation (no I/O),
  `internal/system` host facade (uci/exec/download/ports),
  `internal/features` business logic, `internal/tui` screens. The UI never
  touches UCI directly; business logic never depends on the UI. That is
  what makes the dangerous paths testable.
- **QC is the gate, all of it in CI:** `gofmt`, `go vet`, `staticcheck`,
  `go test ./...`, `go test -race ./...`, linux amd64+arm64
  cross-compilation, vendor consistency, Makefile/code version
  consistency, `shellcheck`. Nothing is presented as done or released
  while any of it is red.
- **Tests cover the dangerous paths** — the exact UCI write set of network
  apply and default-restore, mode-transition residue, download checksum
  enforcement, terminal/icon detection — and must not depend on the
  environment they run in (pin `TERM`/`LANG` where detection reads them;
  CI runs dumb/C-locale).
- **Comments explain Why, one line, English.** Preserve license and
  attribution headers.
- **Secrets never enter the repo**, logs, tests or error messages
  (passwords, tokens, subscription URLs). Diagnostics output is redacted
  by construction: it only reads named non-secret fields.

## Maintenance standards

- **One release: v1.0.0** (maintainer decision). Fixes and features
  are published by overwriting the v1.0.0 release assets
  (`gh release upload --clobber` path in the release workflow), never
  by stacking version tags. Record the full feature set in
  [CHANGELOG.md](../CHANGELOG.md) under v1.0.0.
- **Pushing and releasing are separate gates.** Code on `main` is not a
  release; the maintainer explicitly decides each push/tag/release step.
  Self-update follows the latest GitHub release and treats any
  different tag as the update to take.
- **Makefile and workflows are part of the product.** The OpenWrt
  `Makefile`, `.github/workflows/qc.yml` and `.github/workflows/release.yml`
  must stay complete and consistent (package version equals code version,
  release workflow re-runnable on the same tag).
- **Five READMEs stay in sync** (en/zh-CN/zh-TW/ja/ko), fully translated,
  no English fallback; design/standards docs change in the same commit as
  the behaviour they describe.
- **Plugin `.run` updates:** plugin packages live in the fixed `package`
  release with a `.sha256` beside every `.run`. Updating a plugin means
  repackaging its `.run`, regenerating the checksum, and replacing both
  assets; the wizard's checksum enforcement is never relaxed.
- **Licensing is settled:** setup-wizard is MIT; the EasySB UI components
  are the same author's (MinimaxFlora) own work, authorized for use here
  under MIT. Do not reopen this as an open question.
- **Real-hardware checklist before re-releasing v1.0.0:** mode switching
  (DHCP/PPPoE/side-router), port binding, restore default, each plugin
  install, acceleration-source speed on a domestic network, appearance
  persistence, diagnostics generation. Local mock tests never substitute
  for this; report honestly what was and was not verified on a device.
