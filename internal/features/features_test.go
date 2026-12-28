// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MinimaxFlora/setup-wizard/internal/domain"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// recorder is a fake host: it logs every command and answers uci
// show/get from fixtures, so tests assert exact UCI writes.
type recorder struct {
	calls   []string
	network string
	fire    string
	gets    map[string]string
	failOn  string
	otaOut  string
}

func (r *recorder) exec(ctx context.Context, stdin, name string, args ...string) (string, error) {
	call := name + " " + strings.Join(args, " ")
	r.calls = append(r.calls, call)
	if r.failOn != "" && strings.Contains(call, r.failOn) {
		return "", fmt.Errorf("injected failure: %s", system.Redact(call))
	}
	joined := strings.Join(args, " ")
	switch {
	case joined == "show network":
		return r.network, nil
	case joined == "show firewall":
		return r.fire, nil
	case strings.HasPrefix(joined, "-q get "):
		return r.gets[strings.TrimPrefix(joined, "-q get ")], nil
	case strings.HasPrefix(joined, "add firewall forwarding"):
		return "cfg123", nil
	case strings.Contains(call, "ota check"):
		return r.otaOut, nil
	}
	return "", nil
}

func (r *recorder) has(substr string) bool {
	for _, c := range r.calls {
		if strings.Contains(c, substr) {
			return true
		}
	}
	return false
}

const netShow = "network.@device[0]=device\nnetwork.@device[0].name='br-lan'\n" +
	"network.@device[0].type='bridge'\nnetwork.lan=interface\nnetwork.wan=interface\n"
const fwShow = "firewall.@zone[0]=zone\nfirewall.@zone[0].name='lan'\n" +
	"firewall.@zone[1]=zone\nfirewall.@zone[1].name='wan'\n" +
	"firewall.@forwarding[0].src='lan'\nfirewall.@forwarding[0].dest='wan'\n"

