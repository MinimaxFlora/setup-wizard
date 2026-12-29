// SPDX-License-Identifier: MIT
package features

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/mirror"
	"github.com/MinimaxFlora/zerotools/internal/system"
)

// ProgressPrefix marks a download-progress log line: "<prefix><done> <total>".
const ProgressPrefix = "\x00progress "

type Plugin struct {
	ID   string
	Name string
	Desc string
	// Asset is the .run name, or the base for arch-specific <base>-<arch>.run assets.
	Asset        string
	ArchSpecific bool
	// ArchOnly restricts the plugin to one architecture (e.g. x86_64).
	ArchOnly string
	// NeedMiB estimates overlay space for download, unpack and install:
	// roughly 3x the largest .run asset, floored at 8 MiB for feed deps.
	NeedMiB uint64
}

// DisplayName translates only the uninstaller; other plugin names are brands.
func (p Plugin) DisplayName(tr *i18n.Bundle) string {
	if p.ID == "uninstall" && tr != nil {
		return tr.T("plugin.uninstall.name")
	}
	if p.ID == "uninstall" {
		return "Advanced uninstall"
	}
	return p.Name
}

// Supported reports whether the plugin may install on arch; empty arch is unknown, not a refusal.
func (p Plugin) Supported(arch string) bool {
	return p.ArchOnly == "" || arch == "" || arch == p.ArchOnly
}

