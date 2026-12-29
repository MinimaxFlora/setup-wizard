// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"

	"github.com/MinimaxFlora/setup-wizard/internal/domain"
	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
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

// ApplyNetwork validates everything before the first write, stages all
// uci writes, commits and restarts services immediately. There is no
// rollback timer: correctness comes from validation up front, and a
// failed write reverts the staged delta so nothing half-applies.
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

	if err := s.commitAndRestart(ctx, t, "label.network_config"); err != nil {
		return "", err
	}
	return s.T("guide.applied", p.LANIP, p.Prefix), nil
}

// applyMainRouter writes the shared DHCP/PPPoE state, clearing every
// bypass leftover so mode switches never strand stale settings.
func (s *Service) applyMainRouter(t *tx, p domain.NetworkPlan, lanZone, wanZone string) {
	t.set("network.wan.device", p.WANPort)
	t.del("network.lan.gateway")
	t.del("network.lan.dns")
	t.del("network.lan.defaultroute")
	t.set("network.lan.ip6assign", "60")
	t.del("dhcp.lan.dhcp_option")
	t.del("network.wan.dns")
	t.del("network.wan.peerdns")
	// Restore LAN DHCP service that bypass mode switched off.
	t.del("dhcp.lan.ignore")
	t.set("dhcp.lan.dhcpv4", "server")
	t.set("dhcp.lan.dhcpv6", "server")
	t.set("dhcp.lan.ra", "server")
	t.del("dhcp.lan.ndp")
	// Keep the DHCP pool inside the (possibly new) LAN subnet.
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
		return "", i18n.Errf("ipv6.bypass_refused")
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
		return "", i18n.Wrap("ipv6.write_failed", t.err)
	}
	if err := sys.UCICommit(ctx, "network", "dhcp"); err != nil {
		sys.UCIRevert(ctx, "network", "dhcp")
		return "", err
	}
	// Never restart the whole network service here: that tears down
	// br-lan and kills the user's LuCI/ttyd session for a WAN6-only
	// change. Reload makes netifd reconcile only changed interfaces;
	// odhcpd restart applies the LAN DHCPv6/RA change.
	if _, err := sys.Run(ctx, sys.Path("/etc/init.d/network"), "reload"); err != nil {
		return "", err
	}
	if _, err := sys.Run(ctx, sys.Path("/etc/init.d/odhcpd"), "restart"); err != nil {
		return "", err
	}
	if enable {
		return s.T("ipv6.enabled"), nil
	}
	return s.T("ipv6.disabled"), nil
}

// ApplyPortBinding rebinds which physical port is WAN (the rest join the
// br-lan bridge), or makes every port LAN when wanPort is "none". It is
// the standalone port screen's transaction: validate first, stage, commit
// and restart immediately. No rollback timer; the confirmation screen
// states the new binding before anything is written.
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
		// Restoring a WAN port after bypass/all-LAN brings DHCP back;
		// an existing pppoe/dhcp choice is left untouched.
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
