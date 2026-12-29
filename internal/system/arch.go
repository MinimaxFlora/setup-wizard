// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"os"
	"runtime"
	"strings"

	"github.com/MinimaxFlora/zerotools/internal/i18n"
)

func (s *System) ArchRaw(ctx context.Context) string {
	if out, err := s.Exec(ctx, "", s.APK, "--print-arch"); err == nil {
		if a := strings.TrimSpace(out); a != "" {
			return a
		}
	}
	if b, err := os.ReadFile(s.Path("/etc/apk/arch")); err == nil {
		if a := strings.TrimSpace(string(b)); a != "" {
			return a
		}
	}
	if v := s.releaseField("DISTRIB_ARCH"); v != "" {
		return v
	}
	return runtime.GOARCH
}

// ArchTag maps apk arch to the release tag; unsupported arches error instead of guessing an asset.
func ArchTag(raw string) (string, error) {
	switch {
	case raw == "x86_64" || raw == "amd64":
		return "x64", nil
	case strings.HasPrefix(raw, "aarch64") || raw == "arm64":
		// Rockchip targets report aarch64_* and map to arm64.
		return "arm64", nil
	default:
		return "", i18n.Errf("arch.unsupported", raw)
	}
}

// SelfUpdateAsset names the release apk for an arch; a53 devices get their own package.
func SelfUpdateAsset(raw, version string) (string, error) {
	arch := ""
	switch {
	case raw == "x86_64" || raw == "amd64":
		arch = "x86_64"
	case strings.Contains(raw, "cortex-a53"):
		arch = "aarch64_cortex-a53"
	case strings.HasPrefix(raw, "aarch64") || raw == "arm64":
		arch = "aarch64_generic"
	default:
		return "", i18n.Errf("arch.unsupported", raw)
	}
	return "zerotools_" + version + "-r1_" + arch + ".apk", nil
}

func (s *System) releaseField(key string) string {
	b, err := os.ReadFile(s.Path("/etc/openwrt_release"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, key+"=") {
			return strings.Trim(strings.TrimPrefix(line, key+"="), "'\"")
		}
	}
	return ""
}

func (s *System) FirmwareVersion() string {
	if v := s.releaseField("DISTRIB_RELEASE"); v != "" {
		return v
	}
	return "unknown"
}
