// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"regexp"

	"github.com/MinimaxFlora/setup-wizard/internal/domain"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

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

// officialDefault is the in-program copy of OpenWrt's official default
// network configuration structure, kept as data so the restore write set
// is testable. Sources: netifd's generated network config (lan static
// with ip6assign 60, wan dhcp, wan6 dhcpv6 on @wan), the dnsmasq/odhcpd
// default dhcp config (lan dhcpv4/dhcpv6/ra server, pool start 100
// limit 150, leasetime 12h, wan ignore), and fw4's shipped firewall
// config (defaults input/forward DROP, output ACCEPT, synflood and
// drop_invalid on; lan zone ACCEPT all; wan zone DROP in/forward,
// masq + mtu_fix on; lan->wan forwarding). The one deviation is the
// LAN address: ZeroWrt's factory default 10.0.0.1/24 instead of
// upstream 192.168.1.1/24, matching a firmware reset on this device.
var officialDefault = struct {
	LANIP     string
	Prefix    int
	IP6Assign string
	LeaseTime string
}{
	LANIP:     "10.0.0.1",
	Prefix:    24,
	IP6Assign: "60",
	LeaseTime: "12h",
}

var defaultsSectionRe = regexp.MustCompile(`(?m)^firewall\.(@defaults\[\d+\]|[A-Za-z0-9_]+)=defaults$`)

// RestoreDefaultNetwork returns the network/dhcp/firewall configuration
// to the official OpenWrt default state (officialDefault above), with
// the default port binding. There is deliberately no "restore last
// configuration": the previous state may itself be broken, the official
// default is the one known-good target. It touches nothing else: no
// factory reset, plugins, mirror and appearance stay. Applies
// immediately after full validation; no rollback timer.
func (s *Service) RestoreDefaultNetwork(ctx context.Context) (string, error) {
	sys := s.Sys
	ports := sys.Ports()
	if len(ports) == 0 {
		return "", fmt.Errorf("未检测到物理网口")
	}
	wan := DefaultWANPort(ports)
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
		return "", fmt.Errorf("未找到 br-lan 桥设备，已中止")
	}
	if system.HasBridgeVLAN(netShow) {
		return "", fmt.Errorf("检测到 bridge-vlan 配置，恢复默认暂不支持该拓扑，已中止（请在 LuCI 中调整）")
	}
	lanZone := system.SectionByName(fwShow, "firewall", "zone", "lan")
	wanZone := system.SectionByName(fwShow, "firewall", "zone", "wan")
	if lanZone == "" || wanZone == "" {
		return "", fmt.Errorf("未找到防火墙 lan/wan 区域，已中止")
	}
	defaults := ""
	if m := defaultsSectionRe.FindStringSubmatch(fwShow); m != nil {
		defaults = m[1]
	}

	t := &tx{svc: s, ctx: ctx}
	if defaults == "" {
		id, err := sys.UCIAdd(ctx, "firewall", "defaults")
		if err == nil && id == "" {
			err = fmt.Errorf("uci add 未返回 section id")
		}
		if err != nil {
			sys.UCIRevert(ctx, configFiles...)
			return "", fmt.Errorf("创建防火墙 defaults 失败: %w", err)
		}
		defaults = id
	}
	if !system.ForwardingExists(fwShow) {
		id, err := sys.UCIAdd(ctx, "firewall", "forwarding")
		if err == nil && id == "" {
			err = fmt.Errorf("uci add 未返回 section id")
		}
		if err != nil {
			sys.UCIRevert(ctx, configFiles...)
			return "", fmt.Errorf("创建 lan->wan 转发失败: %w", err)
		}
		t.set("firewall."+id+".src", "lan")
		t.set("firewall."+id+".dest", "wan")
	}
	s.writeOfficialDefault(t, bridge, lanZone, wanZone, defaults, ports, wan)
	if err := s.commitAndRestart(ctx, t, "默认网络配置"); err != nil {
		return "", err
	}
	if wan == "" {
		return "默认网络配置已立即生效：LAN 10.0.0.1/24，单网口为 LAN。\n请用 10.0.0.1 重连。", nil
	}
	return fmt.Sprintf("默认网络配置已立即生效：LAN 10.0.0.1/24，%s 为 WAN 口（DHCP），其余为 LAN。\n请用 10.0.0.1 重连。", wan), nil
}

