// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/MinimaxFlora/setup-wizard/internal/domain"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// saveLastBackup snapshots the current three config files into the
// persistent last-configuration slot. Called before every network
// change, so "restore last" always means the state before the most
// recent change. 0600 throughout: the network config holds the PPPoE
// password.
func (s *Service) saveLastBackup() error {
	dir := s.Sys.LastBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("备份上次配置失败，已中止: %w", err)
	}
	for _, f := range configFiles {
		b, err := os.ReadFile(s.Sys.Path("/etc/config/" + f))
		if err != nil {
			return fmt.Errorf("备份上次配置失败，已中止: %w", err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			return fmt.Errorf("备份上次配置失败，已中止: %w", err)
		}
	}
	return nil
}

// HasLastBackup reports whether a restorable last configuration exists.
func (s *Service) HasLastBackup() bool {
	for _, f := range configFiles {
		if _, err := os.Stat(filepath.Join(s.Sys.LastBackupDir(), f)); err != nil {
			return false
		}
	}
	return true
}

// RestoreLast puts back the configuration from before the most recent
// change. It applies immediately under the same 90-second safety net,
// and the pre-restore state becomes the new "last", so the restore is
// itself undoable from the same menu entry.
func (s *Service) RestoreLast(ctx context.Context) (string, error) {
	if !s.HasLastBackup() {
		return "", fmt.Errorf("没有可恢复的上次配置")
	}
	saved := map[string][]byte{}
	for _, f := range configFiles {
		b, err := os.ReadFile(filepath.Join(s.Sys.LastBackupDir(), f))
		if err != nil {
			return "", fmt.Errorf("读取上次配置失败: %w", err)
		}
		saved[f] = b
	}
	gen := newGeneration()
	if err := s.backupNetwork(gen); err != nil {
		return "", err
	}
	// Whole-file restore, like the safety-net watcher: uci cannot
	// express replacing a package wholesale, and merging would leave
	// residue from the configuration being undone.
	for _, f := range configFiles {
		if err := os.WriteFile(s.Sys.Path("/etc/config/"+f), saved[f], 0o600); err != nil {
			return "", err
		}
	}
	s.Sys.UCIRevert(ctx, configFiles...)
	for _, f := range configFiles {
		_ = os.Remove(s.Sys.Path("/tmp/.uci/" + f))
	}
	if err := s.armRollback(gen); err != nil {
		if rerr := s.restoreBackup(gen); rerr != nil {
			return "", fmt.Errorf("%v；且恢复备份失败: %w", err, rerr)
		}
		return "", fmt.Errorf("%v；已恢复原配置", err)
	}
	if err := s.restartServices(ctx); err != nil {
		return "", fmt.Errorf("%w（90 秒内未确认将自动恢复旧配置）", err)
	}
	return "上次配置已立即恢复。\n\n安全网：90 秒内确认保留；未确认将自动恢复到恢复前的配置。", nil
}

// DefaultWANPort picks the factory WAN port: a port named wan/sfp-wan,
// else eth1 (ZeroWrt x86 convention: eth0 LAN, eth1 WAN), else the
// second port. "" means single-port, all LAN.
func DefaultWANPort(ports []string) string {
	if len(ports) < 2 {
		return ""
	}
	for _, want := range []string{"wan", "sfp-wan", "eth1"} {
		for _, p := range ports {
			if p == want {
				return p
			}
		}
	}
	return ports[1]
}

// RestoreDefaultNetwork returns the wizard-managed network configuration
// to ZeroWrt factory defaults: LAN 10.0.0.1/24, default port binding,
// WAN DHCP, no PPPoE/bypass residue, LAN DHCP services on. It touches
// nothing else: no factory reset, plugins and appearance stay.
func (s *Service) RestoreDefaultNetwork(ctx context.Context) (string, error) {
	ports := s.Sys.Ports()
	if wan := DefaultWANPort(ports); wan != "" {
		return s.ApplyNetwork(ctx, domain.NetworkPlan{
			Mode: domain.ModeDHCP, WANPort: wan, LANIP: "10.0.0.1", Prefix: 24,
		})
	}
	// Single port: all LAN at the default address, WAN off, DHCP on,
	// no gateway/DNS residue. One transaction, one safety net.
	if len(ports) == 0 {
		return "", fmt.Errorf("未检测到物理网口")
	}
	sys := s.Sys
	netShow, err := sys.UCIShow(ctx, "network")
	if err != nil {
		return "", err
	}
	bridge := system.SectionByName(netShow, "network", "device", "br-lan")
	if bridge == "" {
		return "", fmt.Errorf("未找到 br-lan 桥设备，已中止")
	}
	gen := newGeneration()
	if err := s.backupNetwork(gen); err != nil {
		return "", err
	}
	t := &tx{svc: s, ctx: ctx}
	t.del("network." + bridge + ".ports")
	t.addList("network."+bridge+".ports", ports[0])
	t.set("network.lan.device", "br-lan")
	t.set("network.lan.proto", "static")
	t.del("network.lan.ipaddr")
	t.del("network.lan.netmask")
	t.addList("network.lan.ipaddr", "10.0.0.1/24")
	t.del("network.lan.gateway")
	t.del("network.lan.dns")
	t.del("network.lan.defaultroute")
	t.set("network.lan.ip6assign", "60")
	t.set("network.wan.proto", "none")
	t.del("network.wan.device")
	t.del("network.wan.username")
	t.del("network.wan.password")
	t.set("network.wan6.proto", "none")
	t.del("network.wan6.device")
	t.del("dhcp.lan.ignore")
	t.set("dhcp.lan.dhcpv4", "server")
	t.set("dhcp.lan.dhcpv6", "server")
	t.set("dhcp.lan.ra", "server")
	t.del("dhcp.lan.ndp")
	t.del("dhcp.lan.dhcp_option")
	start, limit := domain.DHCPPool(24)
	t.set("dhcp.lan.start", fmt.Sprint(start))
	t.set("dhcp.lan.limit", fmt.Sprint(limit))
	if t.err != nil {
		sys.UCIRevert(ctx, configFiles...)
		return "", fmt.Errorf("写入默认网络配置失败，已撤销暂存修改: %w", t.err)
	}
	if err := sys.UCICommit(ctx, configFiles...); err != nil {
		sys.UCIRevert(ctx, configFiles...)
		return "", fmt.Errorf("提交默认网络配置失败: %w", err)
	}
	if err := s.armRollback(gen); err != nil {
		if rerr := s.restoreBackup(gen); rerr != nil {
			return "", fmt.Errorf("%v；且恢复备份失败: %w", err, rerr)
		}
		return "", fmt.Errorf("%v；已恢复原配置", err)
	}
	if err := s.restartServices(ctx); err != nil {
		return "", fmt.Errorf("%w（90 秒内未确认将自动恢复旧配置）", err)
	}
	return "默认网络配置已立即生效：LAN 10.0.0.1/24，单网口为 LAN。\n\n安全网：90 秒内确认保留；未确认将自动恢复旧配置。", nil
}
