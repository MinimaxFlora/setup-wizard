// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"os"
	"path/filepath"

	"github.com/MinimaxFlora/setup-wizard/internal/domain"
	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"github.com/MinimaxFlora/setup-wizard/internal/mirror"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// SelfUpdate replaces the wizard binary with the newest release. The
// SHA-256 check is mandatory on every route, mirror included, and the
// previous binary stays as zerowrt.bak.
func (s *Service) SelfUpdate(ctx context.Context, src mirror.Source) (string, error) {
	asset, err := system.SelfUpdateAsset(s.Sys.ArchRaw(ctx))
	if err != nil {
		return "", err
	}
	tag, err := src.LatestTag(ctx, system.Repo, s.Tr)
	if err != nil {
		return "", err
	}
	if !domain.UpdateAvailable(tag, system.Version) {
		return s.T("update.latest", system.Version), nil
	}
	tmp, err := os.MkdirTemp("", "zw-update-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "zerowrt")
	if err := system.Download(ctx, src.ReleaseAsset(system.Repo, tag, asset), bin); err != nil {
		return "", err
	}
	if err := system.Download(ctx, src.ReleaseAsset(system.Repo, tag, asset+".sha256"), bin+".sha256"); err != nil {
		return "", i18n.Wrap("update.checksum_failed", err)
	}
	if err := system.VerifySHA256(bin, bin+".sha256"); err != nil {
		return "", err
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	current, err := os.ReadFile(self)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(self+".bak", current, 0o755); err != nil {
		return "", i18n.Wrap("update.backup_failed", err)
	}
	next, err := os.ReadFile(bin)
	if err != nil {
		return "", err
	}
	// Stage beside the target so the rename is atomic on one filesystem.
	staged := self + ".new"
	if err := os.WriteFile(staged, next, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(staged, self); err != nil {
		os.Remove(staged)
		return "", err
	}
	return s.T("update.done", tag, self), nil
}
