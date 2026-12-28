// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"

	"github.com/MinimaxFlora/setup-wizard/internal/domain"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// tx collects staged uci writes; the first error sticks and later writes
// are skipped, so ApplyNetwork can revert cleanly.
type tx struct {
	svc *Service
	ctx context.Context
	err error
}

func (t *tx) set(key, value string) {
	if t.err == nil {
		t.err = t.svc.Sys.UCISet(t.ctx, key, value)
	}
}

func (t *tx) del(key string) {
	if t.err == nil {
		t.err = t.svc.Sys.UCIDel(t.ctx, key)
	}
}

func (t *tx) addList(key, value string) {
	if t.err == nil {
		t.err = t.svc.Sys.UCIAddList(t.ctx, key, value)
	}
}

// ApplyNetwork validates everything, backs up, stages all uci writes,
// commits, arms the detached rollback watcher, then restarts services.
// Any failure before commit reverts the staged delta; any failure after
// commit leaves the 120-second rollback armed.
func (s *Service) ApplyNetwork(ctx context.Context, p domain.NetworkPlan) (string, error) {
	sys := s.Sys
	if err := p.Validate(); err != nil {
		return "", err
	}
	ports := sys.Ports()
	if err := p.ValidatePorts(ports); err != nil {
		return "", err
	}
	netShow, err := sys.UCIShow(ctx, "network")
	if err != nil {
		return "", err
	}
	fwShow, err := sys.UCIShow(ctx, "firewall")
	if err != nil {
		return "", err
	}
	bridge := system.SectionByName(netShow, "network", "device", "br-lan")
	if bridge == "" {
		return "", fmt.Errorf("未找到 br-lan 桥设备，无法安全绑定网口，已中止")
	}
	if system.HasBridgeVLAN(netShow) {
		return "", fmt.Errorf("检测到 bridge-vlan 配置，网口绑定暂不支持该拓扑，已中止（请在 LuCI 中调整）")
	}
	lanZone := system.SectionByName(fwShow, "firewall", "zone", "lan")
	wanZone := system.SectionByName(fwShow, "firewall", "zone", "wan")
	if lanZone == "" || wanZone == "" {
		return "", fmt.Errorf("未找到防火墙 lan/wan 区域，已中止")
	}

	gen := newGeneration()
	if err := s.backupNetwork(gen); err != nil {
		return "", err
	}

	t := &tx{svc: s, ctx: ctx}

	// Port binding: LAN ports live in the br-lan bridge device list.
	t.del("network." + bridge + ".ports")
	for _, port := range p.LANPorts(ports) {
		t.addList("network."+bridge+".ports", port)
	}
	t.set("network.lan.device", "br-lan")
	t.set("network.lan.proto", "static")
	// 25.12 expects CIDR list form; a bare address becomes /32.
	t.del("network.lan.ipaddr")
	t.del("network.lan.netmask")
	t.addList("network.lan.ipaddr", fmt.Sprintf("%s/%d", p.LANIP, p.Prefix))

	switch p.Mode {
	case domain.ModeDHCP, domain.ModePPPoE:
		s.applyMainRouter(t, p, lanZone, wanZone)
		if !system.ForwardingExists(fwShow) {
			if id, err := sys.UCIAdd(ctx, "firewall", "forwarding"); err == nil {
				t.set("firewall."+id+".src", "lan")
				t.set("firewall."+id+".dest", "wan")
			} else if t.err == nil {
				t.err = err
			}
		}
	case domain.ModeBypass:
		s.applyBypass(t, p, lanZone)
	}

	if t.err != nil {
		sys.UCIRevert(ctx, configFiles...)
		return "", fmt.Errorf("写入网络配置失败，已撤销暂存修改: %w", t.err)
	}
	if err := sys.UCICommit(ctx, configFiles...); err != nil {
		sys.UCIRevert(ctx, configFiles...)
		return "", fmt.Errorf("提交网络配置失败: %w", err)
	}
	if err := s.armRollback(gen); err != nil {
		// Without a watcher the change is unprotected; restore at once.
		if rerr := s.restoreBackup(gen); rerr != nil {
			return "", fmt.Errorf("%v；且恢复备份失败: %w", err, rerr)
		}
		return "", fmt.Errorf("%v；已恢复原配置", err)
	}
	if err := s.restartServices(ctx); err != nil {
		return "", fmt.Errorf("%w（120 秒内未确认将自动回滚）", err)
	}
	return "网络已应用\n\n若 120 秒内未确认保留，将自动回滚。\n重连后运行 `zerowrt keep` 确认保留。", nil
}

