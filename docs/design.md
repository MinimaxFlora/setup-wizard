# Design

This document describes how the ZeroWrt terminal setup wizard is built: its
architecture, the `uci` changes behind every menu entry, the network
rollback mechanism, and the update flows. It is the reference for changing
behavior without breaking the invariants users rely on.

## Overview

The wizard is a single Bash script, `files/zerowrt`, packaged by the OpenWrt
`Makefile` in this repository as `setup-wizard` (`PKGARCH:=all`, dependencies
`bash`, `curl`, `ca-bundle`). The package installs it as `/usr/bin/zerowrt`
with a `/usr/bin/ZeroWrt` symlink, so both spellings start the same program.

Design constraints, in priority order:

1. **Never lock the user out.** Any change that can sever the connection is
   applied under a timed automatic rollback (see
   [Network rollback](#network-rollback)).
2. **All configuration through `uci`.** Menu actions never edit
   `/etc/config/*` directly, so the result is identical to what LuCI or a
   hand-written `uci` session would produce. The sole exception is the
   rollback watcher restoring its own backups.
3. **No build step, no extra runtime.** One self-contained script that runs
   on a stock ZeroWrt system; JSON from release/OTA APIs is parsed with
   `sed`, not a JSON dependency.
4. **Verified downloads.** Anything fetched from the network and executed or
   installed is checksum-verified whenever a checksum exists, and
   self-update refuses to proceed without one.

## Architecture

The script is organized in layers, top to bottom:

| Layer | Contents |
| --- | --- |
| Environment | Path and tool resolution, overridable for tests (see below); color setup (`NO_COLOR`, non-TTY detection) |
| Primitives | `info`/`ok`/`warn`/`err`, `pause`, `confirm`, `ask`, `uci_get`/`uci_set`/`uci_del`, minimal JSON field extraction, IPv4/netmask validation |
| System probes | Architecture (`arch_raw`/`arch_tag`), firmware version from `/etc/openwrt_release`, LAN IP, WAN protocol, online check |
| Task runner | `run_async` runs long commands in the background with a spinner on a TTY, captures output to a log, and tails the log on failure |
| Download helpers | `download` (curl with timeout and retries), `gh_latest_tag` (GitHub releases API), `verify_sha256` |
| UI | `banner` (status header: firmware, LAN, WAN, wizard version) and `menu` |
| Actions | One function per menu entry: `reset_password`, `set_lan`, `install_openbox`, `self_update`, … |
| Menus + `main` | `basic_menu`, `network_menu`, `plugin_menu`, and subcommand dispatch |

### Menus and input

`menu` renders an arrow-key selector on a TTY (`↑`/`↓` or `j`/`k`, Enter to
confirm, `q` to go back, digit keys as shortcuts) and returns the 1-based
choice on stdout; all rendering goes to stderr or the terminal so command
substitution stays clean. Without a TTY it falls back to a numbered list
read from stdin, which is also how the test suite drives it. Submenus loop
until the user goes back; the main menu offers Basic settings, Network
settings, Plugin market, Script update, and Exit.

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
what makes the script testable off-device (`tests/run.sh` mocks `uci` and
`apk` and points the root at a temporary tree):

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
  `luci-app-uninstall.run` from this repository's latest release and runs it
  after confirmation.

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

`self_update` updates the wizard itself from this repository's GitHub
releases:

1. Fetch the latest tag via the GitHub API; if it equals the running
   `VERSION`, report "already latest" and stop.
2. After confirmation, download the `zerowrt` release asset **and**
   `zerowrt.sha256`. The checksum is mandatory: a missing checksum file or a
   mismatch aborts the update with the running version untouched.
3. Copy the current script to `<self>.bak` for manual rollback.
4. Replace atomically on the same filesystem (`mv` to `<self>.new`, then
   `mv` over `<self>`), so an interrupted update never leaves a truncated
   script.

Release assets must therefore always publish `zerowrt` and
`zerowrt.sha256` together, with the tag matching the `VERSION` inside the
script.

## Testing

`tests/run.sh` is self-contained and needs no router: it builds a temporary
root tree, mocks `uci` and `apk` (logging every call), sets the `ZW_*`
overrides, and drives menus through numbered stdin input. It covers, among
other things: version/arch/status/keep subcommands, feed restore
idempotence and kernel-version keying, LAN CIDR list form, PPPoE `wan6`
writes, invalid-IP rejection without any `uci` write, ShellCheck, shfmt
formatting, and that the `Makefile` installs both command names. CI
(`.github/workflows/qc.yml`) runs ShellCheck, shfmt, and the test suite on
every push and pull request.

Mocked tests prove the `uci` writes and control flow; they do not prove
behavior on real hardware. Changes to network actions should additionally
be exercised on a device (or at least a VM) before release, including the
rollback path: apply a change, do not confirm, and watch the old
configuration come back after 120 seconds.

## Extending the wizard

- Add one action function per menu entry, wire it into the matching
  `*_menu` function, and keep rendering on stderr/terminal so stdout stays
  machine-readable where it matters.
- Validate all input before the first `uci` write; route anything that can
  cut connectivity through `backup_network` + `apply_network`.
- Verify downloads; never execute a fetched file that failed verification.
- Add a mocked test for the new `uci` writes, and update all five READMEs
  plus this document in the same change.
- Comments: one line, English, explaining Why — not What.
