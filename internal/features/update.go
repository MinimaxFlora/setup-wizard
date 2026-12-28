// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/MinimaxFlora/setup-wizard/internal/domain"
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
	tag, err := src.LatestTag(ctx, system.Repo)
	if err != nil {
		return "", err
	}
	if domain.CompareVersion(tag, system.Version) <= 0 {
		return "已是最新版本 v" + system.Version, nil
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
		return "", fmt.Errorf("下载校验文件失败，已中止更新: %w", err)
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
		return "", fmt.Errorf("备份旧版失败，已中止更新: %w", err)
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
	return fmt.Sprintf("已更新到 %s（旧版备份 %s.bak）", tag, self), nil
}
