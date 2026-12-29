# Design

This document describes how the ZeroWrt terminal setup wizard is built: its
architecture, the `uci` changes behind every menu entry, the network
network apply path, the download acceleration sources, and the update
flows. It is the reference for changing behavior without breaking the
invariants users rely on.

## Overview

The wizard is a Go program (`cmd/zerowrt`, full-screen Bubble Tea TUI),
packaged by the OpenWrt `Makefile` in this repository as `zerotools`
(dependencies `ca-bundle`; build deps `golang1.27/host`, vendored modules).
The package installs it as `/usr/bin/zerowrt` with `/usr/bin/ZeroWrt` and `/usr/bin/z`
symlink, so both spellings start the same program. The current version is
1.0.0; fixes and features are published by overwriting the v1.0.0
release assets rather than stacking new tags (see
[docs/standards.md](standards.md)).

The UI is built from the UI components and styling of EasySB,
another project by the same author (MinimaxFlora); the adapted files carry
an attribution header (`Adapted from EasySB ..., same author`). The former
Catppuccin palette, Huh forms, and Glamour rendering are gone, and the
Charm dependencies moved to `charm.land` v2 (`bubbletea/v2`, `bubbles/v2`,
`lipgloss/v2`).

Design constraints, in priority order:

1. **Validate before writing, apply immediately.** There is no rollback
   timer; correctness is enforced inside the software — full validation
   before the first write, a summary confirmation, staged-write revert
   on failure (see [Network apply](#network-apply-and-restore-default)).
2. **All configuration through `uci`.** Menu actions never edit
   `/etc/config/*` directly, so the result is identical to what LuCI or a
   hand-written `uci` session would produce.
3. **One static binary.** Built per architecture from vendored Go modules,
   so the OpenWrt build needs no network access.
4. **Verified downloads.** Anything fetched from the network and executed
   or installed is checksum-verified; plugin installers and self-update
   refuse to proceed without a matching SHA-256, whichever acceleration
   source served the bytes.

## Architecture

The program is split into packages:

| Package | Contents |
| --- | --- |
| `cmd/zerowrt` | Cobra entry point, flags, and subcommands |
| `internal/i18n` | Embedded per-language string tables (43 LuCI languages), coded errors |
| `internal/domain` | Pure validation: network plan, ports, netmask, version comparison (no I/O) |
| `internal/mirror` | Acceleration-source allowlist, URL wrapping, latest-tag resolution |
| `internal/system` | `uci`/command execution, downloads, architecture, port enumeration, status probes |
| `internal/features` | Business logic: basic, network, restore, plugins, update, feeds, connectivity |
| `internal/theme` | EasySB skins and dark/light palettes |
| `internal/ui` | EasySB UI kit components (panels, tables, list rows) |
| `internal/icons` | EasySB icon sets (`symbols` / `ascii`) |
| `internal/tui` | The single full-screen App: navigation stack, menu/form/task/report screens |

### Menus and input

There is one App owning the whole terminal: a navigation stack of menus,
plus form, task (long-running operation with progress), and report
screens. The main menu offers, in order: Network settings, Plugin
market, Basic settings, and Appearance — the setup journey first,
cosmetics last. Network settings starts with the standalone per-port
LAN/WAN binding page, then the network guide; the two are separate
pages and never merged. Basic settings starts with Language, then
acceleration source, self-update, password, firmware, feeds,
diagnostics, and factory reset. Long tasks (plugin installs above
all) stream their log into the task card's viewport inside the frame;
the panel never suspends to the raw terminal.
Navigation is `↑`/`↓` (or `j`/`k`), Enter to confirm, `q`/Esc to go back,
and digit shortcuts. Long operations run as Bubble Tea commands, so the UI
never blocks.

### Appearance

Four skins — `jade` (default), `aurora`, `ember`, `graphite` — each with
dark and light palettes; by default dark/light follows the terminal. Two
icon sets: `symbols` (default) and `ascii` for terminals without the
glyphs. The Appearance menu switches skin and icons live; dark/light
is deliberately not a menu item — `d` flips it from any menu (shown in
the footer hints, after `q`), and the
choices persist in the `zerotools` UCI config alongside the acceleration
source. Icon detection treats xterm-family terminals (including LuCI
ttyd) as Symbols; `NO_COLOR` disables colour only and never downgrades
glyphs, and the ASCII fallback uses punctuation symbols, never letters.
At launch they can be set with flags `--skin`, `--theme`, `--icons` or the
environment variables `SETUP_WIZARD_SKIN`, `SETUP_WIZARD_THEME`,
`SETUP_WIZARD_ICONS`; `NO_COLOR` disables colors. Flags win over the
environment.

### Languages

Every user-visible string lives in `internal/i18n/locales/<code>.json`,
embedded with `embed.FS` — no new dependency, vendor-offline friendly,
one file per LuCI language code. The list is LuCI's: the 42 languages
with `luci-i18n-base` packages on OpenWrt 25.12 plus built-in English
(`ml`/`ur` have LuCI po files but no package, so they are not offered).
Priority: `--lang` flag, saved wizard choice, `uci luci.main.lang`
(the UCI underscore form `zh_cn` is normalized), POSIX locale, then
Simplified Chinese. Basic settings → Language offers "Follow LuCI
(auto)" first, then native names with the current one checked;
switching re-renders live and persists. Business logic returns coded
errors (`i18n.Errf`/`Wrap`) and the presentation layer formats them, so
no layer hard-codes UI text. Tests assert identical key sets and
placeholder signatures across all 43 files. RTL languages (ar/fa/he)
render in logical order without layout mirroring; terminal bidi
shaping is the terminal's job and this limit is documented, not hidden.

`--render --width <n> --height <n>` renders a single frame and exits, for
layout checks without a terminal. Without a TTY on stdin/stdout the wizard
does not start the TUI at all: it prints the status as plain text plus a
hint listing the subcommands to use instead.

### Subcommands

With no arguments the wizard is interactive. Non-interactive subcommands:

| Command | Behavior |
| --- | --- |
| `version` / `--version` / `-v` | Print `zerotools <version>` |
| `arch` | Print the plugin architecture tag: `x64` for `x86_64`, `arm64` for `aarch64*`; fails on anything else |
| `status` | Print firmware, LAN network, WAN protocol, architecture (raw and tag), wizard version |
| `help` / `--help` / `-h` | Print usage |

Note the two architecture spellings: `arch` prints the plugin tag
(`x64`/`arm64`), while self-update downloads the arch-matched apk.

### Environment overrides

Every external dependency can be redirected through the environment. This
is what makes the program testable off-device:

| Variable | Default | Purpose |
| --- | --- | --- |
| `ZW_UCI` | `uci` | UCI binary |
| `ZW_APK` | `apk` | Package manager binary |
| `ZW_OTA` | `/usr/bin/ota` | ZeroWrt firmware OTA tool |
| `ZW_ROOT` | *(empty)* | Prefix for `/etc/...` paths |
| `SETUP_WIZARD_SKIN` | `jade` | Skin: `jade`/`aurora`/`ember`/`graphite` |
| `SETUP_WIZARD_THEME` | *(follow terminal)* | `dark` or `light` |
| `SETUP_WIZARD_ICONS` | `symbols` | Icon set: `symbols` or `ascii` |
| `NO_COLOR` | *(unset)* | Disable ANSI colors |

Downloads are plain HTTPS from Go (`net/http`); there is no external
downloader to redirect.

## Acceleration sources

GitHub is unreachable from some networks the wizard targets, so plugin
downloads and script self-update can be routed through an acceleration
source (`internal/mirror`). The menu offers direct GitHub plus nine
sources: `gh-proxy.com`, `git.yylx.win`, `gh.acmsz.top`, `gh.jjj.gv.uy`,
`g.blfrp.cn`, `github.chenc.dev`, `g.z321.cc.cd`, `xsadwsd.kdns.fr`, and
`777.z321.cc.cd`. The list is taken from OpenClash's bundled CDN list
(`usr/share/openclash/res/cdn.list`) and every entry was verified against
a real release asset; entries that failed the probe are excluded.

Design points:

- **Allowlist, persisted by ID.** The choice is stored through `uci` as
  `zerotools.settings.mirror` in `/etc/config/zerotools`, and only the source
  ID is stored. A tampered config therefore cannot redirect downloads to
  an arbitrary host; an unknown ID falls back to direct.
- **Prefix wrapping.** A source prepends its `https://<host>/` prefix to
  the original `https://github.com/...` URL. Non-GitHub URLs and the
  direct source pass through unchanged.
- **Verification unchanged.** The `.sha256` check runs on the downloaded
  bytes exactly as with a direct download; a mirror can at worst serve
  bytes that fail verification, which aborts the install/update.
- **Latest-tag resolution.** Mirrors cannot proxy `api.github.com`, so on
  a mirror route the tag is resolved by following the
  `/releases/latest` redirect by hand and parsing the `Location` header;
  the API is the fallback (and the first choice on a direct route).

## Configuration through uci

Every action validates its input **before** the first `uci` write, so a
typo cannot leave a half-applied configuration. Network changes are
validated as one plan (`internal/domain.NetworkPlan`) and applied as one
staged transaction: writes are collected, and on the first failure the
staged delta is reverted (`uci revert`) before anything is committed.
Error messages redact secrets — in particular the PPPoE password never
appears in an error, even when the failing write is the password write
itself.

### Port recognition

Physical ports are enumerated from `/sys/class/net`, recognizing both DSA
names (`lan1`–`lan4`, `wan`, `sfp-lan`, and similar) and `eth*`/`en*`
names. VLAN sub-interfaces, bridges, and other virtual interfaces are
excluded, so only real sockets can be bound. The chosen WAN port (or
`none` for a side-router) is removed from the LAN set; at least one LAN
port must remain.

Two topologies abort the apply with a clear message rather than guessing:
no bridge device section named `br-lan` in `uci show network`, or any
`bridge-vlan` section present (port binding in that topology belongs in
LuCI). The LAN and WAN firewall zones are likewise located by name and
must exist.

### LAN addressing

- The IPv4 address and prefix are validated in `internal/domain`: the
  gateway, when given, must be in the same subnet as the LAN address;
  `/0` and `/32` prefixes are rejected; when the user does not change the
  prefix, the existing one is kept.
- The address is written in CIDR list form: delete
  `network.lan.ipaddr`/`netmask`, then
  `uci add_list network.lan.ipaddr=<ip>/<prefix>`. A bare address would be
  read as `/32` on OpenWrt 25.12 and lock the user out.
- `network.lan.device=br-lan` and `network.lan.proto=static` are pinned.

### WAN modes

All three modes write the full state for that mode and clean up the
previous mode's leftovers, so switching DHCP ↔ PPPoE ↔ side-router never
strands stale settings:

- **DHCP** (main router): `network.wan.proto=dhcp`, WAN device set, PPPoE
  credentials and LAN gateway/DNS deleted, LAN DHCP service restored
  (`dhcpv4`/`dhcpv6`/`ra` back to `server`, `ignore`/`ndp` deleted), NAT
  masquerade on the WAN zone (off on LAN), and `wan6` as DHCPv6 on
  `@wan`. A `lan → wan` firewall forwarding is added if missing.
- **PPPoE** (main router): as DHCP, plus username/password (required,
  password read without echo) and an explicit IPv6 setup —
  `network.wan.ipv6=1`, `network.wan6.proto=dhcpv6`,
  `network.wan6.device=@wan` — because the automatic `wan6` conflicts
  with the dial-up interface.
- **Side-router (bypass/gateway) mode**: `network.lan.gateway` is the main
  router, `network.lan.dns` defaults to the gateway, WAN is
  `proto=none` with device and credentials deleted, `wan6` is `none`, and
  `network.lan.ip6assign` is deleted. Local address services are fully
  off: `dhcp.lan.dhcpv6=disabled`, `ra=disabled`, `ndp=disabled` (setting
  only `dhcp.lan.ignore=1` would stop dnsmasq but odhcpd would keep
  sending RA/DHCPv6), and `dhcp.@dnsmasq[0].filter_aaaa=1` completes the
  IPv6-off set (the main-router guide and default restore clear it).
  The form prefills the detected default gateway (falling back to the
  current LAN address) and suggests the next address (`.2`) when the LAN
  address would clash with the gateway; DNS prefills the gateway and is
  user-editable. For DHCPv4 there are two sub-cases:
  - *Main router serves DHCP* (default): `dhcp.lan.ignore=1`,
    `dhcpv4=disabled`. Clients must then receive the side-router's IP as
    gateway and DNS — set on the clients, or handed out by the main
    router's DHCP — or their traffic bypasses the side-router.
  - *This device serves DHCP*: `dhcpv4=server` with `dhcp_option` `3,<LAN
    IP>` and `6,<LAN IP>` so clients get this device as gateway/DNS. The
    main router's DHCP must be off, or the two servers race.
  - Firewall `masq` (IP masquerading) defaults on for the LAN zone,
    because one-arm bypass traffic leaves through the LAN.

### IPv6 toggle

The toggle moves all three LuCI locations together. On:
`network.wan.ipv6=1`, `network.wan6.proto=dhcpv6`,
`network.wan6.device=@wan`, `network.lan.ip6assign=60`,
`dhcp.lan.dhcpv6=server`, `dhcp.lan.ra=server`, and
`dhcp.@dnsmasq[0].filter_aaaa=0`. Off: the mirror image (`ipv6=0`,
`wan6.proto=none`, both LAN services `disabled`, `filter_aaaa=1`), with
`ip6assign` deleted — LuCI's "disabled" assignment length is the empty
value, i.e. no option. Enabling is refused in side-router mode
(`wan.proto=none`): a side-router must not advertise itself. Disabling
there applies the same IPv6-off set. The main-router guide and default restore also clear
`filter_aaaa=0` so no IPv6-off residue survives a mode switch. It commits
`network` and `dhcp` (reverting staged writes on failure), then reloads
`network` and restarts `odhcpd` and `dnsmasq` (the filter is baked into
the generated dnsmasq config; dnsmasq holds no LAN address). It must never restart the whole network service: that tears
down `br-lan`/`lo` while netifd rebuilds and kills the user's LuCI/ttyd
session for a WAN6-only change (real-device incident, 2026-12-29).
Reload is the LuCI/ucitrack mechanism; netifd reconciles only changed
interfaces, so LAN IPv4 and the current session stay up.

### Basic settings

- **Reset root password**: reads the new password twice without echo,
  rejects empty/mismatched input, and pipes it to `passwd root` (BusyBox
  `passwd` reads the password twice from stdin when piped).
- **Factory reset**: two confirmations, then `firstboot -y && reboot`. The
  LAN address returns to the ZeroWrt default `10.0.0.1`.
- **Network diagnostics** is read-only and streams in-frame: WAN mode,
  gateway/external ping, DNS lookup, HTTPS probe, IPv6 state, with fix
  hints (PPPoE credentials, unreliable DNS) instead of early exit.
- **Capture logs** writes logread/dmesg/interfaces/routes and
  network/dhcp/firewall UCI to `/tmp/zerotools-logs.txt` (0600) with
  passwords redacted; never to `/www` (unauthenticated download).
- **Package feeds**: mirror switch rewrites only OpenWrt release lines
  in `distfeeds.list` (allowlisted hosts; domestic mirrors nest under
  `/openwrt`, official serves `/releases`), keeps ZeroWrt plugin lines,
  verifies with `apk update` and restores the previous file on failure.
  Plugin-feed restore stays as the separate recovery entry.
- **ttyd terminal**: enable/disable and port via UCI, restarting only
  ttyd. No passwordless-root option is offered (CatTools' toggle is a
  root-shell backdoor on port 7681).
- **HTTPS certificate**: imports `/tmp/cert.zip` (uploaded via SCP/LuCI)
  by basename allowlist (no extraction by entry name, so traversal
  cannot escape), validates PEM and cert/key pairing, backs up the
  previous pair and writes the key 0600. ZeroWrt serves LuCI via nginx:
  the pair lands in `/etc/nginx/conf.d/_lan.crt/.key`, UCI
  `nginx._lan.ssl_certificate(_key)` is set, `uci_manage_ssl` is removed
  so nginx-util cannot regenerate a self-signed pair over it, and
  `443 ssl` is added to `listen` while port 80 stays (a bad cert can
  never lock the user out). Stock uhttpd systems use
  `/etc/uhttpd.crt/.key` with `uhttpd.main.cert/key`. The web server is
  restarted and the backup restored on failure.

## Network apply and restore default

Maintainer decision: everything applies immediately, with no rollback
timer of any kind — no watcher process, no confirm-to-keep entry, no
countdown. Correctness is enforced inside the software instead:

1. The plan is fully validated before anything is written: parameters,
   subnet relationships, port existence, at least one LAN port, bridge
   topology (`br-lan` must exist; bridge-vlan is refused, never guessed).
2. The summary confirmation states exactly what will change and which
   LAN address to reconnect at.
3. The `uci` writes are staged through one transaction helper; any
   failure reverts the staged delta and aborts with nothing committed.
   Errors are never swallowed.
4. `network`, `dhcp`, and `firewall` are committed; `network` and
   `firewall` reload (never restart — a full network restart drops
   `br-lan` and the user's session), `dnsmasq` and `odhcpd` restart.

Port binding is a standalone menu entry listing every physical port
with its role and link state (exclusive assignment, all-LAN explicit),
following iStoreOS quickstart's separate interface page; the guide's
side-router form pre-fills gateway/DNS and a `.2` LAN suggestion from
the detected upstream, like quickstart's auto-fill, and the DHCP pool
is recalculated for the LAN prefix.

If a configuration is messed up, the recovery path is **Restore
default network configuration**: it returns `network`/`dhcp`/`firewall`
to the official OpenWrt default structure, kept in the program as an
explicit, testable definition (`officialDefault` in
`internal/features/restore.go`): br-lan bridge with the default port
binding, LAN static with `ip6assign 60`, WAN DHCP, WAN6 DHCPv6 on
`@wan`, no PPPoE/bypass residue, LAN `dhcpv4`/`dhcpv6`/`ra` server
with pool start 100 / limit 150 / leasetime 12h, `dhcp.wan` ignored,
and fw4's shipped defaults (input/forward DROP, output ACCEPT,
synflood and drop_invalid on), lan zone ACCEPT-all, wan zone
DROP-in/forward with `masq` and `mtu_fix`, and the `lan → wan`
forwarding. The one deviation from upstream is the LAN address:
ZeroWrt's factory `10.0.0.1/24` instead of `192.168.1.1/24`, matching
a firmware reset on this device. It is not a factory reset: plugins,
mirror, and appearance are untouched. There is deliberately no
"restore last configuration" — the previous state may itself be
broken; the official default is the one known-good target.

## Plugin feeds

Restoring feeds rebuilds `/etc/apk/repositories.d/distfeeds.list`:

- The architecture comes from `/etc/apk/arch`; the kernel version from the
  `kernel=` line of `/etc/apk/world`, so the kmod feed always matches the
  running kernel.
- Existing lines are kept except stale ZeroWrt feed lines
  (`tatalvpai.vip`) and `/targets/` lines, which are dropped — re-running
  therefore produces exactly the same file (idempotent) and upstream feeds
  survive.
- Three lines are appended:
  `https://kmod.tatalvpai.vip/<kernel-version>/packages.adb`,
  `https://opkg.tatalvpai.vip/openwrt-25.12/<arch>/packages.adb`, and
  `https://package.tatalvpai.vip/openwrt-25.12/<arch>/packages.adb`.
- The new file is written to `distfeeds.list.new` and moved into place, then
  `apk update` refreshes the index.

## Plugin market

The market offers AdGuardHome, OpenClash, Nikki, PassWall, PassWall2,
Advanced uninstall, iStore (arch-generic `luci-app-store.run`), and
QuickStart (`luci-app-quickstart-x86_64.run`, x86_64 only: on other
architectures the entry is shown with an unsupported note and cannot
install; `AssetFor` refuses before any download). Post-install
verification is `apk info -e luci-app-<id>` for every plugin. (OpenBox is not offered: it is closed-source and
not distributed.) Every plugin follows the same flow:

0. Check overlay free space (statfs Bavail on `/overlay`, falling back to `/`) against the plugin's `NeedMiB` estimate (about 3x the largest `.run` asset, floored at 8 MiB for feed dependencies); insufficient space refuses before any download, stating needed vs free MiB. A probe failure does not block the install.
1. Download `<asset>.run` and `<asset>.run.sha256` from this repository's
   fixed `package` release, through the selected acceleration source.
2. Verify the SHA-256. A missing checksum file or a mismatch aborts before
   anything runs.
3. After user confirmation, run the verified `.run` installer (the TUI
   suspends while it runs).

Nothing is installed from a third-party release and nothing closed-source
is bundled; the fixed `package` release is the single distribution point,
so what runs on the router is exactly what this repository published.

## Update mechanisms

There are two distinct updates; do not conflate them.

### Firmware update

Delegated entirely to luci-app-ota (`$ZW_OTA`, default `/usr/bin/ota`),
the OTA backend of the OpenWrt-Action firmware. Every subcommand prints
one JSON object; `ok:false` exits non-zero with `code`/`msg`, which the
wizard surfaces verbatim. `ota check` reports `check.newer` plus local and
remote versions. After user confirmation the wizard runs `ota download`
(background worker), polls `ota status` until `state` is `downloaded`
(aborting on `failed`), and only then `ota apply --keep 1`. If the OTA
tool is missing, the wizard says so and does nothing.

### Script self-update

The self-update action updates the wizard itself from this repository's
GitHub releases, through the selected acceleration source:

1. Resolve the latest tag (GitHub API on a direct route, redirect parsing
   through a mirror; see Acceleration sources). If it is not newer than
   the running version, report "already latest" and stop.
2. After confirmation, download the architecture's apk asset —
   `zerotools_<version>-r1_x86_64.apk`, `..._aarch64_generic.apk` or
   `..._aarch64_cortex-a53.apk` — **and** `sha256sums`. The checksum is
   mandatory: a missing entry or a mismatch aborts the update with the
   running version untouched.
3. Install with `apk add --allow-untrusted`; apk keeps the previous
   version installed if the install fails.

Releases publish only apk/ipk packages for the three architectures plus
`sha256sums` covering all of them — no bare binaries.

## Testing and QC

`go test ./...` needs no router. Coverage by package:

- `internal/domain` — plan validation (gateway subnet, prefix bounds,
  mode requirements), port validation, netmask conversion, version
  comparison.
- `internal/mirror` — URL wrapping per source, latest-tag resolution via
  redirect.
- `internal/system` — architecture mapping, port-name recognition,
  `uci show` section lookup, forwarding detection, secret redaction,
  SHA-256 verification.
- `internal/features` — the exact staged `uci` writes for DHCP, PPPoE
  (including bypass-leftover cleanup), and bypass mode; failure revert
  and password redaction; refusal on missing `br-lan` / `bridge-vlan`;
  official-default restore write set; feed-restore idempotence;
  firmware-check output parsing.
- `internal/theme`, `internal/icons`, `internal/ui`, `internal/tui` —
  skin completeness and identity, glyph widths, table layout, snapshot
  fitting, navigation/quit, form validation keeping the form open.

CI (`.github/workflows/qc.yml`) runs, on every push and pull request:
gofmt, `go vet`, staticcheck, `go test -race ./...`, linux amd64 and
arm64 cross-compilation from `vendor/`, vendor consistency
(`go mod tidy && go mod vendor` must produce no diff), version consistency
(the `Makefile` `PKG_VERSION` must equal the version in code), and
no shell scripts are used; build tooling is Go (`tools/build-packages`).

Mocked tests prove the `uci` writes and control flow; they do not prove
behavior on real hardware. Changes to network actions should additionally
be exercised on a device (or at least a VM) before release: apply each
mode, port binding, and the official-default restore, and reconnect at
the address the summary screen stated.

## Invariants

Preserve these unless a change explicitly sets out to change them:

- LAN addresses in CIDR list form
  (`add_list network.lan.ipaddr=<ip>/<prefix>`), never a bare address.
- PPPoE writes an explicit `wan6` on `@wan`.
- Feed restore is idempotent and keeps upstream lines.
- Self-update installs the arch-matched apk only after SHA-256 verification;
  plugin installers likewise run only after checksum verification.
- All input is validated before the first `uci` write; staged writes are
  reverted on failure.
- Configuration changes go through `uci` only, apply immediately, and
  never arm a rollback timer.
- Secrets never appear in error messages, logs, docs, or tests.

## Extending the wizard

- Put pure validation in `internal/domain`, business logic in
  `internal/features`, and wire the menu/form/task screens in
  `internal/tui`, reusing the EasySB components in `internal/ui`,
  `internal/theme`, and `internal/icons`.
- Validate all input before the first `uci` write; anything that can cut
  connectivity needs a summary confirmation stating the reconnect address.
- Verify downloads; never execute a fetched file that failed verification.
- Add a test for the new `uci` writes, and update all five READMEs
  plus this document in the same change.
- Comments: one line, English, explaining Why — not What.
