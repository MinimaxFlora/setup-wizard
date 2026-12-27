# Design

This document describes how the ZeroWrt terminal setup wizard is built: its
architecture, the `uci` changes behind every menu entry, the network
rollback mechanism, and the update flows. It is the reference for changing
behavior without breaking the invariants users rely on.

## Overview

The wizard is a Go program (`cmd/zerowrt`, Bubble Tea TUI), packaged by the OpenWrt
`Makefile` in this repository as `setup-wizard` (dependencies
`ca-bundle`; build deps `golang1.27/host`, vendored modules). The package installs it as `/usr/bin/zerowrt`
with a `/usr/bin/ZeroWrt` symlink, so both spellings start the same program.

Design constraints, in priority order:

1. **Never lock the user out.** Any change that can sever the connection is
   applied under a timed automatic rollback (see
   [Network rollback](#network-rollback)).
2. **All configuration through `uci`.** Menu actions never edit
   `/etc/config/*` directly, so the result is identical to what LuCI or a
   hand-written `uci` session would produce. The sole exception is the
   rollback watcher restoring its own backups.
3. **One static binary.** Built per architecture from vendored Go modules,
   so the OpenWrt build needs no network access.
4. **Verified downloads.** Anything fetched from the network and executed or
   installed is checksum-verified whenever a checksum exists, and
   self-update refuses to proceed without one.

## Architecture

The program is split into packages:

| Package | Contents |
| --- | --- |
| `cmd/zerowrt` | Cobra entry point and subcommands |
| `internal/system` | `uci`/command execution, downloads, architecture and status probes |
| `internal/features` | Business logic: basic, network, plugin and update actions |
| `internal/ui` | Bubble Tea TUI, Lip Gloss styles, Huh forms, async spinner |

### Menus and input

The Bubble Tea menu supports `↑`/`↓` (or `j`/`k`), Enter to confirm,
`q` to go back, and digit shortcuts. Submenus loop until the user goes
back; the main menu offers Basic settings, Network settings, Plugin
market, and Script update. Long operations run as Bubble Tea commands
with a spinner, so the UI never blocks.

### Subcommands

With no arguments the wizard is interactive. Non-interactive subcommands:

| Command | Behavior |
| --- | --- |
| `version` / `--version` / `-v` | Print `zerowrt-wizard <version>` |
| `arch` | Print the release architecture tag: `x64` for `x86_64`, `arm64` for `aarch64`; fails on anything else |
| `status` | Print firmware, LAN IP, WAN protocol, architecture, wizard version |
| `keep` | Confirm the new network configuration and cancel a pending rollback |
| `help` / `--help` / `-h` | Print usage |

### Environment overrides

Every external dependency can be redirected through the environment. This is
what makes the program testable off-device:

| Variable | Default | Purpose |
| --- | --- | --- |
| `ZW_UCI` | `uci` | UCI binary |
| `ZW_APK` | `apk` | Package manager binary |
| `ZW_CURL` | `curl` | Downloader |
| `ZW_OTA` | `/usr/bin/ota` | ZeroWrt firmware OTA tool |
| `ZW_ROOT` | *(empty)* | Prefix for `/etc/...` paths |
| `ZW_STATE_DIR` | `/tmp/zerowrt-wizard` | Rollback backups, keep-file, task logs |
| `ZW_NO_ROLLBACK` | *(unset)* | Disable arming the rollback watcher (tests) |
| `NO_COLOR` | *(unset)* | Disable ANSI colors |

## Configuration through uci

Every action validates its input **before** the first `uci` write, so a typo
cannot leave a half-applied configuration. The writes per action:

### LAN (`set_lan`)

- Validates the IPv4 address, converts the netmask to a prefix length
  (unsupported masks are rejected), and validates the optional gateway.
- Deletes `network.lan.ipaddr`/`netmask`, then writes the address in CIDR
  list form: `uci add_list network.lan.ipaddr=<ip>/<prefix>`. A bare address
  would be read as `/32` on OpenWrt 25.12 and lock the user out.
- Sets or deletes `network.lan.gateway` (empty means main-router mode).
- Applies via `apply_network` (rollback-protected).

### Port assignment (`set_ports`)

- Enumerates physical ports from `/sys/class/net/eth*` and `en*`.
- The chosen WAN port (or `none` for a side-router) is removed from the LAN
  set; at least one LAN port must remain.
- Finds the bridge device section whose name is `br-lan` via `uci show
  network` (falling back to `@device[0]`) and rewrites its `ports` list.
- Sets `network.wan.device` (or `network.wan.proto=none` and deletes the
  device for a side-router; restoring a WAN port also restores
  `proto=dhcp` if it was `none`), pins `network.lan.device=br-lan`, and
  applies via `apply_network`.

### WAN mode (`set_wan`)

- **DHCP**: `network.wan.proto=dhcp`; PPPoE credentials, LAN gateway, and
  `dhcp.lan.ignore` are cleared.
- **PPPoE**: username/password are required and the password is read without
  echo; `network.wan.proto=pppoe`, plus an explicit IPv6 setup —
  `network.wan.ipv6=1`, `network.wan6.proto=dhcpv6`,
  `network.wan6.device=@wan` — because the automatic `wan6` conflicts with
  the dial-up interface.
- **Side-router (gateway) mode**: validates the main-router IP, sets
  `network.lan.gateway` and the `network.lan.dns` list, sets
  `dhcp.lan.ignore=1`, `network.wan.proto=none`, and optionally the LAN
  firewall zone's `masq` flag (the zone is located by name via
  `uci show firewall`).

All three apply via `apply_network`.

### IPv6 toggle (`toggle_ipv6`)

On: `network.wan.ipv6=1`, `network.wan6.proto=dhcpv6`,
`network.wan6.device=@wan`, `dhcp.lan.dhcpv6=server`, `dhcp.lan.ra=server`.
Off: the mirror image (`ipv6=0`, `wan6.proto=none`, both LAN services
`disabled`). It commits `network` and `dhcp` and restarts `network` and
`odhcpd` directly — no rollback, because toggling IPv6 cannot cut the IPv4
management path.

### Basic settings

- **Reset root password**: reads the new password twice without echo,
  rejects empty/mismatched input, and pipes it to `passwd root` (BusyBox
  `passwd` reads the password twice from stdin when piped).
- **Factory reset**: two confirmations, then `firstboot -y && reboot`. The
  LAN address returns to the ZeroWrt default `10.0.0.1`.
- **Connectivity check** and **speed test** are read-only: gateway/external
  ping, DNS lookup, HTTPS probe; the Ookla binary from
  `luci-app-netspeedtest` when present (its JSON bandwidth fields are
  bytes/second and are converted to Mbps).

## Network rollback

The rollback is the safety core of the wizard. Sequence for every
rollback-protected change:

1. `backup_network` copies `/etc/config/network`, `dhcp`, and `firewall`
   into `$ZW_STATE_DIR/rollback/` and removes any stale keep-file.
2. The action performs its `uci` writes.
3. `apply_network` commits `network`, `dhcp`, and `firewall`, arms the
   rollback watcher, then restarts the `network`, `dnsmasq`, and `firewall`
   services.
4. The watcher is a detached background subshell: it sleeps 120 seconds,
   then exits silently if the keep-file (`$ZW_STATE_DIR/keep-network`)
   exists; otherwise it restores the three backup files and restarts the
   three services.
5. The user confirms either in the wizard ("connection OK, keep?") or, after
   reconnecting at the new address, by running `zerowrt keep`, which
   creates the keep-file.

Because the watcher is independent of the wizard process and the SSH
session, it fires even if the connection drops mid-apply — the exact failure
it exists for. `ZW_NO_ROLLBACK=1` disarms it for tests.

## Plugin feeds

`restore_feeds` rebuilds `/etc/apk/repositories.d/distfeeds.list`:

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

- **OpenBox** (`install_openbox`): resolves the latest release tag of
  `liandu2024/Open-Box` via the GitHub API, maps the architecture to the
  release tag (`x64`/`arm64`, refusing anything else), downloads
  `open-box-<tag>-openwrt-<arch>.apk`, verifies SHA-256 when the release
  ships a `.sha256` asset, installs `kmod-tun` first (a hard runtime
  requirement the `.apk` does not declare), tries `kmod-nft-queue` (warning
  only — first-packet prediction stays off without it), then installs the
  package with `apk add --allow-untrusted`.
- **AdGuardHome** (`install_adguard`): `apk update`, then
  `apk add luci-app-adguardhome` from the plugin feed.
- **Advanced uninstall** (`install_uninstall`): downloads
  `luci-app-uninstall.run` from this repository's separate fixed `package`
  release and runs it after confirmation.

## Update mechanisms

There are two distinct updates; do not conflate them.

### Firmware update

Delegated entirely to the ZeroWrt OTA tool (`$ZW_OTA`, default
`/usr/bin/ota`). The wizard runs `ota check`, treats an
`update`/`has_update`/`available: true` field in its output as "update
available", then — each step confirmed by the user — `ota download`,
`ota status`, and `ota apply --keep 1` (flash keeping configuration). If
the OTA tool is missing, the wizard says so and does nothing.

### Script self-update

The self-update action updates the wizard itself from this repository's GitHub
releases:

1. Fetch the latest tag via the GitHub API; if it equals the running
   version, report "already latest" and stop.
2. After confirmation, download the `zerowrt` release asset **and**
   `zerowrt.sha256`. The checksum is mandatory: a missing checksum file or a
   mismatch aborts the update with the running version untouched.
3. Copy the current binary to `<self>.bak` for manual rollback.
4. Replace atomically on the same filesystem (`mv` to `<self>.new`, then
   `mv` over `<self>`), so an interrupted update never leaves a truncated
   binary.

Release assets must therefore always publish `zerowrt` and
`zerowrt.sha256` together, with the tag matching the version inside the
binary.

## Testing

`go test ./...` needs no router: tests cover architecture mapping,
netmask conversion, network plan validation, and feed restore idempotence
against a temporary tree. CI (`.github/workflows/qc.yml`) runs gofmt,
`go vet`, and the tests on every push and pull request.

Mocked tests prove the `uci` writes and control flow; they do not prove
behavior on real hardware. Changes to network actions should additionally
be exercised on a device (or at least a VM) before release, including the
rollback path: apply a change, do not confirm, and watch the old
configuration come back after 120 seconds.

## Extending the wizard

- Add the action to `internal/features` and wire it into `internal/ui`.
- Validate all input before the first `uci` write; route anything that can
  cut connectivity through the network backup/rollback path.
- Verify downloads; never execute a fetched file that failed verification.
- Add a test for the new `uci` writes, and update all five READMEs
  plus this document in the same change.
- Comments: one line, English, explaining Why — not What.
