// SPDX-License-Identifier: MIT
package features

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"github.com/MinimaxFlora/setup-wizard/internal/mirror"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// Plugin is one .run installer in the fixed `package` release.
type Plugin struct {
	ID   string
	Name string // proper name, or an i18n key when NameKey is set
	Desc string // i18n key for the description
	// Asset is the .run file name; arch-specific plugins publish one
	// asset per apk architecture as <base>-<arch>.run instead.
	Asset        string
	ArchSpecific bool
}

// DisplayName renders the plugin name; only the uninstaller has a
// translatable name (its Name field is an i18n key), the rest are brands.
func (p Plugin) DisplayName(tr *i18n.Bundle) string {
	if p.ID == "uninstall" && tr != nil {
		return tr.T("plugin.uninstall.name")
	}
	if p.ID == "uninstall" {
		return "Advanced uninstall"
	}
	return p.Name
}

// AssetFor returns the release asset for an apk architecture. Unknown
// aarch64 variants fall back to the generic build; anything else is an
// explicit error rather than a wrong-architecture download.
func (p Plugin) AssetFor(arch string) (string, error) {
	if !p.ArchSpecific {
		return p.Asset, nil
	}
	switch {
	case arch == "x86_64" || arch == "aarch64_generic" || arch == "aarch64_cortex-a53":
		return p.Asset + "-" + arch + ".run", nil
	case len(arch) > 8 && arch[:8] == "aarch64_":
		return p.Asset + "-aarch64_generic.run", nil
	default:
		return "", i18n.Errf("plugin.no_package", p.Name, arch)
	}
}

// Plugins is the plugin market catalogue. Every entry installs through
// a checksum-verified .run package; nothing closed-source is bundled.
var Plugins = []Plugin{
	{ID: "adguardhome", Name: "AdGuardHome", Desc: "plugin.adguardhome.desc", Asset: "luci-app-adguardhome.run"},
	{ID: "openclash", Name: "OpenClash", Desc: "plugin.openclash.desc", Asset: "luci-app-openclash.run"},
	{ID: "nikki", Name: "Nikki", Desc: "plugin.nikki.desc", Asset: "luci-app-nikki", ArchSpecific: true},
	{ID: "passwall", Name: "PassWall", Desc: "plugin.passwall.desc", Asset: "luci-app-passwall", ArchSpecific: true},
	{ID: "passwall2", Name: "PassWall2", Desc: "plugin.passwall2.desc", Asset: "luci-app-passwall2", ArchSpecific: true},
	{ID: "netspeedtest", Name: "Netspeed Test", Desc: "plugin.netspeedtest.desc", Asset: "luci-app-netspeedtest", ArchSpecific: true},
	{ID: "uninstall", Name: "plugin.uninstall.name", Desc: "plugin.uninstall.desc", Asset: "luci-app-uninstall.run"},
}

// PreparePlugin downloads a plugin .run and its .sha256 through the
// chosen source and verifies the checksum. Nothing is executed here;
// the caller runs the verified file (the TUI suspends for it).
func (s *Service) PreparePlugin(ctx context.Context, p Plugin, src mirror.Source) (path string, cleanup func(), err error) {
	return s.preparePlugin(ctx, p, src, nil)
}

func (s *Service) preparePlugin(ctx context.Context, p Plugin, src mirror.Source, log func(string)) (path string, cleanup func(), err error) {
	tmp, err := os.MkdirTemp("", "zw-plugin-*")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { os.RemoveAll(tmp) }
	asset, err := p.AssetFor(s.Sys.ArchRaw(ctx))
	if err != nil {
		cleanup()
		return "", nil, err
	}
	installer := filepath.Join(tmp, asset)
	if log != nil {
		log(s.T("plugin.step_download", asset))
	}
	progress := func(done, total int64) {
		if log != nil {
			log(s.T("plugin.download_progress", humanBytes(done, total)))
		}
	}
	if err := system.DownloadProgress(ctx, src.ReleaseAsset(system.Repo, "package", asset), installer, progress); err != nil {
		cleanup()
		return "", nil, i18n.Wrap("plugin.download_failed", err, p.DisplayName(s.Tr))
	}
	sum := installer + ".sha256"
	if err := system.Download(ctx, src.ReleaseAsset(system.Repo, "package", asset+".sha256"), sum); err != nil {
		cleanup()
		return "", nil, i18n.Wrap("plugin.checksum_download_failed", err, p.DisplayName(s.Tr))
	}
	if log != nil {
		log(s.T("plugin.step_verify"))
	}
	if err := system.VerifySHA256(installer, sum); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("%s: %w", p.DisplayName(s.Tr), err)
	}
	if err := os.Chmod(installer, 0o700); err != nil {
		cleanup()
		return "", nil, err
	}
	return installer, cleanup, nil
}

