# zerotools

**English** | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

The ZeroWrt terminal setup wizard: an interactive, full-screen TUI for
first-run configuration of a ZeroWrt router, without opening LuCI. Run
`zerowrt` (or `ZeroWrt`, or just `z`) in a terminal and configure the basics, the
network, plugins, and appearance — every configuration change goes
through `uci`. Version 1.0.0 uses the UI components and styling of
EasySB, a project by the same author (MinimaxFlora), and speaks all 43
LuCI interface languages, following LuCI's language automatically.

## Features

The main menu has four entries, in setup order: **Network settings**,
**Plugin market**, **Basic settings**, and **Appearance**.

### Basic settings

- **Language** — first entry, like LuCI's System menu. "Follow LuCI
  (auto)" plus all 43 LuCI languages by their native names; switching
  re-renders immediately and persists. By default the wizard follows
  `uci luci.main.lang`.
- **Acceleration source** and **Wizard update** — see below.
- **Diagnostics** — redacted report at `/tmp/zerotools-diagnostics.txt`.

- **Reset root password** — entered twice, never echoed.
- **Factory reset** — double confirmation, then `firstboot -y` and reboot;
  the LAN address returns to `10.0.0.1`.
- **Firmware update check** — delegates to the ZeroWrt OTA tool
  (`/usr/bin/ota`): check, download, then flash keeping the configuration.
- **Restore plugin feeds** — rewrites the ZeroWrt `apk` feeds
  (`kmod.tatalvpai.vip` keyed by the running kernel version,
  `opkg.tatalvpai.vip`, `package.tatalvpai.vip`), keeps upstream feed lines,
  is idempotent on re-runs, and refreshes the package index.

### Network settings

- **LAN** — IP address, netmask, and optional gateway (leave empty in
  main-router mode). The address is written in CIDR list form, as OpenWrt
  25.12 expects. The gateway must be in the same subnet as the LAN address;
  `/0` and `/32` prefixes are rejected, and the existing prefix is kept
  when you do not change it.
- **Port assignment** — pick which physical port is WAN (or `none` for a
  side-router); the rest join the `br-lan` bridge. At least one LAN port is
  always kept. DSA names (`lan1`–`lan4`, `wan`, `sfp-lan`, and similar) and
  `eth*`/`en*` names are recognized; VLAN, bridge, and other virtual
  interfaces are excluded. If no `br-lan` bridge device is found, or a
  `bridge-vlan` topology is present, the wizard stops with a clear message
  instead of guessing.
- **WAN mode** — DHCP, PPPoE (with an explicit `wan6` on `@wan` so IPv6
  works over the dial-up link), or side-router/gateway mode. Switching
  between DHCP, PPPoE, and side-router mode cleans up the previous mode's
  leftovers, and the PPPoE password never appears in error messages. If a
  `uci` write fails, the staged changes are reverted.
- **Side-router details** — LAN gateway + DNS, no WAN, and local
  DHCPv4/DHCPv6/RA/NDP plus `ip6assign` fully switched off, so the main
  router stays the only address authority. Clients must then get the
  side-router's IP as their gateway and DNS — either set on the clients
  themselves or handed out by the main router's DHCP. If you instead keep
  this device's own DHCP service, it hands clients this device as gateway
  and DNS, and the main router's DHCP must be switched off to avoid
  conflicts.
- **IPv6 toggle** — `wan6` DHCPv6, LAN prefix assignment (`ip6assign`), RA/DHCPv6 server, and the DNS AAAA filter, on or off together.
- **Network diagnostics** — WAN mode, gateway, internet, DNS, HTTPS and
  IPv6 state with fix hints, streamed in-frame.
- **Package feeds** — switch the apk OpenWrt mirror (official/SJTU/USTC/
  TUNA/Aliyun, verified with `apk update`, rolled back on failure) or
  restore the ZeroWrt plugin feeds.
- **Capture logs** — redacted system/network logs saved to
  `/tmp/zerotools-logs.txt` for feedback.
- **ttyd terminal** — enable/disable and port; **HTTPS certificate** —
  import a cert+key ZIP from `/tmp/cert.zip` for LuCI (pair-validated,
  previous pair backed up).

Everything applies **immediately** — there is no rollback timer on any
setting. Correctness is enforced before anything is written: parameters,
subnets and ports are fully validated, the summary screen states exactly
what will change and which address to reconnect at, and a failed write
reverts the staged delta so nothing half-applies. If a configuration is
messed up, **Restore default network configuration** returns
`network`/`dhcp`/`firewall` to the official OpenWrt default structure
(LAN at ZeroWrt's factory `10.0.0.1/24`, default port binding, WAN DHCP,
WAN6 DHCPv6, LAN DHCP/DHCPv6/RA on, fw4 default zones and forwarding)
without a factory reset; there is deliberately no "restore last
configuration", because the previous state may itself be broken.
**Port binding** is the first network entry and its own page
(iKuai-style): every physical port is a row with link state/speed and
its [LAN]/[WAN] role; ←/→/Enter toggles a port in a staged assignment
(changed rows marked `*`), with explicit Save/Cancel, validation (at
least one LAN, at most one WAN, all-LAN allowed, single port LAN-only)
and a change summary before applying. The network guide runs on the
already-bound WAN port and never asks about ports.

### Plugin market

- **AdGuardHome** — DNS ad filtering.
- **OpenClash** — Clash proxy client.
- **Nikki** — Mihomo proxy client.
- **PassWall** — multi-protocol proxy client.
- **PassWall2** — the second generation of PassWall.
- **Advanced uninstall** — deep removal of plugins and their leftovers.
- **iStore** — app store (all architectures).
- **QuickStart** — home dashboard (x86_64 only; shown but not installable on other architectures).

