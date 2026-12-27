# setup-wizard

**English** | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

The ZeroWrt terminal setup wizard: an interactive, menu-driven shell tool for
first-run configuration of a ZeroWrt router, without opening LuCI. Run
`zerowrt` (or `ZeroWrt`) in the shell and configure the basics, the network,
plugins, and the wizard itself — every change goes through `uci`.

## Features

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
  25.12 expects.
- **Port assignment** — pick which physical port is WAN (or `none` for a
  side-router); the rest join the `br-lan` bridge. At least one LAN port is
  always kept.
- **WAN mode** — DHCP, PPPoE (with an explicit `wan6` on `@wan` so IPv6 works
  over the dial-up link), or side-router/gateway mode (LAN gateway + DNS,
  LAN DHCP off, optional firewall masquerade).
- **IPv6 toggle** — `wan6` DHCPv6 plus LAN RA/DHCPv6 server, on or off.
- **Connectivity check** — gateway, external IP, DNS, and HTTPS.
- **Speed test** — uses the Ookla binary from `luci-app-netspeedtest` when
  present.

Network changes are protected by a **120-second automatic rollback**: the
`network`, `dhcp`, and `firewall` configs are backed up before applying, and
if you do not confirm the new configuration in time — in the wizard or with
`zerowrt keep` after reconnecting — the previous configuration is restored
and the services are restarted. A dropped SSH session therefore cannot lock
you out permanently.

### Plugin market

- **OpenBox** — downloads the latest `x64`/`arm64` `.apk` from
  [liandu2024/Open-Box](https://github.com/liandu2024/Open-Box), verifies its
  SHA-256 when the release provides one, and installs the `kmod-tun`
  dependency (plus `kmod-nft-queue` when available).
- **AdGuardHome** — installs `luci-app-adguardhome` from the plugin feed.
- **Advanced uninstall** — downloads and runs the `luci-app-uninstall.run`
  installer from this repository's latest release.

### Script update

Checks this repository's latest GitHub release, downloads the new `zerowrt`
script, verifies it against the release `zerowrt.sha256` (mandatory — the
update aborts on mismatch), keeps the old version as `zerowrt.bak`, and
replaces the script atomically.

## Requirements

- ZeroWrt / OpenWrt 25.12 with `apk` package management
- `bash`, `curl`, and `ca-bundle` (declared as package dependencies)
- Root shell access
- `x86_64` or `aarch64` for the OpenBox entry; the wizard itself is
  architecture-independent (`PKGARCH:=all`)

## Installation

As an OpenWrt package (recommended), add this repository to your build tree
and select **Utilities → setup-wizard** in `menuconfig`, or build it
directly:

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git package/setup-wizard
make package/setup-wizard/compile V=s
```

The package installs `/usr/bin/zerowrt` and a `/usr/bin/ZeroWrt` symlink.

Alternatively, install the script from the latest release by hand:

```sh
curl -fLO https://github.com/MinimaxFlora/setup-wizard/releases/latest/download/zerowrt
install -m 0755 zerowrt /usr/bin/zerowrt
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
with `q`, or press a number key directly. Without a TTY it falls back to
numbered input. Set `NO_COLOR=1` to disable colors.

> [!WARNING]
> Applying LAN, port, or WAN changes interrupts your connection. Reconnect
> at the new address and confirm within 120 seconds, or the wizard rolls the
> network configuration back automatically.

## Development

```sh
shellcheck -s bash files/zerowrt tests/run.sh
shfmt -d -i 0 files/zerowrt tests/run.sh
bash tests/run.sh
```

See [docs/design.md](docs/design.md) for the architecture, the `uci` changes
behind each menu entry, the rollback mechanism, and the update flow.
Contributions are welcome — read [CONTRIBUTING.md](CONTRIBUTING.md) first.

## License

[MIT](LICENSE) © MinimaxFlora

If this project helps you, consider supporting it on
[Ko-fi](https://ko-fi.com/minimaxflora).
