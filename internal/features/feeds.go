// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
)

// RestoreFeeds rebuilds the ZeroWrt apk feeds idempotently: upstream
// lines survive, stale ZeroWrt lines are replaced, and a failed
// `apk update` is reported instead of hidden.
func (s *Service) RestoreFeeds(ctx context.Context) (string, error) {
	sys := s.Sys
	arch := ""
	if b, err := os.ReadFile(sys.Path("/etc/apk/arch")); err == nil {
		arch = strings.TrimSpace(string(b))
	}
	if arch == "" {
		arch = sys.ArchRaw(ctx)
	}
	kernel := ""
	if b, err := os.ReadFile(sys.Path("/etc/apk/world")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "kernel=") {
				kernel = strings.TrimPrefix(line, "kernel=")
			}
		}
	}
	if kernel == "" {
		return "", i18n.Errf("feeds.no_kernel")
	}
	distfeeds := sys.Path("/etc/apk/repositories.d/distfeeds.list")
	var kept []string
	if b, err := os.ReadFile(distfeeds); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			// Keep upstream lines, drop stale custom feeds for idempotency.
			if line != "" && !strings.Contains(line, "tatalvpai.vip") && !strings.Contains(line, "/targets/") {
				kept = append(kept, line)
			}
		}
	}
	kept = append(kept,
		"https://kmod.tatalvpai.vip/"+kernel+"/packages.adb",
		"https://opkg.tatalvpai.vip/openwrt-25.12/"+arch+"/packages.adb",
		"https://package.tatalvpai.vip/openwrt-25.12/"+arch+"/packages.adb",
	)
	if err := os.MkdirAll(filepath.Dir(distfeeds), 0o755); err != nil {
		return "", err
	}
	content := strings.Join(kept, "\n") + "\n"
	if err := os.WriteFile(distfeeds+".new", []byte(content), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(distfeeds+".new", distfeeds); err != nil {
		return "", err
	}
	out, err := sys.Run(ctx, sys.APK, "update")
	if err != nil {
		return content, i18n.Wrap("feeds.update_failed", err)
	}
	return s.T("feeds.restored") + content + out, nil
}