func testService(t *testing.T) (*Service, *recorder, string) {
	t.Helper()
	root := t.TempDir()
	for _, f := range []string{"network", "dhcp", "firewall"} {
		mustWrite(t, filepath.Join(root, "etc/config", f), "config x\n")
	}
	for _, p := range []string{"eth0", "eth1", "eth2", "br-lan", "eth0.1"} {
		if err := os.MkdirAll(filepath.Join(root, "sys/class/net", p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rec := &recorder{network: netShow, fire: fwShow, gets: map[string]string{}}
	sys := system.New()
	sys.Root = root
	sys.StateDir = filepath.Join(root, "state")
	sys.Exec = rec.exec
	sys.SpawnWatcher = func(gen string) error { return nil }
	return New(sys), rec, root
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestApplyDHCP(t *testing.T) {
	svc, rec, _ := testService(t)
	plan := domain.NetworkPlan{Mode: domain.ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 24}
	if _, err := svc.ApplyNetwork(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"add_list network.@device[0].ports=eth0",
		"add_list network.@device[0].ports=eth2",
		"add_list network.lan.ipaddr=10.0.0.1/24",
		"set network.wan.proto=dhcp",
		"set network.wan.device=eth1",
		"delete network.wan.password",
		"delete network.lan.gateway",
		"set dhcp.lan.dhcpv4=server",
		"set firewall.@zone[1].masq=1",
		"commit network",
		"/etc/init.d/network restart",
	} {
		if !rec.has(want) {
			t.Errorf("missing call %q in %v", want, rec.calls)
		}
	}
	if rec.has("ports=eth1") {
		t.Error("WAN port must not be in the LAN bridge")
	}
}

func TestApplyPPPoECleansBypassLeftovers(t *testing.T) {
	svc, rec, _ := testService(t)
	plan := domain.NetworkPlan{Mode: domain.ModePPPoE, WANPort: "eth1", LANIP: "10.0.0.1",
		Prefix: 24, PPPoE: "user@isp", Secret: "secret123"}
	if _, err := svc.ApplyNetwork(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"set network.wan.proto=pppoe",
		"set network.wan.ipv6=1",
		"set network.wan6.proto=dhcpv6",
		"set network.wan6.device=@wan",
		"delete network.lan.gateway",
		"delete network.lan.dns",
		"delete dhcp.lan.ignore",
		"set dhcp.lan.dhcpv6=server",
		"set firewall.@zone[0].masq=0",
	} {
		if !rec.has(want) {
			t.Errorf("missing call %q", want)
		}
	}
}

func TestApplyBypass(t *testing.T) {
	svc, rec, _ := testService(t)
	plan := domain.NetworkPlan{Mode: domain.ModeBypass, WANPort: "none",
		LANIP: "192.168.1.2", Prefix: 24, Gateway: "192.168.1.1", Masq: true}
	if _, err := svc.ApplyNetwork(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"add_list network.@device[0].ports=eth1",
		"set network.lan.gateway=192.168.1.1",
		"add_list network.lan.dns=192.168.1.1",
		"set network.wan.proto=none",
		"set network.wan6.proto=none",
		"delete network.lan.ip6assign",
		"set dhcp.lan.ignore=1",
		"set dhcp.lan.dhcpv4=disabled",
		"set dhcp.lan.dhcpv6=disabled",
		"set dhcp.lan.ra=disabled",
		"set firewall.@zone[0].masq=1",
	} {
		if !rec.has(want) {
			t.Errorf("missing call %q in %v", want, rec.calls)
		}
	}
}

func TestApplyFailureRevertsAndRedacts(t *testing.T) {
	svc, rec, _ := testService(t)
	rec.failOn = "network.wan.password"
	plan := domain.NetworkPlan{Mode: domain.ModePPPoE, WANPort: "eth1", LANIP: "10.0.0.1",
		Prefix: 24, PPPoE: "user", Secret: "secret123"}
	_, err := svc.ApplyNetwork(context.Background(), plan)
	if err == nil {
		t.Fatal("expected failure")
	}
	if strings.Contains(err.Error(), "secret123") {
		t.Fatalf("secret leaked: %v", err)
	}
	if !rec.has("revert network") {
		t.Error("staged changes must be reverted")
	}
	if rec.has("commit network") {
		t.Error("must not commit after a failed write")
	}
}

func TestApplyRefusesBridgeVLANAndMissingBridge(t *testing.T) {
	svc, rec, _ := testService(t)
	rec.network = netShow + "network.@bridge-vlan[0]=bridge-vlan\n"
	plan := domain.NetworkPlan{Mode: domain.ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 24}
	if _, err := svc.ApplyNetwork(context.Background(), plan); err == nil {
		t.Fatal("bridge-vlan topology must be refused")
	}
	rec.network = "network.lan=interface\n"
	if _, err := svc.ApplyNetwork(context.Background(), plan); err == nil {
		t.Fatal("missing br-lan must be refused, not @device[0] guessed")
	}
}

func TestRollbackWatchKeepSupersedeRestore(t *testing.T) {
	t.Setenv("ZW_ROLLBACK_SECONDS", "0")
	svc, rec, root := testService(t)
	plan := domain.NetworkPlan{Mode: domain.ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 24}
	if _, err := svc.ApplyNetwork(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	genBytes, err := os.ReadFile(svc.Sys.CurrentGenFile())
	if err != nil {
		t.Fatal(err)
	}
	gen := strings.TrimSpace(string(genBytes))
	backup := filepath.Join(svc.Sys.RollbackDir(), gen, "network")
	if info, err := os.Stat(backup); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("backup perms = %v, %v", info, err)
	}
	// Confirmed: watcher does nothing.
	if _, err := svc.KeepNetwork(); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "etc/config/network"), "changed\n")
	if err := svc.RollbackWatch(gen); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "etc/config/network")); string(b) != "changed\n" {
		t.Fatal("kept config must not be rolled back")
	}
	// Unconfirmed: watcher restores and clears delta.
	os.Remove(svc.Sys.KeepFile())
	rec.calls = nil
	if err := svc.RollbackWatch(gen); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "etc/config/network")); string(b) != "config x\n" {
		t.Fatalf("config not restored: %q", b)
	}
	if !rec.has("revert network") || !rec.has("/etc/init.d/network restart") {
		t.Errorf("restore must revert delta and restart: %v", rec.calls)
	}
	// Superseded generation does nothing.
	if err := svc.RollbackWatch("old-gen"); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreFeedsIdempotentAndUpdateFailure(t *testing.T) {
	svc, rec, root := testService(t)
	mustWrite(t, filepath.Join(root, "etc/apk/arch"), "x86_64\n")
	mustWrite(t, filepath.Join(root, "etc/apk/world"), "kernel=7.4~abc-r1\n")
	mustWrite(t, filepath.Join(root, "etc/apk/repositories.d/distfeeds.list"),
		"https://mirror.sjtu.edu.cn/openwrt/releases/25.12.7/packages/x86_64/base/packages.adb\n"+
			"https://kmod.tatalvpai.vip/old/packages.adb\n")
	for i := 0; i < 2; i++ {
		if _, err := svc.RestoreFeeds(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(root, "etc/apk/repositories.d/distfeeds.list"))
	if strings.Count(string(b), "tatalvpai.vip") != 3 || !strings.Contains(string(b), "mirror.sjtu.edu.cn") {
		t.Fatalf("feeds wrong:\n%s", b)
	}
	rec.failOn = "apk update"
	svc.Sys.APK = "apk"
	if _, err := svc.RestoreFeeds(context.Background()); err == nil {
		t.Fatal("apk update failure must be reported")
	}
}

func TestFirmwareCheckUnknownOutput(t *testing.T) {
	svc, rec, root := testService(t)
	svc.Sys.OTA = "/usr/bin/ota"
	mustWrite(t, filepath.Join(root, "usr/bin/ota"), "#!/bin/sh\n")
	rec.otaOut = "hello, not json"
	if _, _, err := svc.FirmwareCheck(context.Background()); err == nil {
		t.Fatal("unknown OTA output must not read as up-to-date")
	}
	rec.otaOut = `{"update": true}`
	if _, has, err := svc.FirmwareCheck(context.Background()); err != nil || !has {
		t.Fatalf("has=%v err=%v", has, err)
	}
	rec.otaOut = `{"available": false}`
	if _, has, err := svc.FirmwareCheck(context.Background()); err != nil || has {
		t.Fatalf("has=%v err=%v", has, err)
	}
}

func TestPluginAssetForArch(t *testing.T) {
	nikki := Plugins[2]
	for arch, want := range map[string]string{
		"x86_64":             "luci-app-nikki-x86_64.run",
		"aarch64_generic":    "luci-app-nikki-aarch64_generic.run",
		"aarch64_cortex-a53": "luci-app-nikki-aarch64_cortex-a53.run",
		"aarch64_cortex-a72": "luci-app-nikki-aarch64_generic.run",
	} {
		got, err := nikki.AssetFor(arch)
		if err != nil || got != want {
			t.Fatalf("AssetFor(%s) = %q, %v; want %q", arch, got, err, want)
		}
	}
	if _, err := nikki.AssetFor("mips_24kc"); err == nil {
		t.Fatal("unsupported arch accepted")
	}
	if got, err := Plugins[0].AssetFor("mips_24kc"); err != nil || got != "luci-app-adguardhome.run" {
		t.Fatalf("noarch asset = %q, %v", got, err)
	}
}

func TestRestoreDefaultNetworkWrites(t *testing.T) {
	svc, rec, _ := testService(t)
	out, err := svc.RestoreDefaultNetwork(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "90 秒") {
		t.Errorf("output must explain the safety net: %q", out)
	}
	for _, want := range []string{
		"add_list network.lan.ipaddr=10.0.0.1/24",
		"set network.wan.device=eth1",
		"set network.wan.proto=dhcp",
		"delete network.wan.username",
		"delete network.wan.password",
		"delete network.lan.gateway",
		"delete network.lan.dns",
		"delete dhcp.lan.dhcp_option",
		"set dhcp.lan.dhcpv4=server",
		"set dhcp.lan.dhcpv6=server",
		"set dhcp.lan.ra=server",
		"set dhcp.lan.start=100",
		"set dhcp.lan.limit=150",
		"set firewall.@zone[0].masq=0",
		"set firewall.@zone[1].masq=1",
		"commit network",
	} {
		if !rec.has(want) {
			t.Errorf("missing call %q in %v", want, rec.calls)
		}
	}
	if !svc.HasLastBackup() {
		t.Error("applying must leave a restorable last configuration")
	}
	for _, f := range []string{"network", "dhcp", "firewall"} {
		info, err := os.Stat(filepath.Join(svc.Sys.LastBackupDir(), f))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("last backup %s perms = %v, %v", f, info, err)
		}
	}
}

