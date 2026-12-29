// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"

	"github.com/MinimaxFlora/zerotools/internal/domain"
	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/system"
)

// tx sticks the first write error and skips later writes so callers can revert cleanly.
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

// ApplyNetwork validates before the first write and applies immediately; there is no rollback timer.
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
		return "", i18n.Errf("port.no_bridge")
	}
	if system.HasBridgeVLAN(netShow) {
		return "", i18n.Errf("port.bridge_vlan")
	}
	lanZone := system.SectionByName(fwShow, "firewall", "zone", "lan")
	wanZone := system.SectionByName(fwShow, "firewall", "zone", "wan")
	if lanZone == "" || wanZone == "" {
		return "", i18n.Errf("port.no_fw_zone")
	}

	t := &tx{svc: s, ctx: ctx}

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

	if err := s.commitAndRestart(ctx, t, "label.network_config"); err != nil {
		return "", err
	}
	return s.T("guide.applied", p.LANIP, p.Prefix), nil
}

// applyMainRouter clears every bypass leftover so mode switches never strand stale settings.
func (s *Service) applyMainRouter(t *tx, p domain.NetworkPlan, lanZone, wanZone string) {
	t.set("network.wan.device", p.WANPort)
	t.del("network.lan.gateway")
	t.del("network.lan.dns")
	t.del("network.lan.defaultroute")
	t.set("network.lan.ip6assign", "60")
	t.del("dhcp.lan.dhcp_option")
	t.del("network.wan.dns")
	t.del("network.wan.peerdns")
	t.del("dhcp.lan.ignore")
	t.set("dhcp.lan.dhcpv4", "server")
	t.set("dhcp.lan.dhcpv6", "server")
	t.set("dhcp.lan.ra", "server")
	t.set("dhcp.@dnsmasq[0].filter_aaaa", "0")
	t.del("dhcp.lan.ndp")
	start, limit := domain.DHCPPool(p.Prefix)
	t.set("dhcp.lan.start", fmt.Sprint(start))
	t.set("dhcp.lan.limit", fmt.Sprint(limit))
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
		// Hand clients this box as gateway/DNS so traffic passes through it; the main router's DHCP must be off.
		t.del("dhcp.lan.ignore")
		t.set("dhcp.lan.dhcpv4", "server")
		t.del("dhcp.lan.dhcp_option")
		t.addList("dhcp.lan.dhcp_option", "3,"+p.LANIP)
		t.addList("dhcp.lan.dhcp_option", "6,"+p.LANIP)
		start, limit := domain.DHCPPool(p.Prefix)
		t.set("dhcp.lan.start", fmt.Sprint(start))
		t.set("dhcp.lan.limit", fmt.Sprint(limit))
	} else {
		t.set("dhcp.lan.ignore", "1")
		t.set("dhcp.lan.dhcpv4", "disabled")
	}
	// ignore=1 only stops dnsmasq; odhcpd would keep sending RA/DHCPv6.
	t.set("dhcp.lan.dhcpv6", "disabled")
	t.set("dhcp.lan.ra", "disabled")
	t.set("dhcp.lan.ndp", "disabled")
	// Side-router IPv6 is off as a set; leaving bypass via guide/restore clears the filter.
	t.set("dhcp.@dnsmasq[0].filter_aaaa", "1")

	// Masq sits on the outgoing zone; one-arm bypass traffic leaves via LAN.
	masq := "0"
	if p.Masq {
		masq = "1"
	}
	t.set("firewall."+lanZone+".masq", masq)
}

