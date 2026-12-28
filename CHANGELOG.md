# Changelog

This project publishes a single release, **v1.0.0**. Fixes are shipped by
re-releasing the same v1.0.0 tag (assets overwritten), not by stacking new
version tags. Entries below record what changed in that release.

## v1.0.0 — first release

- Full-screen TUI built from the EasySB UI components (same author):
  four skins, dark/light toggle (`d`), Symbols/ASCII icons, appearance
  persisted across restarts.
- Single-App asynchronous architecture: navigation stack, form/task/report
  screens, tasks run off the UI goroutine, rendering never executes
  commands.
- Network guide (DHCP / PPPoE / side-router), standalone LAN/WAN port
  binding, IPv6 toggle, connectivity check and speed test.
- Every setting validates before the first write and applies immediately;
  there is no rollback timer. A messed-up network configuration is
  recovered with **Restore default network configuration**, which returns
  network/dhcp/firewall to the official OpenWrt default structure (LAN at
  ZeroWrt's factory 10.0.0.1/24).
- Plugin market: AdGuardHome, OpenClash, Nikki, PassWall, PassWall2 and
  Advanced uninstall, all installed through SHA-256-verified `.run`
  packages from the fixed `package` release.
- Acceleration-source picker (sources verified from OpenClash's bundled
  list) for plugin downloads and self-update; checksum verification is
  mandatory on every route.
- Self-update from the v1.0.0 release with mandatory SHA-256 and a
  `zerowrt.bak` backup of the previous binary.
- Diagnostics entry generating a redacted report at
  `/tmp/zerowrt-diagnostics.txt` for problem feedback.