// applyMainRouter writes the shared DHCP/PPPoE state, clearing every
// bypass leftover so mode switches never strand stale settings.
func (s *Service) applyMainRouter(t *tx, p domain.NetworkPlan, lanZone, wanZone string) {
	t.set("network.wan.device", p.WANPort)
	t.del("network.lan.gateway")
	t.del("network.lan.dns")
	// Restore LAN DHCP service that bypass mode switched off.
	t.del("dhcp.lan.ignore")
	t.set("dhcp.lan.dhcpv4", "server")
	t.set("dhcp.lan.dhcpv6", "server")
	t.set("dhcp.lan.ra", "server")
	t.del("dhcp.lan.ndp")
	// NAT belongs on the outgoing (wan) zone in main-router mode.
	t.set("firewall."+lanZone+".masq", "0")
	t.set("firewall."+wanZone+".masq", "1")

	if p.Mode == domain.ModeDHCP {
		t.set("network.wan.proto", "dhcp")
		t.del("network.wan.username")
		t.del("network.wan.password")
		t.del("network.wan.ipv6")
		t.set("network.wan6.proto", "dhcpv6")
		t.set("network.wan6.device", "@wan")
		return
	}
	t.set("network.wan.proto", "pppoe")
	t.set("network.wan.username", p.PPPoE)
	t.set("network.wan.password", p.Secret)
	// PPPoE IPv6 needs an explicit wan6; auto plus wan6 conflict.
	t.set("network.wan.ipv6", "1")
	t.set("network.wan6.proto", "dhcpv6")
	t.set("network.wan6.device", "@wan")
}

// applyBypass writes single-arm side-router state: static LAN with the
// main router as gateway/DNS, no WAN, and every local DHCP/RA service
// off so the main router stays the only address authority.
func (s *Service) applyBypass(t *tx, p domain.NetworkPlan, lanZone string) {
	t.set("network.lan.gateway", p.Gateway)
	dns := p.DNS
	if len(dns) == 0 {
		dns = []string{p.Gateway}
	}
	t.del("network.lan.dns")
	for _, d := range dns {
		t.addList("network.lan.dns", d)
	}
	t.del("network.lan.ip6assign")
	t.set("network.wan.proto", "none")
	t.del("network.wan.device")
	t.del("network.wan.username")
	t.del("network.wan.password")
	t.del("network.wan.ipv6")
	t.set("network.wan6.proto", "none")
	t.del("network.wan6.device")

	if p.KeepDHCP {
		// This box serves DHCP; hand clients itself as gateway/DNS so
		// their traffic actually passes through the side router. The
		// main router's DHCP must be off, or the two will race.
		t.del("dhcp.lan.ignore")
		t.set("dhcp.lan.dhcpv4", "server")
		t.del("dhcp.lan.dhcp_option")
		t.addList("dhcp.lan.dhcp_option", "3,"+p.LANIP)
		t.addList("dhcp.lan.dhcp_option", "6,"+p.LANIP)
	} else {
		t.set("dhcp.lan.ignore", "1")
		t.set("dhcp.lan.dhcpv4", "disabled")
	}
	// ignore=1 only stops dnsmasq; odhcpd would keep sending RA/DHCPv6.
	t.set("dhcp.lan.dhcpv6", "disabled")
	t.set("dhcp.lan.ra", "disabled")
	t.set("dhcp.lan.ndp", "disabled")

	// Masquerading is defined on the outgoing zone; one-arm bypass
	// traffic leaves through the LAN, so the flag belongs there.
	masq := "0"
	if p.Masq {
		masq = "1"
	}
	t.set("firewall."+lanZone+".masq", masq)
}

// ToggleIPv6 switches WAN IPv6 and LAN DHCPv6/RA together. Enabling in
// bypass mode is refused: a side router must not advertise itself.
func (s *Service) ToggleIPv6(ctx context.Context, enable bool) (string, error) {
	sys := s.Sys
	if enable && sys.WANProto(ctx) == "none" {
		return "", fmt.Errorf("旁路由模式下不能开启 IPv6 广播，请先切回主路由模式")
	}
	t := &tx{svc: s, ctx: ctx}
	if enable {
		t.set("network.wan.ipv6", "1")
		t.set("network.wan6.proto", "dhcpv6")
		t.set("network.wan6.device", "@wan")
		t.set("dhcp.lan.dhcpv6", "server")
		t.set("dhcp.lan.ra", "server")
	} else {
		t.set("network.wan.ipv6", "0")
		t.set("network.wan6.proto", "none")
		t.set("dhcp.lan.dhcpv6", "disabled")
		t.set("dhcp.lan.ra", "disabled")
	}
	if t.err != nil {
		sys.UCIRevert(ctx, "network", "dhcp")
		return "", fmt.Errorf("写入 IPv6 配置失败，已撤销暂存修改: %w", t.err)
	}
	if err := sys.UCICommit(ctx, "network", "dhcp"); err != nil {
		sys.UCIRevert(ctx, "network", "dhcp")
		return "", err
	}
	for _, svc := range []string{"network", "odhcpd"} {
		if _, err := sys.Run(ctx, sys.Path("/etc/init.d/"+svc), "restart"); err != nil {
			return "", err
		}
	}
	if enable {
		return "IPv6 已开启", nil
	}
	return "IPv6 已关闭", nil
}
