// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MinimaxFlora/zerotools/internal/domain"
	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/system"
)

// recorder is a fake host logging commands and answering uci show/get from fixtures.
type recorder struct {
	calls   []string
	network string
	fire    string
	gets    map[string]string
	failOn  string
	otaOut  string
	otaSeq  map[string][]string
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
	case strings.Contains(call, "ota "):
		for cmd, outs := range r.otaSeq {
			if strings.Contains(call, "ota "+cmd) && len(outs) > 0 {
				r.otaSeq[cmd] = outs[1:]
				return outs[0], nil
			}
		}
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
const fwShow = "firewall.@defaults[0]=defaults\n" +
	"firewall.@zone[0]=zone\nfirewall.@zone[0].name='lan'\n" +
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
	sys.Exec = rec.exec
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
		"set dhcp.@dnsmasq[0].filter_aaaa=0",
		"set firewall.@zone[1].masq=1",
		"commit network",
		"/etc/init.d/network reload",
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
		"set dhcp.@dnsmasq[0].filter_aaaa=1",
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

// Real luci-app-ota shape: {ok, check:{newer, local, remote}}; ok=false
// carries code/msg and exits non-zero.
func TestFirmwareCheckOTA(t *testing.T) {
	svc, rec, root := testService(t)
	svc.Sys.OTA = "/usr/bin/ota"
	mustWrite(t, filepath.Join(root, "usr/bin/ota"), "#!/bin/sh\n")
	rec.otaOut = "hello, not json"
	if _, _, err := svc.FirmwareCheck(context.Background()); err == nil {
		t.Fatal("unknown OTA output must not read as up-to-date")
	}
	rec.otaOut = `{"ok":true,"check":{"newer":true,"local":{"version":"25.12.7"},"remote":{"version":"25.12.8"}}}`
	if out, has, err := svc.FirmwareCheck(context.Background()); err != nil || !has || !strings.Contains(out, "25.12.8") {
		t.Fatalf("out=%q has=%v err=%v", out, has, err)
	}
	rec.otaOut = `{"ok":true,"check":{"newer":false,"local":{"version":"25.12.7"},"remote":{"version":"25.12.7"}}}`
	if _, has, err := svc.FirmwareCheck(context.Background()); err != nil || has {
		t.Fatalf("has=%v err=%v", has, err)
	}
	rec.otaOut = `{"ok":false,"code":"network","msg":"curl failed"}`
	if _, _, err := svc.FirmwareCheck(context.Background()); err == nil || !strings.Contains(i18n.New("en").Format(err), "curl failed") {
		t.Fatalf("ok=false must surface msg, err=%v", err)
	}
}

// Download is background in luci-app-ota: apply only after status downloaded.
func TestFirmwareApplyOTAFlow(t *testing.T) {
	svc, rec, root := testService(t)
	svc.Sys.OTA = "/usr/bin/ota"
	mustWrite(t, filepath.Join(root, "usr/bin/ota"), "#!/bin/sh\n")
	old := otaPollInterval
	otaPollInterval = 0
	defer func() { otaPollInterval = old }()
	rec.otaSeq = map[string][]string{
		"download": {`{"ok":true,"status":{"state":"downloading"}}`},
		"status": {
			`{"ok":true,"status":{"state":"downloading","received":10,"total":100}}`,
			`{"ok":true,"status":{"state":"downloaded","received":100,"total":100}}`,
		},
		"apply": {`{"ok":true,"keep":1}`},
	}
	if _, err := svc.FirmwareApply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !rec.has("ota apply --keep 1") {
		t.Fatalf("apply not called: %v", rec.calls)
	}
	// Failed download must abort before apply.
	rec.calls = nil
	rec.otaSeq = map[string][]string{
		"download": {`{"ok":true,"status":{"state":"downloading"}}`},
		"status":   {`{"ok":true,"status":{"state":"failed","msg":"checksum mismatch"}}`},
	}
	if _, err := svc.FirmwareApply(context.Background()); err == nil {
		t.Fatal("failed state must error")
	}
	if rec.has("ota apply") {
		t.Fatal("apply called after failed download")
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
	svc, rec, root := testService(t)
	out, err := svc.RestoreDefaultNetwork(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "90") || strings.Contains(out, "确认保留") {
		t.Errorf("no rollback timer wording allowed: %q", out)
	}
	for _, want := range []string{
		"add_list network.@device[0].ports=eth0",
		"add_list network.@device[0].ports=eth2",
		"set network.lan.proto=static",
		"add_list network.lan.ipaddr=10.0.0.1/24",
		"set network.lan.ip6assign=60",
		"set network.wan.device=eth1",
		"set network.wan.proto=dhcp",
		"set network.wan6.proto=dhcpv6",
		"set network.wan6.device=@wan",
		"delete network.wan.username",
		"delete network.wan.password",
		"delete network.lan.gateway",
		"delete network.lan.dns",
		"delete dhcp.lan.ignore",
		"delete dhcp.lan.dhcp_option",
		"set dhcp.lan.dhcpv4=server",
		"set dhcp.lan.dhcpv6=server",
		"set dhcp.lan.ra=server",
		"set dhcp.@dnsmasq[0].filter_aaaa=0",
		"set dhcp.lan.start=100",
		"set dhcp.lan.limit=150",
		"set dhcp.lan.leasetime=12h",
		"set dhcp.wan.ignore=1",
		"set firewall.@defaults[0].input=DROP",
		"set firewall.@defaults[0].forward=DROP",
		"set firewall.@defaults[0].synflood_protect=1",
		"add_list firewall.@zone[0].network=lan",
		"set firewall.@zone[0].input=ACCEPT",
		"delete firewall.@zone[0].masq",
		"add_list firewall.@zone[1].network=wan",
		"add_list firewall.@zone[1].network=wan6",
		"set firewall.@zone[1].input=DROP",
		"set firewall.@zone[1].masq=1",
		"set firewall.@zone[1].mtu_fix=1",
		"commit network",
		"/etc/init.d/network reload",
	} {
		if !rec.has(want) {
			t.Errorf("missing call %q in %v", want, rec.calls)
		}
	}
	if rec.has("ports=eth1") {
		t.Error("WAN port must not be in the LAN bridge")
	}
	// No last-configuration slot: the official default is the only restore target.
	if _, err := os.Stat(filepath.Join(root, "etc/zerowrt-wizard")); !os.IsNotExist(err) {
		t.Errorf("last-network slot must not be created: %v", err)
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

// TestDiagnosticsRedacted pins that the report can never contain secrets: none are ever read.
func TestDiagnosticsRedacted(t *testing.T) {
	svc, rec, root := testService(t)
	rec.gets["network.lan.ipaddr"] = "10.0.0.1/24"
	rec.gets["network.wan.proto"] = "pppoe"
	rec.gets["network.wan.device"] = "eth1"
	rec.gets["network.wan.password"] = "should-never-appear"
	out, err := svc.Diagnostics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"v" + system.Version, "10.0.0.1/24", "pppoe", DiagnosticsPath} {
		if !strings.Contains(out, want) {
			t.Errorf("diagnostics missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "should-never-appear") || rec.has("password") {
		t.Errorf("diagnostics leaked or read a secret: %v", rec.calls)
	}
	data, err := os.ReadFile(filepath.Join(root, "tmp/zerotools-diagnostics.txt"))
	if err != nil || !strings.Contains(string(data), "诊断信息") {
		t.Errorf("diagnostics file wrong: %v", err)
	}
}

// TestToggleIPv6NeverRestartsNetwork pins the ttyd fix: reload netifd, never restart network.
func TestToggleIPv6NeverRestartsNetwork(t *testing.T) {
	for _, enable := range []bool{false, true} {
		svc, rec, _ := testService(t)
		rec.gets["network.wan.proto"] = "dhcp"
		if _, err := svc.ToggleIPv6(context.Background(), enable); err != nil {
			t.Fatal(err)
		}
		if rec.has("/etc/init.d/network restart") {
			t.Errorf("enable=%v: full network restart kills LAN/ttyd: %v", enable, rec.calls)
		}
		for _, want := range []string{"/etc/init.d/network reload", "/etc/init.d/odhcpd restart", "/etc/init.d/dnsmasq restart"} {
			if !rec.has(want) {
				t.Errorf("enable=%v: missing %q in %v", enable, want, rec.calls)
			}
		}
	}
}

// TestToggleIPv6WriteSet pins all three LuCI locations the toggle must move together.
func TestToggleIPv6WriteSet(t *testing.T) {
	svc, rec, _ := testService(t)
	rec.gets["network.wan.proto"] = "dhcp"
	if _, err := svc.ToggleIPv6(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"set network.wan.ipv6=0",
		"set network.wan6.proto=none",
		"delete network.lan.ip6assign",
		"set dhcp.lan.dhcpv6=disabled",
		"set dhcp.lan.ra=disabled",
		"set dhcp.@dnsmasq[0].filter_aaaa=1",
		"commit network",
	} {
		if !rec.has(want) {
			t.Errorf("disable: missing %q in %v", want, rec.calls)
		}
	}

	svc, rec, _ = testService(t)
	rec.gets["network.wan.proto"] = "dhcp"
	if _, err := svc.ToggleIPv6(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"set network.wan.ipv6=1",
		"set network.wan6.proto=dhcpv6",
		"set network.wan6.device=@wan",
		"set network.lan.ip6assign=60",
		"set dhcp.lan.dhcpv6=server",
		"set dhcp.lan.ra=server",
		"set dhcp.@dnsmasq[0].filter_aaaa=0",
	} {
		if !rec.has(want) {
			t.Errorf("enable: missing %q in %v", want, rec.calls)
		}
	}
}

// TestToggleIPv6Bypass pins that disable applies the full IPv6-off set while enable is refused.
func TestToggleIPv6Bypass(t *testing.T) {
	svc, rec, _ := testService(t)
	rec.gets["network.wan.proto"] = "none"
	if _, err := svc.ToggleIPv6(context.Background(), true); err == nil {
		t.Fatal("enabling IPv6 in bypass mode must be refused")
	}
	if _, err := svc.ToggleIPv6(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"delete network.lan.ip6assign", "set dhcp.lan.ra=disabled", "set dhcp.lan.dhcpv6=disabled", "set dhcp.@dnsmasq[0].filter_aaaa=1"} {
		if !rec.has(want) {
			t.Errorf("bypass disable: missing %q in %v", want, rec.calls)
		}
	}
}
