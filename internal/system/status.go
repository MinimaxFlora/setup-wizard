// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"os"
	"strconv"
	"strings"
)

// Status is probed asynchronously and rendered from memory, never probed in View.
type Status struct {
	Firmware string
	Kernel   string
	LANIP    string
	LANNet   string
	WANProto string
	WANPort  string
	Arch     string
	ArchTag  string
	Version  string
	MirrorID string
	Ports    []string
}

// LANPrefix defaults to 24 only when the config carries no prefix at all.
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
		Kernel:   s.KernelVersion(),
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

// KernelVersion reads osrelease; empty when unavailable.
func (s *System) KernelVersion() string {
	b, err := os.ReadFile(s.Path("/proc/sys/kernel/osrelease"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// CPUSampler derives usage from /proc/stat deltas between samples.
type CPUSampler struct {
	sys   *System
	total uint64
	idle  uint64
	ready bool
}

func (s *System) NewCPUSampler() *CPUSampler { return &CPUSampler{sys: s} }

// Sample returns percent busy since the previous call; ok=false on the
// first call (no baseline yet) or when /proc/stat cannot be parsed.
func (c *CPUSampler) Sample() (float64, bool) {
	b, err := os.ReadFile(c.sys.Path("/proc/stat"))
	if err != nil {
		return 0, false
	}
	total, idle, ok := parseCPUStat(string(b))
	if !ok {
		return 0, false
	}
	prevTotal, prevIdle, wasReady := c.total, c.idle, c.ready
	c.total, c.idle, c.ready = total, idle, true
	if !wasReady || total <= prevTotal {
		return 0, false
	}
	busy := float64((total-prevTotal)-(idle-prevIdle)) / float64(total-prevTotal) * 100
	if busy < 0 {
		busy = 0
	}
	if busy > 100 {
		busy = 100
	}
	return busy, true
}

func parseCPUStat(text string) (total, idle uint64, ok bool) {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		for i, f := range fields[1:] {
			n, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				return 0, 0, false
			}
			total += n
			if i == 3 || i == 4 { // idle + iowait
				idle += n
			}
		}
		return total, idle, true
	}
	return 0, 0, false
}
