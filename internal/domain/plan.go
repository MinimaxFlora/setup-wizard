// SPDX-License-Identifier: MIT
// Package domain holds pure, testable plan types and validation rules.
package domain

import (
	"fmt"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"net"
	"strings"
)

// Mode is the router role the network guide applies.
type Mode string

const (
	ModeDHCP   Mode = "dhcp"
	ModePPPoE  Mode = "pppoe"
	ModeBypass Mode = "bypass"
)

// LabelKey returns the i18n key for the mode's menu label; the domain
// stays language-free and the presentation layer translates.
func (m Mode) LabelKey() string {
	switch m {
	case ModeDHCP:
		return "guide.mode_dhcp"
	case ModePPPoE:
		return "guide.mode_pppoe"
	case ModeBypass:
		return "guide.mode_bypass"
	default:
		return string(m)
	}
}

// NetworkPlan is one complete, validated-before-apply network change.
type NetworkPlan struct {
	Mode     Mode
	WANPort  string // physical port for dhcp/pppoe; "" or "none" for bypass
	LANIP    string
	Prefix   int // LAN prefix length, 8..30
	Gateway  string
	DNS      []string
	PPPoE    string
	Secret   string
	Masq     bool // bypass only: masquerade on the LAN (outgoing) zone
	KeepDHCP bool // bypass only: serve DHCP from this box instead of the main router
}

// ValidIPv4 reports whether s is a dotted-quad IPv4 address.
func ValidIPv4(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && ip.To4() != nil && strings.Count(s, ".") == 3
}

// MaskToPrefix converts a dotted netmask to a prefix length.
func MaskToPrefix(mask string) (int, error) {
	ip := net.ParseIP(mask)
	if ip == nil || ip.To4() == nil {
		return 0, i18n.Errf("domain.mask_format", mask)
	}
	ones, bits := net.IPMask(ip.To4()).Size()
	if bits == 0 {
		return 0, i18n.Errf("domain.mask_unsupported", mask)
	}
	return ones, nil
}

// PrefixToMask renders a prefix length as a dotted netmask.
func PrefixToMask(prefix int) string {
	if prefix < 0 || prefix > 32 {
		return ""
	}
	return net.IP(net.CIDRMask(prefix, 32)).String()
}

func subnetOf(ip string, prefix int) *net.IPNet {
	_, n, err := net.ParseCIDR(fmt.Sprintf("%s/%d", ip, prefix))
	if err != nil {
		return nil
	}
	return n
}

func isNetworkOrBroadcast(ip string, prefix int) bool {
	n := subnetOf(ip, prefix)
	if n == nil {
		return true
	}
	addr := net.ParseIP(ip).To4()
	if addr.Equal(n.IP.To4()) {
		return true
	}
	bcast := make(net.IP, 4)
	for i := 0; i < 4; i++ {
		bcast[i] = n.IP.To4()[i] | ^n.Mask[i]
	}
	return addr.Equal(bcast)
}

