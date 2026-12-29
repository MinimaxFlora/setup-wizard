// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/MinimaxFlora/zerotools/internal/domain"
	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/mirror"
	"github.com/MinimaxFlora/zerotools/internal/system"
)

// SelfUpdate installs the release apk for this arch after SHA-256 verification;
// apk keeps the previous version installed if the install fails.
func (s *Service) SelfUpdate(ctx context.Context, src mirror.Source) (string, error) {
	tag, err := src.LatestTag(ctx, system.Repo, s.Tr)
	if err != nil {
		return "", err
	}
	if !domain.UpdateAvailable(tag, system.Version) {
		return s.T("update.latest", system.Version), nil
	}
	asset, err := system.SelfUpdateAsset(s.Sys.ArchRaw(ctx), strings.TrimPrefix(tag, "v"))
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "zt-update-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	pkg := filepath.Join(tmp, asset)
	if err := system.Download(ctx, src.ReleaseAsset(system.Repo, tag, asset), pkg); err != nil {
		return "", err
	}
	sums := filepath.Join(tmp, "sha256sums")
	if err := system.Download(ctx, src.ReleaseAsset(system.Repo, tag, "sha256sums"), sums); err != nil {
		return "", i18n.Wrap("update.checksum_failed", err)
	}
	if err := system.VerifySHA256Sums(pkg, sums, asset); err != nil {
		return "", err
	}
	if _, err := s.Sys.Run(ctx, s.Sys.APK, "add", "--allow-untrusted", pkg); err != nil {
		return "", i18n.Wrap("update.install_failed", err)
	}
	return s.T("update.done", tag, asset), nil
}