// writeOfficialDefault stages the complete official-default write set.
func (s *Service) writeOfficialDefault(t *tx, bridge, lanZone, wanZone, defaults string, ports []string, wan string) {
	d := officialDefault
	// network: br-lan bridge with every non-WAN port, lan static.
	t.del("network." + bridge + ".ports")
	for _, port := range ports {
		if port != wan {
			t.addList("network."+bridge+".ports", port)
		}
	}
	t.set("network.lan.device", "br-lan")
	t.set("network.lan.proto", "static")
	t.del("network.lan.ipaddr")
	t.del("network.lan.netmask")
	t.addList("network.lan.ipaddr", fmt.Sprintf("%s/%d", d.LANIP, d.Prefix))
	t.del("network.lan.gateway")
	t.del("network.lan.dns")
	t.del("network.lan.defaultroute")
	t.set("network.lan.ip6assign", d.IP6Assign)
	// network: wan dhcp / wan6 dhcpv6, no PPPoE or bypass residue.
	if wan == "" {
		t.set("network.wan.proto", "none")
		t.del("network.wan.device")
		t.set("network.wan6.proto", "none")
		t.del("network.wan6.device")
	} else {
		t.set("network.wan.device", wan)
		t.set("network.wan.proto", "dhcp")
		t.set("network.wan6.proto", "dhcpv6")
		t.set("network.wan6.device", "@wan")
	}
	t.del("network.wan.username")
	t.del("network.wan.password")
	t.del("network.wan.dns")
	t.del("network.wan.peerdns")
	t.del("network.wan.ipv6")
	// dhcp: lan serves v4/v6/RA with the official pool, wan ignored.
	t.set("dhcp.lan.interface", "lan")
	t.del("dhcp.lan.ignore")
	t.set("dhcp.lan.dhcpv4", "server")
	t.set("dhcp.lan.dhcpv6", "server")
	t.set("dhcp.lan.ra", "server")
	t.del("dhcp.lan.ndp")
	t.del("dhcp.lan.dhcp_option")
	start, limit := domain.DHCPPool(d.Prefix)
	t.set("dhcp.lan.start", fmt.Sprint(start))
	t.set("dhcp.lan.limit", fmt.Sprint(limit))
	t.set("dhcp.lan.leasetime", d.LeaseTime)
	t.set("dhcp.wan.interface", "wan")
	t.set("dhcp.wan.ignore", "1")
	// firewall: fw4 shipped defaults and zones.
	t.set("firewall."+defaults+".input", "DROP")
	t.set("firewall."+defaults+".output", "ACCEPT")
	t.set("firewall."+defaults+".forward", "DROP")
	t.set("firewall."+defaults+".synflood_protect", "1")
	t.set("firewall."+defaults+".drop_invalid", "1")
	t.del("firewall." + lanZone + ".network")
	t.addList("firewall."+lanZone+".network", "lan")
	t.set("firewall."+lanZone+".input", "ACCEPT")
	t.set("firewall."+lanZone+".output", "ACCEPT")
	t.set("firewall."+lanZone+".forward", "ACCEPT")
	t.del("firewall." + lanZone + ".masq")
	t.del("firewall." + wanZone + ".network")
	t.addList("firewall."+wanZone+".network", "wan")
	t.addList("firewall."+wanZone+".network", "wan6")
	t.set("firewall."+wanZone+".input", "DROP")
	t.set("firewall."+wanZone+".output", "ACCEPT")
	t.set("firewall."+wanZone+".forward", "DROP")
	t.set("firewall."+wanZone+".masq", "1")
	t.set("firewall."+wanZone+".mtu_fix", "1")
}
