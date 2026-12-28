// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"strconv"
	"strings"
)

// Status is one snapshot of the host for the TUI status strip. It is
// collected asynchronously and rendered from memory, never probed in View.
type Status struct {
	Firmware string
	LANIP    string
	LANNet   string // CIDR form, e.g. 10.0.0.1/24
	WANProto string
	WANPort  string
	Arch     string
	ArchTag  string
	Version  string
	MirrorID string
	Ports    []string
}

// LANPrefix returns the configured LAN prefix, defaulting to 24 only when
// the config carries no prefix at all.
func (s *System) LANPrefix(ctx context.Context) int {
	v := s.UCIGet(ctx, "network.lan.ipaddr")
	if fields := strings.Fields(v); len(fields) > 0 {
		if i := strings.LastIndex(fields[0], "/"); i >= 0 {
			if n, err := strconv.Atoi(fields[0][i+1:]); err == nil {
				return n
			}
		}
	}
	if mask := s.UCIGet(ctx, "network.lan.netmask"); mask != "" {
		ones := 0
		for _, part := range strings.Split(mask, ".") {
			n, err := strconv.Atoi(part)
			if err != nil {
				return 24
			}
			for n > 0 {
				ones += n & 1
				n >>= 1
			}
		}
		return ones
	}
	return 24
}

func (s *System) LANIP(ctx context.Context) string {
	v := s.UCIGet(ctx, "network.lan.ipaddr")
	if fields := strings.Fields(v); len(fields) > 0 {
		return strings.Split(fields[0], "/")[0]
	}
	return ""
}

func (s *System) WANProto(ctx context.Context) string {
	return s.UCIGet(ctx, "network.wan.proto")
}

// CollectStatus probes the host once.
func (s *System) CollectStatus(ctx context.Context) Status {
	arch := s.ArchRaw(ctx)
	tag, err := ArchTag(arch)
	if err != nil {
		tag = "unsupported"
	}
	lan := s.LANIP(ctx)
	net := lan
	if lan != "" {
		net = lan + "/" + strconv.Itoa(s.LANPrefix(ctx))
	}
	return Status{
		Firmware: s.FirmwareVersion(),
		LANIP:    lan,
		LANNet:   net,
		WANProto: s.WANProto(ctx),
		WANPort:  s.UCIGet(ctx, "network.wan.device"),
		Arch:     arch,
		ArchTag:  tag,
		Version:  Version,
		MirrorID: s.MirrorID(ctx),
		Ports:    s.Ports(),
	}
}