// Validate checks the plan in isolation; port existence is checked by
// ValidatePorts because it needs the live port list.
func (p NetworkPlan) Validate() error {
	switch p.Mode {
	case ModeDHCP, ModePPPoE, ModeBypass:
	default:
		return i18n.Errf("domain.unknown_mode", string(p.Mode))
	}
	if !ValidIPv4(p.LANIP) {
		return i18n.Errf("domain.lan_ip_format", p.LANIP)
	}
	if p.Prefix < 8 || p.Prefix > 30 {
		return i18n.Errf("domain.lan_prefix", p.Prefix)
	}
	if isNetworkOrBroadcast(p.LANIP, p.Prefix) {
		return i18n.Errf("domain.lan_network_broadcast", p.LANIP, p.Prefix)
	}
	for _, dns := range p.DNS {
		if !ValidIPv4(dns) {
			return i18n.Errf("domain.dns_format", dns)
		}
	}
	switch p.Mode {
	case ModeDHCP:
		// The WAN address, gateway and DNS all come from the upstream DHCP
		// server; a LAN gateway here would fight the default route.
		if p.Gateway != "" {
			return i18n.Errf("domain.dhcp_no_gateway")
		}
		if p.WANPort == "" || p.WANPort == "none" {
			return i18n.Errf("domain.dhcp_needs_wan")
		}
	case ModePPPoE:
		if p.Gateway != "" {
			return i18n.Errf("domain.pppoe_no_gateway")
		}
		if p.WANPort == "" || p.WANPort == "none" {
			return i18n.Errf("domain.pppoe_needs_wan")
		}
		if strings.TrimSpace(p.PPPoE) == "" || p.Secret == "" {
			return i18n.Errf("domain.pppoe_empty")
		}
		if strings.ContainsAny(p.PPPoE+p.Secret, "\r\n") {
			return i18n.Errf("domain.pppoe_newline")
		}
	case ModeBypass:
		if p.WANPort != "" && p.WANPort != "none" {
			return i18n.Errf("domain.bypass_no_wan")
		}
		if !ValidIPv4(p.Gateway) {
			return i18n.Errf("domain.bypass_needs_gateway")
		}
		if p.Gateway == p.LANIP {
			return i18n.Errf("domain.bypass_same_ip")
		}
		n := subnetOf(p.LANIP, p.Prefix)
		if n == nil || !n.Contains(net.ParseIP(p.Gateway)) {
			return i18n.Errf("domain.gateway_outside", p.Gateway, p.LANIP, p.Prefix)
		}
		if isNetworkOrBroadcast(p.Gateway, p.Prefix) {
			return i18n.Errf("domain.gateway_network_broadcast", p.Gateway)
		}
	}
	return nil
}

// ValidatePorts checks the plan against the physical ports present.
func (p NetworkPlan) ValidatePorts(ports []string) error {
	if len(ports) == 0 {
		return i18n.Errf("domain.no_ports")
	}
	if p.Mode == ModeBypass {
		return nil
	}
	found := false
	for _, port := range ports {
		if port == p.WANPort {
			found = true
		}
	}
	if !found {
		return i18n.Errf("domain.wan_not_exist", p.WANPort, strings.Join(ports, ", "))
	}
	if len(ports) < 2 {
		return i18n.Errf("domain.keep_one_lan", ports[0])
	}
	return nil
}

// LANPorts returns the ports that belong in the br-lan bridge.
func (p NetworkPlan) LANPorts(ports []string) []string {
	var lan []string
	for _, port := range ports {
		if p.Mode == ModeBypass || port != p.WANPort {
			lan = append(lan, port)
		}
	}
	return lan
}

// ParseDNS splits a user-typed DNS list on spaces, commas and semicolons.
func ParseDNS(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == ',' || r == ';' || r == '\t'
	})
	var out []string
	for _, f := range fields {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// UpdateAvailable reports whether the latest release differs from the
// running version. The project re-releases a single v1.0.0 tag, so a
// numeric "newer than" check would wrongly refuse devices still on a
// pre-reset build; any different tag is the update to take.
func UpdateAvailable(tag, current string) bool {
	return strings.TrimPrefix(tag, "v") != strings.TrimPrefix(current, "v")
}

// CompareVersion compares dotted numeric versions: -1, 0 or 1.
func CompareVersion(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	pb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			fmt.Sscanf(pa[i], "%d", &x)
		}
		if i < len(pb) {
			fmt.Sscanf(pb[i], "%d", &y)
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// DHCPPool returns the LAN DHCP pool offset/limit for a prefix, following
// the iStoreOS quickstart range rule: start at .100 when the subnet is
// roomy, otherwise shrink toward the network address, always inside the
// subnet and clear of the broadcast address.
func DHCPPool(prefix int) (start, limit int) {
	hosts := 1 << (32 - prefix)
	switch {
	case hosts >= 256:
		return 100, 150
	case hosts >= 64:
		return 10, hosts - 15
	case hosts >= 16:
		return 2, hosts - 3
	default:
		return 2, 1
	}
}