func TestRestoreLastSwapsAndArmsSafetyNet(t *testing.T) {
	svc, rec, root := testService(t)
	plan := domain.NetworkPlan{Mode: domain.ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 24}
	if _, err := svc.ApplyNetwork(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "etc/config/network"), "broken\n")
	rec.calls = nil
	out, err := svc.RestoreLast(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "90 秒") {
		t.Errorf("output must explain the safety net: %q", out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "etc/config/network")); string(b) != "config x\n" {
		t.Fatalf("last config not restored: %q", b)
	}
	// The pre-restore state is now the last configuration (undoable).
	if b, _ := os.ReadFile(filepath.Join(svc.Sys.LastBackupDir(), "network")); string(b) != "broken\n" {
		t.Fatalf("last backup not swapped: %q", b)
	}
	if remaining, pending := svc.PendingRollback(); !pending || remaining <= 0 || remaining > 90 {
		t.Fatalf("pending = %v remaining = %d", pending, remaining)
	}
	if _, err := svc.KeepNetwork(); err != nil {
		t.Fatal(err)
	}
	if _, pending := svc.PendingRollback(); pending {
		t.Fatal("confirmed change must not stay pending")
	}
}

func TestDefaultWANPort(t *testing.T) {
	cases := map[string][]string{
		"wan":  {"lan1", "lan2", "wan"},
		"eth1": {"eth0", "eth1"},
		"":     {"eth0"},
	}
	for want, ports := range cases {
		if got := DefaultWANPort(ports); got != want {
			t.Errorf("DefaultWANPort(%v) = %q, want %q", ports, got, want)
		}
	}
}

func TestPortBindingAllLANAndSinglePort(t *testing.T) {
	svc, rec, _ := testService(t)
	if _, err := svc.ApplyPortBinding(context.Background(), "none"); err != nil {
		t.Fatal(err)
	}
	if !rec.has("add_list network.@device[0].ports=eth1") || !rec.has("set network.wan.proto=none") {
		t.Errorf("all-LAN binding wrong: %v", rec.calls)
	}
	if _, err := svc.ApplyPortBinding(context.Background(), "eth9"); err == nil {
		t.Fatal("nonexistent port must be refused")
	}
}
