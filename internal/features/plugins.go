// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/MinimaxFlora/setup-wizard/internal/mirror"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// Plugin is one .run installer in the fixed `package` release.
type Plugin struct {
	ID   string
	Name string
	Desc string
	// Asset is the .run file name; arch-specific plugins publish one
	// asset per apk architecture as <base>-<arch>.run instead.
	Asset        string
	ArchSpecific bool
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
		return "", fmt.Errorf("架构 %s 暂无 %s 安装包（仅 x86_64 / aarch64）", arch, p.Name)
	}
}

// Plugins is the plugin market catalogue. Every entry installs through
// a checksum-verified .run package; nothing closed-source is bundled.
var Plugins = []Plugin{
	{ID: "adguardhome", Name: "AdGuardHome", Desc: "DNS 广告过滤", Asset: "luci-app-adguardhome.run"},
	{ID: "openclash", Name: "OpenClash", Desc: "Clash 代理客户端", Asset: "luci-app-openclash.run"},
	{ID: "nikki", Name: "Nikki", Desc: "Mihomo 代理客户端", Asset: "luci-app-nikki", ArchSpecific: true},
	{ID: "passwall", Name: "PassWall", Desc: "多协议代理客户端", Asset: "luci-app-passwall", ArchSpecific: true},
	{ID: "passwall2", Name: "PassWall2", Desc: "PassWall 第二代", Asset: "luci-app-passwall2", ArchSpecific: true},
	{ID: "uninstall", Name: "高级卸载", Desc: "深度卸载插件与残留", Asset: "luci-app-uninstall.run"},
}

// PreparePlugin downloads a plugin .run and its .sha256 through the
// chosen source and verifies the checksum. Nothing is executed here;
// the caller runs the verified file (the TUI suspends for it).
func (s *Service) PreparePlugin(ctx context.Context, p Plugin, src mirror.Source) (path string, cleanup func(), err error) {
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
	if err := system.Download(ctx, src.ReleaseAsset(system.Repo, "package", asset), installer); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("下载 %s 失败: %w", p.Name, err)
	}
	sum := installer + ".sha256"
	if err := system.Download(ctx, src.ReleaseAsset(system.Repo, "package", asset+".sha256"), sum); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("下载 %s 校验文件失败，已拒绝执行: %w", p.Name, err)
	}
	if err := system.VerifySHA256(installer, sum); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("%s %w", p.Name, err)
	}
	if err := os.Chmod(installer, 0o700); err != nil {
		cleanup()
		return "", nil, err
	}
	return installer, cleanup, nil
}

// InstallPlugin prepares and runs a plugin installer attached to the
// terminal, for non-TUI callers.
func (s *Service) InstallPlugin(ctx context.Context, p Plugin, src mirror.Source) (string, error) {
	installer, cleanup, err := s.PreparePlugin(ctx, p, src)
	if err != nil {
		return "", err
	}
	defer cleanup()
	cmd := exec.CommandContext(ctx, installer)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s 安装程序退出异常: %w", p.Name, err)
	}
	return p.Name + " 安装完成", nil
}