// AssetFor falls back to aarch64_generic for unknown aarch64 variants and errors otherwise.
func (p Plugin) AssetFor(arch string) (string, error) {
	if p.ArchOnly != "" && arch != p.ArchOnly {
		return "", i18n.Errf("plugin.arch_only", p.Name, p.ArchOnly, arch)
	}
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

// Plugins installs only checksum-verified .run packages; nothing closed-source is bundled.
var Plugins = []Plugin{
	{ID: "adguardhome", Name: "AdGuardHome", Desc: "plugin.adguardhome.desc", Asset: "luci-app-adguardhome.run", NeedMiB: 8},
	{ID: "openclash", Name: "OpenClash", Desc: "plugin.openclash.desc", Asset: "luci-app-openclash.run", NeedMiB: 25},
	{ID: "nikki", Name: "Nikki", Desc: "plugin.nikki.desc", Asset: "luci-app-nikki", ArchSpecific: true, NeedMiB: 68},
	{ID: "passwall", Name: "PassWall", Desc: "plugin.passwall.desc", Asset: "luci-app-passwall", ArchSpecific: true, NeedMiB: 148},
	{ID: "passwall2", Name: "PassWall2", Desc: "plugin.passwall2.desc", Asset: "luci-app-passwall2", ArchSpecific: true, NeedMiB: 168},
	{ID: "uninstall", Name: "plugin.uninstall.name", Desc: "plugin.uninstall.desc", Asset: "luci-app-uninstall.run", NeedMiB: 14},
	{ID: "store", Name: "iStore", Desc: "plugin.store.desc", Asset: "luci-app-store.run", NeedMiB: 8},
	{ID: "quickstart", Name: "QuickStart", Desc: "plugin.quickstart.desc", Asset: "luci-app-quickstart-x86_64.run", ArchOnly: "x86_64", NeedMiB: 41},
}

// PreparePlugin downloads and checksum-verifies a .run without executing it.
func (s *Service) PreparePlugin(ctx context.Context, p Plugin, src mirror.Source) (path string, cleanup func(), err error) {
	return s.preparePlugin(ctx, p, src, nil)
}

// checkSpace refuses before any download when overlay cannot hold the
// plugin; small-flash devices would otherwise fail mid-install.
func (s *Service) checkSpace(p Plugin) error {
	if p.NeedMiB == 0 || s.Sys.FreeBytes == nil {
		return nil
	}
	path := s.Sys.Path("/overlay")
	if _, err := os.Stat(path); err != nil {
		path = s.Sys.Path("/")
	}
	free, err := s.Sys.FreeBytes(path)
	if err != nil {
		return nil // probe failure must not block installs on odd setups (extroot)
	}
	if free < p.NeedMiB<<20 {
		return i18n.Errf("plugin.no_space", p.DisplayName(s.Tr), p.NeedMiB, free>>20)
	}
	return nil
}

func (s *Service) preparePlugin(ctx context.Context, p Plugin, src mirror.Source, log func(string)) (path string, cleanup func(), err error) {
	if err := s.checkSpace(p); err != nil {
		return "", nil, err
	}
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
			// Marker line: the TUI renders one progress bar instead of a log flood.
			log(fmt.Sprintf("%s%d %d", ProgressPrefix, done, total))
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

// InstallPlugin streams installer output to log inside the TUI frame; cancellation kills the installer.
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
	// Some installers exit 0 despite a failed apk install, so verify the package actually landed.
	if _, err := s.Sys.Run(ctx, s.Sys.APK, "info", "-e", "luci-app-"+p.ID); err != nil {
		return "", i18n.Wrap("plugin.installer_failed",
			fmt.Errorf("package luci-app-%s is not installed after running the installer (check feeds/dependencies)", p.ID),
			p.DisplayName(s.Tr))
	}
	if adguardNoise {
		// Harmless: default_postinst already deleted the file the postinst chmods.
		log(s.T("plugin.adguard.chmod_note"))
	}
	if p.ID == "uninstall" {
		s.moveUninstallMenu(ctx, log)
	}
	return s.T("task.install_done", p.DisplayName(s.Tr)), nil
}

// moveUninstallMenu moves Advanced uninstall from its top-level VUM menu into
// Services. It must never break LuCI: deleting the parent entry() line left
// later "e.xxx" statements indexing a nil local and crashed menu_json on a
// real device, so the parent registration is neutralised in place (variable
// kept, assigned a dummy table) and any shape we cannot rewrite confidently
// aborts the migration for that file, leaving the original menu working.
func (s *Service) moveUninstallMenu(ctx context.Context, log func(string)) {
	// All-or-nothing: rewriting only the JS routes while the controller
	// stays under admin/vum makes every API call 404 and the package list
	// render empty, so compute every rewrite first and write none on abort.
	type pending struct{ path, next string }
	var writes []pending
	for _, f := range []struct {
		path string
		fn   func(string) (string, bool)
	}{
		{"/usr/lib/lua/luci/controller/uninstall.lua", moveUninstallLua},
		{"/www/luci-static/resources/view/uninstall/main.js", moveUninstallRoutes},
		{"/usr/share/luci/menu.d/luci-app-uninstall.json", moveUninstallMenuJSON},
	} {
		path := s.Sys.Path(f.path)
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		next, ok := f.fn(string(b))
		if !ok {
			return
		}
		if next != string(b) {
			writes = append(writes, pending{path, next})
		}
	}
	changed := false
	for _, w := range writes {
		if os.WriteFile(w.path, []byte(w.next), 0o644) == nil {
			changed = true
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

// moveUninstallRoutes rewrites only the uninstall routes; other lines are
// never deleted, because they may declare variables later code still uses.
func moveUninstallRoutes(text string) (string, bool) {
	next := strings.ReplaceAll(text, "admin/vum/uninstall", "admin/services/uninstall")
	next = strings.ReplaceAll(next, `'admin', 'vum', 'uninstall'`, `'admin', 'services', 'uninstall'`)
	next = strings.ReplaceAll(next, `"admin", "vum", "uninstall"`, `"admin", "services", "uninstall"`)
	next = strings.ReplaceAll(next, `'admin','vum','uninstall'`, `'admin','services','uninstall'`)
	next = strings.ReplaceAll(next, `"admin","vum","uninstall"`, `"admin","services","uninstall"`)
	return next, true
}

var luaAssignEntry = regexp.MustCompile(`^(\s*(?:local\s+)?[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)?\s*=\s*)entry\(`)

// moveUninstallLua rewrites the controller; ok=false leaves the file untouched.
func moveUninstallLua(text string) (string, bool) {
	text, _ = moveUninstallRoutes(text)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if !isVUMParentLine(line) {
			continue
		}
		next, ok := neutraliseEntryLine(line)
		if !ok {
			return "", false
		}
		lines[i] = next
	}
	out := strings.Join(lines, "\n")
	// Only residual routes abort: the real controller also mentions vum in
	// an icon path and vum_plugin fields, which must not block migration.
	for _, route := range []string{"'admin', 'vum'", `"admin", "vum"`, "'admin','vum'", `"admin","vum"`, "admin/vum"} {
		if strings.Contains(out, route) {
			return "", false
		}
	}
	return out, true
}

func isVUMParentLine(line string) bool {
	if strings.Contains(line, "uninstall") {
		return false
	}
	return strings.Contains(line, "'admin', 'vum'") || strings.Contains(line, `"admin", "vum"`) ||
		strings.Contains(line, "'admin','vum'") || strings.Contains(line, `"admin","vum"`) ||
		strings.Contains(line, "admin/vum")
}

// neutraliseEntryLine turns a parent entry(...) registration into a dummy
// table so following field assignments stay valid Lua on a real table.
func neutraliseEntryLine(line string) (string, bool) {
	start := strings.Index(line, "entry(")
	if start < 0 {
		return "", false
	}
	end, ok := matchingParen(line, start+len("entry"))
	if !ok {
		return "", false // multi-line call: do not guess, abort migration
	}
	suffix := strings.TrimSpace(line[end+1:])
	if m := luaAssignEntry.FindStringSubmatch(line); m != nil {
		if suffix != "" && !strings.HasPrefix(suffix, "--") {
			return "", false
		}
		return m[1] + "{}", true
	}
	if strings.TrimSpace(line[:start]) == "" {
		if suffix == "" || strings.HasPrefix(suffix, "--") {
			return "-- parent menu removed by zerotools", true
		}
		if strings.HasPrefix(suffix, ".") {
			return "({})" + suffix, true
		}
	}
	return "", false
}

// matchingParen returns the index of the ')' closing the '(' at open,
// skipping quoted strings; ok=false when it is not on this line.
func matchingParen(line string, open int) (int, bool) {
	depth := 0
	var quote byte
	for i := open; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

// moveUninstallMenuJSON rewrites menu.d entries structurally, not by text.
func moveUninstallMenuJSON(text string) (string, bool) {
	var menu map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &menu); err != nil {
		return "", false
	}
	out := make(map[string]json.RawMessage, len(menu))
	for key, raw := range menu {
		switch {
		case key == "admin/vum":
			// Parent node only; Services already exists as a parent.
		case strings.HasPrefix(key, "admin/vum/uninstall"):
			out["admin/services/uninstall"+strings.TrimPrefix(key, "admin/vum/uninstall")] = raw
		default:
			out[key] = raw
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", false
	}
	return string(b) + "\n", true
}
