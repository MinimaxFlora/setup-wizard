// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"regexp"

	"github.com/MinimaxFlora/zerotools/internal/domain"
	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/system"
)

// DefaultWANPort prefers wan/sfp-wan/eth1, else the second port; "" means single-port all-LAN.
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

// officialDefault mirrors OpenWrt's shipped defaults, except LAN is ZeroWrt's factory 10.0.0.1/24.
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

// RestoreDefaultNetwork targets only the official default, never the possibly-broken previous state.
func (s *Service) RestoreDefaultNetwork(ctx context.Context) (string, error) {
	sys := s.Sys
	ports := sys.Ports()
	if len(ports) == 0 {
		return "", i18n.Errf("domain.no_ports")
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
		return "", i18n.Errf("restore.no_bridge")
	}
	if system.HasBridgeVLAN(netShow) {
		return "", i18n.Errf("restore.bridge_vlan")
	}
	lanZone := system.SectionByName(fwShow, "firewall", "zone", "lan")
	wanZone := system.SectionByName(fwShow, "firewall", "zone", "wan")
	if lanZone == "" || wanZone == "" {
		return "", i18n.Errf("restore.no_fw_zone")
	}
	defaults := ""
	if m := defaultsSectionRe.FindStringSubmatch(fwShow); m != nil {
		defaults = m[1]
	}

	t := &tx{svc: s, ctx: ctx}
	if defaults == "" {
		id, err := sys.UCIAdd(ctx, "firewall", "defaults")
		if err == nil && id == "" {
			err = i18n.Errf("restore.add_no_id")
		}
		if err != nil {
			sys.UCIRevert(ctx, configFiles...)
			return "", i18n.Wrap("restore.defaults_failed", err)
		}
		defaults = id
	}
	if !system.ForwardingExists(fwShow) {
		id, err := sys.UCIAdd(ctx, "firewall", "forwarding")
		if err == nil && id == "" {
			err = i18n.Errf("restore.add_no_id")
		}
		if err != nil {
			sys.UCIRevert(ctx, configFiles...)
			return "", i18n.Wrap("restore.forwarding_failed", err)
		}
		t.set("firewall."+id+".src", "lan")
		t.set("firewall."+id+".dest", "wan")
	}
	s.writeOfficialDefault(t, bridge, lanZone, wanZone, defaults, ports, wan)
	if err := s.commitAndRestart(ctx, t, "label.default_network"); err != nil {
		return "", err
	}
	if wan == "" {
		return s.T("restore.applied_single"), nil
	}
	return s.T("restore.applied_wan", wan), nil
}

func (s *Service) writeOfficialDefault(t *tx, bridge, lanZone, wanZone, defaults string, ports []string, wan string) {
	d := officialDefault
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
	t.set("dhcp.lan.interface", "lan")
	t.del("dhcp.lan.ignore")
	t.set("dhcp.lan.dhcpv4", "server")
	t.set("dhcp.lan.dhcpv6", "server")
	t.set("dhcp.lan.ra", "server")
	t.set("dhcp.@dnsmasq[0].filter_aaaa", "0")
	t.del("dhcp.lan.ndp")
	t.del("dhcp.lan.dhcp_option")
	start, limit := domain.DHCPPool(d.Prefix)
	t.set("dhcp.lan.start", fmt.Sprint(start))
	t.set("dhcp.lan.limit", fmt.Sprint(limit))
	t.set("dhcp.lan.leasetime", d.LeaseTime)
	t.set("dhcp.wan.interface", "wan")
	t.set("dhcp.wan.ignore", "1")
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
