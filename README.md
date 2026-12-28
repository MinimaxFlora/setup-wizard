# setup-wizard

**English** | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

The ZeroWrt terminal setup wizard: an interactive, full-screen TUI for
first-run configuration of a ZeroWrt router, without opening LuCI. Run
`zerowrt` (or `ZeroWrt`) in a terminal and configure the basics, the
network, plugins, the download acceleration source, the wizard itself, and
its appearance — every configuration change goes through `uci`. Version
2.1.0 uses the UI components and styling of EasySB, a project by the same
author (MinimaxFlora).

## Features

The main menu has six entries: **Basic settings**, **Network settings**,
**Plugin market**, **Acceleration source**, **Script update**, and
**Appearance**.

### Basic settings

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
- **IPv6 toggle** — `wan6` DHCPv6 plus LAN RA/DHCPv6 server, on or off.
- **Connectivity check** — gateway, external IP, DNS, and HTTPS.
- **Speed test** — uses the Ookla binary from `luci-app-netspeedtest` when
  present.

Everything applies **immediately** — there is no waiting timer on ordinary
settings (acceleration source, appearance, IPv6, plugins). Only the three
change classes that can sever your current ttyd/SSH session — LAN IP, port
binding, and main/side-router mode — carry a narrow safety net, the same
idea as LuCI's apply rollback: the change goes live at once, and if you do
not confirm within 90 seconds (in the wizard, or with `zerowrt keep` after
reconnecting at the new address) the previous `network`/`dhcp`/`firewall`
configuration is restored so a typo cannot lock you out of a headless
router. The confirm entry only appears while such a change is pending;
there is no resident menu item. Before every network change the previous
configuration is also kept as the restorable "last configuration"
(**Restore last configuration**), and **Restore default network
configuration** returns LAN to `10.0.0.1/24`, default port binding, and
WAN DHCP without a factory reset. **Port binding** is its own menu entry:
every physical port is listed with its current LAN/WAN role and link
state; pick the WAN port and the rest become LAN, or make all ports LAN.

### Plugin market

- **AdGuardHome** — DNS ad filtering.
- **OpenClash** — Clash proxy client.
- **Nikki** — Mihomo proxy client.
- **PassWall** — multi-protocol proxy client.
- **PassWall2** — the second generation of PassWall.
- **Advanced uninstall** — deep removal of plugins and their leftovers.

Every plugin is downloaded as a `.run` installer plus its `.sha256` file
from this repository's fixed `package` release, through the selected
acceleration source. The installer runs only after the SHA-256 checksum
verifies.

### Acceleration source

Choose how GitHub downloads are routed: direct GitHub, or one of nine
acceleration sources — `gh-proxy.com`, `git.yylx.win`, `gh.acmsz.top`,
`gh.jjj.gv.uy`, `g.blfrp.cn`, `github.chenc.dev`, `g.z321.cc.cd`,
`xsadwsd.kdns.fr`, and `777.z321.cc.cd`. The list comes from OpenClash's
bundled CDN list and each entry was verified against a real download. The
choice is persisted through `uci` in `/etc/config/zerowrt` and applies to
plugin downloads and script updates; SHA-256 verification is unchanged
whichever source you pick.

### Script update

Checks this repository's latest GitHub release, downloads the new binary
for your architecture (`zerowrt-x86_64` or `zerowrt-arm64`) through the
selected acceleration source, and verifies it against the matching
`.sha256` file (mandatory — the update aborts on mismatch or a missing
checksum). The old version is kept as `zerowrt.bak`, and the binary is
replaced atomically.

### Appearance

Four skins — `jade` (default), `aurora`, `ember`, and `graphite` — with
dark/light following the terminal, and two icon sets, `symbols` and
`ascii`. Switch skin, dark/light, and icons from the Appearance menu, or
set them at launch with flags and environment variables (see Usage). Press `d` anywhere in a menu to flip dark/light; skin, dark/light, and icon choices persist in the `zerowrt` UCI config.

## Requirements

- ZeroWrt / OpenWrt 25.12 with `apk` package management
- `ca-bundle` (declared as package dependency); Go binary, no shell runtime needed
- Root shell access
- `x86_64` or `aarch64` (the Go binary is built per architecture)

## Installation

As an OpenWrt package (recommended), add this repository to your build tree
and select **Utilities → setup-wizard** in `menuconfig`, or build it
directly:

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git package/setup-wizard
make package/setup-wizard/compile V=s
```

The package installs `/usr/bin/zerowrt` and a `/usr/bin/ZeroWrt` symlink.

Alternatively, install the binary from the latest release by hand (on
`aarch64`, download `zerowrt-arm64` instead and install that file):

```sh
curl -fLO https://github.com/MinimaxFlora/setup-wizard/releases/latest/download/zerowrt-x86_64
install -m 0755 zerowrt-x86_64 /usr/bin/zerowrt
ln -sf zerowrt /usr/bin/ZeroWrt
```

## Usage

```sh
zerowrt            # interactive wizard (ZeroWrt works too)
zerowrt status     # firmware, LAN, WAN, architecture, wizard version
zerowrt version    # wizard version
zerowrt arch       # release architecture tag: x64 or arm64
zerowrt keep       # keep the new network config, cancel the rollback
zerowrt help       # usage
```

In the wizard, move with `↑`/`↓` (or `j`/`k`), confirm with Enter, go back
with `q`, or press a number key directly. Without a TTY, the wizard prints
the status as plain text plus the subcommands to use instead of starting
the full-screen UI.

Appearance can also be set at launch:

```sh
zerowrt --skin aurora --theme dark --icons ascii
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
> Applying LAN, port, or WAN changes interrupts your connection. Reconnect
> at the new address and confirm within 90 seconds, or the wizard rolls the
> network configuration back automatically.

## Development

```sh
gofmt -l cmd internal
go vet ./...
staticcheck ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -o /tmp/zerowrt-x86_64 ./cmd/zerowrt
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -o /tmp/zerowrt-arm64 ./cmd/zerowrt
go mod tidy && go mod vendor && git diff --exit-code -- go.mod go.sum vendor
shellcheck scripts/*.sh
```

CI additionally checks that the `Makefile` package version matches the
version in the code. See [docs/design.md](docs/design.md) for the
architecture, the `uci` changes behind each menu entry, the rollback
mechanism, and the update flow. Contributions are welcome — read
[CONTRIBUTING.md](CONTRIBUTING.md) first.

## License

[MIT](LICENSE) © MinimaxFlora. The UI code is adapted from EasySB, a
project by the same author.

If this project helps you, consider supporting it on
[Ko-fi](https://ko-fi.com/minimaxflora).
