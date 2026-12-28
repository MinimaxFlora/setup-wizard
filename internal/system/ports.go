// SPDX-License-Identifier: MIT
package system

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"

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