// InstallPlugin prepares and runs a plugin installer, streaming every
// step and the installer's stdout/stderr to log line by line. The TUI
// renders those lines inside its frame; nothing ever leaves the panel
// for the raw terminal. Context cancellation kills the installer.
func (s *Service) InstallPlugin(ctx context.Context, p Plugin, src mirror.Source, log func(string)) (string, error) {
	if log == nil {
		log = func(string) {}
	}
	installer, cleanup, err := s.preparePlugin(ctx, p, src, log)
	if err != nil {
		return "", err
	}
	defer cleanup()
	log(s.T("plugin.step_install"))
	cmd := exec.CommandContext(ctx, installer)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return "", i18n.Wrap("plugin.installer_failed", err, p.DisplayName(s.Tr))
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	adguardNoise := false
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "40_luci-AdGuardHome") {
			adguardNoise = true
		}
		log(line)
	}
	if err := cmd.Wait(); err != nil {
		return "", i18n.Wrap("plugin.installer_failed", err, p.DisplayName(s.Tr))
	}
	// Some installers exit 0 even when apk could not install (missing
	// dependencies with unreachable feeds); never claim success then.
	if _, err := s.Sys.Run(ctx, s.Sys.APK, "info", "-e", "luci-app-"+p.ID); err != nil {
		return "", i18n.Wrap("plugin.installer_failed",
			fmt.Errorf("package luci-app-%s is not installed after running the installer (check feeds/dependencies)", p.ID),
			p.DisplayName(s.Tr))
	}
	if adguardNoise {
		// default_postinst already ran and deleted the uci-defaults
		// file before the package postinst chmods it; harmless.
		log(s.T("plugin.adguard.chmod_note"))
	}
	if p.ID == "uninstall" {
		s.moveUninstallMenu(ctx, log)
	}
	return s.T("task.install_done", p.DisplayName(s.Tr)), nil
}

// humanBytes formats a download progress count.
func humanBytes(done, total int64) string {
	const unit = 1024
	format := func(n int64) string {
		if n < unit {
			return fmt.Sprintf("%d B", n)
		}
		div, exp := int64(unit), 0
		for v := n / unit; v >= unit; v /= unit {
			div *= unit
			exp++
		}
		return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGT"[exp])
	}
	if total > 0 {
		return format(done) + " / " + format(total)
	}
	return format(done)
}

// moveUninstallMenu relocates Advanced uninstall from its own
// top-level LuCI menu (admin/vum/...) into Services
// (admin/services/uninstall). The package registers routes in a Lua
// controller and hard-codes them in its JS, so both are rewritten,
// then LuCI caches are cleared and rpcd reloaded (the official
// luci.mk postinst recipe; reload keeps login sessions).
func (s *Service) moveUninstallMenu(ctx context.Context, log func(string)) {
	files := []string{
		"/usr/lib/lua/luci/controller/uninstall.lua",
		"/www/luci-static/resources/view/uninstall/main.js",
	}
	changed := false
	for _, name := range files {
		path := s.Sys.Path(name)
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := string(b)
		next := strings.ReplaceAll(text, "admin/vum/uninstall", "admin/services/uninstall")
		next = strings.ReplaceAll(next, `'admin', 'vum', 'uninstall'`, `'admin', 'services', 'uninstall'`)
		next = strings.ReplaceAll(next, `"admin", "vum", "uninstall"`, `"admin", "services", "uninstall"`)
		// Drop the now-empty top-level VUM entry line in the controller.
		lines := strings.Split(next, "\n")
		kept := lines[:0]
		for _, line := range lines {
			if (strings.Contains(line, "admin/vum") || strings.Contains(line, "'admin', 'vum'")) &&
				!strings.Contains(line, "uninstall") {
				continue
			}
			kept = append(kept, line)
		}
		next = strings.Join(kept, "\n")
		if next != text {
			if err := os.WriteFile(path, []byte(next), 0o644); err == nil {
				changed = true
			}
		}
	}
	if !changed {
		return
	}
	for _, pattern := range []string{"/tmp/luci-indexcache*", "/tmp/luci-modulecache"} {
		matches, _ := filepath.Glob(s.Sys.Path(pattern))
		for _, m := range matches {
			os.RemoveAll(m)
		}
	}
	_, _ = s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/rpcd"), "reload")
	log(s.T("plugin.uninstall.menu_moved"))
}
