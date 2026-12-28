// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"os"
	"runtime"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
)

// ArchRaw returns the apk architecture, e.g. x86_64 or aarch64_cortex-a53.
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

// ArchTag maps an apk architecture to the release asset tag. Only the two
// architectures ZeroWrt ships are supported; anything else is an error,
// never a guessed asset name.
func ArchTag(raw string) (string, error) {
	switch {
	case raw == "x86_64" || raw == "amd64":
		return "x64", nil
	case strings.HasPrefix(raw, "aarch64") || raw == "arm64":
		// Rockchip targets report aarch64_*, so they land here unchanged.
		return "arm64", nil
	default:
		return "", i18n.Errf("arch.unsupported", raw)
	}
}

// SelfUpdateAsset is the release asset name for this architecture.
func SelfUpdateAsset(raw string) (string, error) {
	tag, err := ArchTag(raw)
	if err != nil {
		return "", err
	}
	if tag == "x64" {
		return "zerowrt-x86_64", nil
	}
	return "zerowrt-arm64", nil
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

// FirmwareVersion reads DISTRIB_RELEASE from /etc/openwrt_release.
func (s *System) FirmwareVersion() string {
	if v := s.releaseField("DISTRIB_RELEASE"); v != "" {
		return v
	}
	return "unknown"
}