// ToggleIPv6 refuses enabling in bypass mode: a side router must not advertise itself.
func (s *Service) ToggleIPv6(ctx context.Context, enable bool) (string, error) {
	sys := s.Sys
	bypass := sys.WANProto(ctx) == "none"
	if enable && bypass {
		return "", i18n.Errf("ipv6.bypass_refused")
	}
	t := &tx{svc: s, ctx: ctx}
	if enable {
		t.set("network.wan.ipv6", "1")
		t.set("network.wan6.proto", "dhcpv6")
		t.set("network.wan6.device", "@wan")
		t.set("network.lan.ip6assign", "60")
		t.set("dhcp.lan.dhcpv6", "server")
		t.set("dhcp.lan.ra", "server")
		t.set("dhcp.@dnsmasq[0].filter_aaaa", "0")
	} else {
		t.set("network.wan.ipv6", "0")
		t.set("network.wan6.proto", "none")
		// LuCI's disabled ip6assign is the empty value, i.e. no option at all.
		t.del("network.lan.ip6assign")
		t.set("dhcp.lan.dhcpv6", "disabled")
		t.set("dhcp.lan.ra", "disabled")
		t.set("dhcp.@dnsmasq[0].filter_aaaa", "1")
	}
	if t.err != nil {
		sys.UCIRevert(ctx, "network", "dhcp")
		return "", i18n.Wrap("ipv6.write_failed", t.err)
	}
	if err := sys.UCICommit(ctx, "network", "dhcp"); err != nil {
		sys.UCIRevert(ctx, "network", "dhcp")
		return "", err
	}
	// Reload, never restart, network: restart tears down br-lan and kills LuCI/ttyd sessions.
	if _, err := sys.Run(ctx, sys.Path("/etc/init.d/network"), "reload"); err != nil {
		return "", err
	}
	if _, err := sys.Run(ctx, sys.Path("/etc/init.d/odhcpd"), "restart"); err != nil {
		return "", err
	}
	// filter_aaaa is baked into the generated dnsmasq config; dnsmasq holds no LAN address, so restarting it is safe.
	if _, err := sys.Run(ctx, sys.Path("/etc/init.d/dnsmasq"), "restart"); err != nil {
		return "", err
	}
	if enable {
		return s.T("ipv6.enabled"), nil
	}
	return s.T("ipv6.disabled"), nil
}

// ApplyPortBinding applies immediately with no rollback timer; wanPort "none" makes every port LAN.
func (s *Service) ApplyPortBinding(ctx context.Context, wanPort string) (string, error) {
	sys := s.Sys
	ports := sys.Ports()
	if len(ports) == 0 {
		return "", i18n.Errf("domain.no_ports")
	}
	if wanPort != "none" {
		found := false
		for _, p := range ports {
			if p == wanPort {
				found = true
			}
		}
		if !found {
			return "", i18n.Errf("port.not_exist", wanPort, fmt.Sprint(ports))
		}
		if len(ports) < 2 {
			return "", i18n.Errf("port.single_must_lan", ports[0])
		}
	}
	netShow, err := sys.UCIShow(ctx, "network")
	if err != nil {
		return "", err
	}
	bridge := system.SectionByName(netShow, "network", "device", "br-lan")
	if bridge == "" {
		return "", i18n.Errf("port.no_bridge")
	}
	if system.HasBridgeVLAN(netShow) {
		return "", i18n.Errf("port.bridge_vlan")
	}

	t := &tx{svc: s, ctx: ctx}
	t.del("network." + bridge + ".ports")
	for _, port := range ports {
		if wanPort == "none" || port != wanPort {
			t.addList("network."+bridge+".ports", port)
		}
	}
	t.set("network.lan.device", "br-lan")
	if wanPort == "none" {
		t.set("network.wan.proto", "none")
		t.del("network.wan.device")
		t.set("network.wan6.proto", "none")
		t.del("network.wan6.device")
	} else {
		t.set("network.wan.device", wanPort)
		// A restored WAN port defaults to DHCP; an existing dhcp/pppoe choice is untouched.
		if proto := sys.WANProto(ctx); proto == "" || proto == "none" {
			t.set("network.wan.proto", "dhcp")
			t.set("network.wan6.proto", "dhcpv6")
			t.set("network.wan6.device", "@wan")
		}
	}
	if err := s.commitAndRestart(ctx, t, "label.port_binding"); err != nil {
		return "", err
	}
	if wanPort == "none" {
		return s.T("port.applied_all_lan"), nil
	}
	return s.T("port.applied_wan", wanPort), nil
}