Every plugin is downloaded as a `.run` installer plus its `.sha256` file
from this repository's fixed `package` release, through the selected
acceleration source. The installer runs only after the SHA-256 checksum
verifies. Before downloading, overlay free space is checked against the plugin's estimated need (about 3x the installer size); if it cannot fit, nothing is downloaded and the needed/free MiB are shown. Downloads show one progress bar (percent, size, rate) and
installs show a clean status inside the TUI frame — the panel never exits
to the raw terminal; failures show the extracted error lines, and Esc
cancels and kills the installer.

### Acceleration source (in Basic settings)

Choose how GitHub downloads are routed: direct GitHub, or one of nine
acceleration sources — `gh-proxy.com`, `git.yylx.win`, `gh.acmsz.top`,
`gh.jjj.gv.uy`, `g.blfrp.cn`, `github.chenc.dev`, `g.z321.cc.cd`,
`xsadwsd.kdns.fr`, and `777.z321.cc.cd`. The list comes from OpenClash's
bundled CDN list and each entry was verified against a real download. The
choice is persisted through `uci` in `/etc/config/zerotools` and applies to
plugin downloads and script updates; SHA-256 verification is unchanged
whichever source you pick.

### Wizard update (in Basic settings)

Checks this repository's latest GitHub release, downloads the apk package
for your architecture (`x86_64`, `aarch64_generic` or
`aarch64_cortex-a53`) through the selected acceleration source, verifies
it against `sha256sums` (mandatory — the update aborts on mismatch), and
installs it with `apk add`; a failed install keeps the previous version.

### Appearance

Four skins — `jade` (default), `aurora`, `ember`, and `graphite` — and
two icon sets, `symbols` and `ascii`, switched from the Appearance
menu. Dark/light follows the terminal by default and flips with the
`d` key shown in the footer hints (it is deliberately not a menu
item). Skin, dark/light, icon and language choices persist in the
`zerotools` UCI config.

## Requirements

- ZeroWrt / OpenWrt 25.12 with `apk` package management
- `ca-bundle` (declared as package dependency); Go binary, no shell runtime needed
- Root shell access
- `x86_64` or `aarch64` (the Go binary is built per architecture)

## Installation

As an OpenWrt package (recommended), add this repository to your build tree
and select **Utilities → zerotools** in `menuconfig`, or build it
directly:

```sh
git clone https://github.com/MinimaxFlora/zerotools.git package/zerotools
make package/zerotools/compile V=s
```

The package installs `/usr/bin/zerowrt` plus `ZeroWrt` and `z` symlinks.

Alternatively, download the apk for your architecture from the latest
release and install it with `apk add --allow-untrusted`:

```sh
curl -fLO https://github.com/MinimaxFlora/zerotools/releases/latest/download/zerotools_1.0.0-r1_x86_64.apk
apk add --allow-untrusted zerotools_1.0.0-r1_x86_64.apk
```

## Usage

```sh
zerowrt            # interactive wizard (ZeroWrt works too)
zerowrt status     # firmware, LAN, WAN, architecture, wizard version
zerowrt version    # wizard version
zerowrt arch       # release architecture tag: x64 or arm64
zerowrt help       # usage
```

In the wizard, move with `↑`/`↓` (or `j`/`k`), confirm with Enter, go back
with `q`, or press a number key directly. Without a TTY, the wizard prints
the status as plain text plus the subcommands to use instead of starting
the full-screen UI.

Appearance can also be set at launch:

```sh
zerowrt --lang de --skin aurora --theme dark --icons ascii
SETUP_WIZARD_SKIN=ember SETUP_WIZARD_THEME=light SETUP_WIZARD_ICONS=symbols zerowrt
NO_COLOR=1 zerowrt   # disable colors
```

`--skin` takes `jade`/`aurora`/`ember`/`graphite`, `--theme` takes
`dark`/`light` (default: follow the terminal), and `--icons` takes
`symbols`/`ascii`; the environment variables are `SETUP_WIZARD_SKIN`,
`SETUP_WIZARD_THEME`, `SETUP_WIZARD_ICONS`, and `NO_COLOR`. For layout
checks, `zerowrt --render --width 100 --height 36` renders a single frame
and exits.

> [!WARNING]
> Applying LAN, port, or WAN changes interrupts your connection and takes
> effect at once — there is no automatic rollback. Check the summary
> screen, then reconnect at the LAN address it shows. If the result is
> wrong, use **Restore default network configuration** (LAN `10.0.0.1`).

## Development

```sh
gofmt -l cmd internal
go vet ./...
staticcheck ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -o /tmp/zerotools-x86_64 ./cmd/zerowrt
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -o /tmp/zerotools-arm64 ./cmd/zerowrt
go mod tidy && go mod vendor && git diff --exit-code -- go.mod go.sum vendor
```

CI additionally checks that the `Makefile` package version matches the
version in the code. See [docs/design.md](docs/design.md) for the
architecture, the `uci` changes behind each menu entry, the network apply
path, and the update flow. Contributions are welcome — read
[CONTRIBUTING.md](CONTRIBUTING.md) first.

## License

[MIT](LICENSE) © MinimaxFlora. The UI code is adapted from EasySB,
another project by the same author (MinimaxFlora), who authorizes its
use here under this project's MIT license. Both projects are the
maintainer's own; this is the maintainer's settled licensing decision.

If this project helps you, consider supporting it on
[Ko-fi](https://ko-fi.com/minimaxflora).
