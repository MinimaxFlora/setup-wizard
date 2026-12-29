# Changelog

This project publishes a single release, **v1.0.0**. Fixes and features
are shipped by overwriting the v1.0.0 release assets, not by stacking
new version tags. Entries below record the full v1.0.0 feature set.

## v1.0.0

- **Settings save commits the right UCI package:** acceleration-source,
  language, skin, theme, and icon choices were staged into
  `zerotools.settings` but committed as the pre-rename `zerowrt`
  package, so switching any of them errored on device; commit/revert
  now target `zerotools`.
- **Advanced-uninstall menu move no longer crashes LuCI:** the parent
  VUM entry is neutralised in place (variable kept as a dummy table)
  instead of deleting its line, menu.d JSON is rewritten structurally,
  and unrecognised controller shapes abort the move untouched.
- **Plugin installs check overlay free space first** (statfs on
  `/overlay`); each plugin carries a `NeedMiB` estimate (about 3x its
  largest `.run`, floored at 8 MiB) and insufficient space refuses
  before downloading, stating needed vs free MiB.
- **Plugin installs show one progress bar** (percent, size, rate) and a
  clean installing/done status; failures show extracted error lines
  instead of the full installer log.
- **Main-menu info board shows kernel version and live CPU usage**
  below the WAN port and appearance rows (CPU refreshed every second
  from /proc/stat deltas); the top status strip stays firmware / LAN /
  WAN / acceleration source / wizard version.
- **Firmware update speaks the real luci-app-ota protocol:**
  `check.newer`, `ok:false` code/msg surfaced, background download
  polled via `status.state` until `downloaded` before `apply --keep 1`.

- **43 interface languages, aligned with LuCI** (the 42 languages LuCI
  ships `luci-i18n-base` packages for on OpenWrt 25.12, plus English).
  All UI strings live in embedded `internal/i18n/locales/*.json`; the
  wizard follows `uci luci.main.lang` automatically, and Basic
  settings → Language (first entry, native names, "Follow LuCI (auto)"
  first) switches live and persists the choice.
- **Menu layout reordered around the setup journey:** root is Network
  settings, Plugin market, Basic settings, Appearance; acceleration
  source and self-update moved into Basic settings; dark/light lives
  only on the footer `d` key (removed from the Appearance menu).
- **Port binding is now a per-port editor** (iKuai-style): each physical
  port shows link state/speed and [LAN]/[WAN] role, ←/→/Enter toggles
  it in a staged assignment with changed rows marked, explicit
  Save/Cancel, validation (at least one LAN, at most one WAN, all-LAN
  allowed, single port LAN-only), and a change summary before applying.
  The network guide no longer asks about ports; it runs on the bound
  WAN port and says so.
- **Network diagnostics** (network settings) streams WAN mode, gateway,
  internet, DNS, HTTPS and IPv6 checks in-frame with fix hints;
  **Capture logs** saves redacted system/network logs to
  `/tmp/zerotools-logs.txt`. **Package feeds** switches the apk OpenWrt
  mirror (official/SJTU/USTC/TUNA/Aliyun, `apk update` verified with
  rollback) alongside plugin-feed restore. **ttyd terminal** toggles
  the service/port; **HTTPS certificate** imports a cert+key ZIP from
  `/tmp/cert.zip` (pair-validated, previous pair backed up). Installing
  Advanced uninstall now also moves it from its own top-level LuCI
  menu into Services.
- **Plugin installs stay inside the TUI frame:** download progress,
  SHA-256 verification and `.run`/`apk` output stream into a scrolling
  log viewport, Esc cancels and kills the installer, and the
  success/failure conclusion with the log stays on screen. No task
  suspends the panel to the raw terminal any more.


- Full-screen TUI built from the EasySB UI components (same author):
  four skins, dark/light toggle (`d`), Symbols/ASCII icons, appearance
  persisted across restarts.
- Single-App asynchronous architecture: navigation stack, form/task/report
  screens, tasks run off the UI goroutine, rendering never executes
  commands.
- Network guide (DHCP / PPPoE / side-router), standalone LAN/WAN port
  binding, IPv6 toggle and network diagnostics.
- Every setting validates before the first write and applies immediately;
  there is no rollback timer. A messed-up network configuration is
  recovered with **Restore default network configuration**, which returns
  network/dhcp/firewall to the official OpenWrt default structure (LAN at
  ZeroWrt's factory 10.0.0.1/24).
- Plugin market: AdGuardHome, Advanced uninstall, iStore and QuickStart
  (both x86_64 and aarch64_generic only, shown but not installable
  elsewhere), all installed
  through SHA-256-verified `.run`
  packages from the fixed `package` release.
- Acceleration-source picker (probe-verified sources) for plugin downloads and self-update; checksum verification is
  mandatory on every route.
- Self-update from the latest release with mandatory SHA-256 and a
  `apk` backup of the previous binary.
- Diagnostics entry generating a redacted report at
  `/tmp/zerotools-diagnostics.txt` for problem feedback.
