// SPDX-License-Identifier: MIT
// Package domain holds pure, testable plan types and validation rules.
package domain

import (
	"fmt"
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

// Label returns the Chinese menu label for the mode.
func (m Mode) Label() string {
	switch m {
	case ModeDHCP:
		return "主路由 · DHCP 自动获取"
	case ModePPPoE:
		return "主路由 · PPPoE 宽带拨号"
	case ModeBypass:
		return "旁路由模式"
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
		return 0, fmt.Errorf("子网掩码格式错误: %s", mask)
	}
	ones, bits := net.IPMask(ip.To4()).Size()
	if bits == 0 {
		return 0, fmt.Errorf("不支持的掩码: %s", mask)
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
		return fmt.Errorf("未知网络模式: %q", string(p.Mode))
	}
	if !ValidIPv4(p.LANIP) {
		return fmt.Errorf("LAN IP 格式错误: %s", p.LANIP)
	}
	if p.Prefix < 8 || p.Prefix > 30 {
		return fmt.Errorf("LAN 前缀长度不合理: /%d（应为 /8–/30）", p.Prefix)
	}
	if isNetworkOrBroadcast(p.LANIP, p.Prefix) {
		return fmt.Errorf("LAN IP 不能是网段地址或广播地址: %s/%d", p.LANIP, p.Prefix)
	}
	for _, dns := range p.DNS {
		if !ValidIPv4(dns) {
			return fmt.Errorf("DNS 格式错误: %s", dns)
		}
	}
	switch p.Mode {
	case ModeDHCP:
		// The WAN address, gateway and DNS all come from the upstream DHCP
		// server; a LAN gateway here would fight the default route.
		if p.Gateway != "" {
			return fmt.Errorf("DHCP 主路由模式不需要填写网关")
		}
		if p.WANPort == "" || p.WANPort == "none" {
			return fmt.Errorf("DHCP 主路由模式需要绑定 WAN 口")
		}
	case ModePPPoE:
		if p.Gateway != "" {
			return fmt.Errorf("PPPoE 主路由模式不需要填写网关")
		}
		if p.WANPort == "" || p.WANPort == "none" {
			return fmt.Errorf("PPPoE 主路由模式需要绑定 WAN 口")
		}
		if strings.TrimSpace(p.PPPoE) == "" || p.Secret == "" {
			return fmt.Errorf("宽带账号密码不能为空")
		}
		if strings.ContainsAny(p.PPPoE+p.Secret, "\r\n") {
			return fmt.Errorf("宽带账号密码不能包含换行")
		}
	case ModeBypass:
		if p.WANPort != "" && p.WANPort != "none" {
			return fmt.Errorf("旁路由模式不绑定 WAN 口")
		}
		if !ValidIPv4(p.Gateway) {
			return fmt.Errorf("旁路由需要主路由 IP 作为网关")
		}
		if p.Gateway == p.LANIP {
			return fmt.Errorf("旁路由 LAN IP 不能与主路由 IP 相同")
		}
		n := subnetOf(p.LANIP, p.Prefix)
		if n == nil || !n.Contains(net.ParseIP(p.Gateway)) {
			return fmt.Errorf("主路由 IP %s 不在 LAN 网段 %s/%d 内", p.Gateway, p.LANIP, p.Prefix)
		}
		if isNetworkOrBroadcast(p.Gateway, p.Prefix) {
			return fmt.Errorf("主路由 IP 不能是网段地址或广播地址: %s", p.Gateway)
		}
	}
	return nil
}

// ValidatePorts checks the plan against the physical ports present.
func (p NetworkPlan) ValidatePorts(ports []string) error {
	if len(ports) == 0 {
		return fmt.Errorf("未检测到物理网口")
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
		return fmt.Errorf("WAN 口 %s 不存在（现有网口: %s）", p.WANPort, strings.Join(ports, ", "))
	}
	if len(ports) < 2 {
		return fmt.Errorf("至少保留一个 LAN 网口，当前只有一个网口 %s", ports[0])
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
