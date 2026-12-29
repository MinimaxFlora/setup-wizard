// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchTag(t *testing.T) {
	cases := map[string]string{
		"x86_64": "x64", "amd64": "x64",
		"aarch64_cortex-a53": "arm64", "arm64": "arm64",
	}
	for raw, want := range cases {
		got, err := ArchTag(raw)
		if err != nil || got != want {
			t.Fatalf("ArchTag(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := ArchTag("mipsel_24kc"); err == nil {
		t.Fatal("ArchTag(mips) should fail")
	}
	for raw, want := range map[string]string{
		"x86_64":             "zerotools_1.0.0-r1_x86_64.apk",
		"aarch64_generic":    "zerotools_1.0.0-r1_aarch64_generic.apk",
		"aarch64_cortex-a53": "zerotools_1.0.0-r1_aarch64_cortex-a53.apk",
	} {
		if asset, err := SelfUpdateAsset(raw, "1.0.0"); err != nil || asset != want {
			t.Errorf("SelfUpdateAsset(%q) = %q, %v; want %q", raw, asset, err, want)
		}
	}
}

func TestIsPortName(t *testing.T) {
	for _, ok := range []string{"eth0", "eth1", "lan1", "lan4", "wan", "sfp-lan", "sfp-wan", "enp3s0"} {
		if !IsPortName(ok) {
			t.Errorf("%s should be a port", ok)
		}
	}
	for _, bad := range []string{"eth0.1", "br-lan", "veth0", "tun0", "wg0", "wlan0", "lo", "docker0", "ppp0"} {
		if IsPortName(bad) {
			t.Errorf("%s should not be a port", bad)
		}
	}
}

func TestSectionByName(t *testing.T) {
	show := "network.@device[0]=device\nnetwork.@device[0].name='br-lan'\n" +
		"firewall.lan=zone\nfirewall.lan.name='lan'\n" +
		"firewall.@zone[1]=zone\nfirewall.@zone[1].name='wan'\n"
	if got := SectionByName(show, "network", "device", "br-lan"); got != "@device[0]" {
		t.Fatalf("bridge = %q", got)
	}
	if got := SectionByName(show, "firewall", "zone", "lan"); got != "lan" {
		t.Fatalf("named zone = %q", got)
	}
	if got := SectionByName(show, "firewall", "zone", "wan"); got != "@zone[1]" {
		t.Fatalf("anon zone = %q", got)
	}
	if got := SectionByName(show, "firewall", "zone", "guest"); got != "" {
		t.Fatalf("missing zone = %q", got)
	}
}

func TestForwardingExists(t *testing.T) {
	show := "firewall.@forwarding[0].src='lan'\nfirewall.@forwarding[0].dest='wan'\n"
	if !ForwardingExists(show) {
		t.Fatal("forwarding not detected")
	}
	if ForwardingExists("firewall.@forwarding[0].src='lan'\n") {
		t.Fatal("half forwarding must not count")
	}
}

func TestRedact(t *testing.T) {
	sys := New()
	_, err := sys.Run(context.Background(), "false", "set", "network.wan.password=secret123")
	if err == nil || strings.Contains(err.Error(), "secret123") {
		t.Fatalf("secret leaked in error: %v", err)
	}
	if !strings.Contains(err.Error(), "password=***") {
		t.Fatalf("redaction missing: %v", err)
	}
}

func TestVerifySHA256(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.run")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum, err := SHA256File(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file+".sha256", []byte(sum+"  a.run\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(file, file+".sha256"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(file, file+".sha256"); err == nil {
		t.Fatal("tampered file must fail verification")
	}
}

// TestSaveSettingsCreatesConfigFile: first-run save must create /etc/config/zerotools, then write through uci.
func TestSaveSettingsCreatesConfigFile(t *testing.T) {
	root := t.TempDir()
	sys := New()
	sys.Root = root
	var calls []string
	sys.Exec = func(ctx context.Context, stdin, name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if strings.Contains(strings.Join(args, " "), "-q get") {
			return "", nil
		}
		return "", nil
	}
	if got := sys.LoadSettings(context.Background()); got.Mirror != "" {
		t.Fatalf("missing config must read as defaults, got %+v", got)
	}
	if err := sys.SetMirrorID(context.Background(), "gh-proxy"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "etc/config/zerotools")); err != nil {
		t.Fatalf("config file not created: %v", err)
	}
	joined := strings.Join(calls, "\n")
	for _, want := range []string{
		"uci set zerotools.settings=settings",
		"uci set zerotools.settings.mirror=gh-proxy",
		"uci commit zerotools",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in:\n%s", want, joined)
		}
	}
	if err := sys.SaveSettings(context.Background(), map[string]string{
		"skin": "graphite", "theme": "light", "icons": "ascii",
	}); err != nil {
		t.Fatal(err)
	}
}

// CPU usage is a delta between /proc/stat samples, never a fixed value.
func TestCPUSamplerDelta(t *testing.T) {
	root := t.TempDir()
	stat := filepath.Join(root, "proc/stat")
	if err := os.MkdirAll(filepath.Dir(stat), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(s string) {
		if err := os.WriteFile(stat, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cpu  100 0 100 800 0 0 0 0 0 0\ncpu0 1 2 3 4\n")
	sampler := (&System{Root: root}).NewCPUSampler()
	if _, ok := sampler.Sample(); ok {
		t.Fatal("first sample has no baseline")
	}
	write("cpu  150 0 150 900 0 0 0 0 0 0\n")
	pct, ok := sampler.Sample()
	if !ok || pct != 50 {
		t.Fatalf("pct=%v ok=%v, want 50 true", pct, ok)
	}
}
