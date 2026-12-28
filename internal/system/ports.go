// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/vishvananda/netlink"
)

// Physical port names across OpenWrt targets: DSA switch ports (lan1..lan4,
// wan, sfp-lan), classic ethernet (eth0, eth1) and predictable names (enp3s0).
var portPattern = regexp.MustCompile(`^(lan\d+|wan\d*|sfp-(lan|wan)\d*|eth\d+|en[a-z0-9]+)$`)

// IsPortName reports whether a netdev name looks like a physical port.
// VLAN sub-interfaces (eth0.1), bridges (br-lan) and virtual devices
// (veth*, tun*, wg*, wlan*) never match.
func IsPortName(name string) bool {
	return portPattern.MatchString(name)
}

// Ports lists physical ethernet ports via netlink, falling back to sysfs
// when netlink is unavailable (containers, mocked tests).
func (s *System) Ports() []string {
	seen := map[string]bool{}
	var ports []string
	if s.Root == "" {
		if links, err := netlink.LinkList(); err == nil {
			for _, l := range links {
				name := l.Attrs().Name
				// Only real devices: bridges and VLANs report other types.
				if l.Type() == "device" && IsPortName(name) && !seen[name] {
					seen[name] = true
					ports = append(ports, name)
				}
			}
		}
	}
	if len(ports) == 0 {
		entries, _ := os.ReadDir(s.Path("/sys/class/net"))
		for _, e := range entries {
			if IsPortName(e.Name()) && !seen[e.Name()] {
				// A sysfs entry without a device link is virtual; test
				// roots fake plain directories, so only enforce on-device.
				if s.Root == "" {
					if _, err := os.Stat(filepath.Join(s.Path("/sys/class/net"), e.Name(), "device")); err != nil {
						continue
					}
				}
				seen[e.Name()] = true
				ports = append(ports, e.Name())
			}
		}
	}
	sort.Slice(ports, func(i, j int) bool { return portLess(ports[i], ports[j]) })
	return ports
}

// portLess sorts lan2 before lan10.
func portLess(a, b string) bool {
	pa, na := splitPort(a)
	pb, nb := splitPort(b)
	if pa != pb {
		return pa < pb
	}
	if na != nb {
		return na < nb
	}
	return a < b
}

func splitPort(s string) (string, int) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	n, _ := strconv.Atoi(s[i:])
	return s[:i], n
}

// DefaultGateway returns the IPv4 default gateway, if any.
func (s *System) DefaultGateway() string {
	if s.Root != "" {
		return ""
	}
	routes, err := netlink.RouteList(nil, netlink.FAMILY_V4)
	if err == nil {
		for _, r := range routes {
			if r.Dst == nil && r.Gw != nil {
				return r.Gw.String()
			}
		}
	}
	return ""
}

// PortInfo is one physical port with its current role and link state,
// for the standalone port-binding screen.
type PortInfo struct {
	Name string
	Role string // "wan" | "lan" | "unassigned" (codes, translated by the UI)
	Link string // "up" | "down" | "unknown" (codes, translated by the UI)
	Mbps int    // negotiated speed when the link is up, 0 when unknown
}

// PortInfos lists physical ports annotated with the role the current
// network config gives them and their carrier state when readable.
func (s *System) PortInfos(ctx context.Context) []PortInfo {
	wan := s.UCIGet(ctx, "network.wan.device")
	lan := map[string]bool{}
	if show, err := s.UCIShow(ctx, "network"); err == nil {
		if bridge := SectionByName(show, "network", "device", "br-lan"); bridge != "" {
			for _, p := range strings.Fields(s.UCIGet(ctx, "network."+bridge+".ports")) {
				lan[p] = true
			}
		}
	}
	var out []PortInfo
	for _, name := range s.Ports() {
		role := "unassigned"
		switch {
		case name == wan:
			role = "wan"
		case lan[name]:
			role = "lan"
		}
		out = append(out, PortInfo{Name: name, Role: role, Link: s.linkState(name), Mbps: s.linkSpeed(name)})
	}
	return out
}

func (s *System) linkState(name string) string {
	if b, err := os.ReadFile(s.Path("/sys/class/net/" + name + "/carrier")); err == nil {
		switch strings.TrimSpace(string(b)) {
		case "1":
			return "up"
		case "0":
			return "down"
		}
	}
	if b, err := os.ReadFile(s.Path("/sys/class/net/" + name + "/operstate")); err == nil {
		switch strings.TrimSpace(string(b)) {
		case "up":
			return "up"
		case "down":
			return "down"
		}
	}
	return "unknown"
}

// linkSpeed reads the negotiated rate from sysfs; down or virtual
// links report -1 or an error and become 0 (unknown).
func (s *System) linkSpeed(name string) int {
	b, err := os.ReadFile(s.Path("/sys/class/net/" + name + "/speed"))
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
