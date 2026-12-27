// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

type Service struct{ Sys *system.System }

func New(sys *system.System) *Service { return &Service{Sys: sys} }

func (s *Service) ResetPassword(ctx context.Context, password string) (string, error) {
	if password == "" {
		return "", fmt.Errorf("密码不能为空")
	}
	// BusyBox passwd reads the new password twice from stdin when piped.
	if err := s.Sys.RunStdin(ctx, password+"\n"+password+"\n", "passwd", "root"); err != nil {
		return "", err
	}
	return "Root 密码已更新 ♡", nil
}

func (s *Service) FactoryReset(ctx context.Context) (string, error) {
	if _, err := s.Sys.Run(ctx, "firstboot", "-y"); err != nil {
		return "", err
	}
	_, err := s.Sys.Run(ctx, "reboot")
	return "正在恢复出厂并重启…", err
}

func (s *Service) FirmwareCheck(ctx context.Context) (string, bool, error) {
	if _, err := os.Stat(s.Sys.OTA); err != nil {
		if _, lookErr := exec.LookPath(s.Sys.OTA); lookErr != nil {
			return "", false, fmt.Errorf("未找到 OTA 工具 %s", s.Sys.OTA)
		}
	}
	out, err := s.Sys.Run(ctx, s.Sys.OTA, "check")
	if err != nil {
		return out, false, err
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(out), &body)
	for _, key := range []string{"update", "has_update", "available"} {
		if v, ok := body[key].(bool); ok && v {
			return out, true, nil
		}
	}
	return out, false, nil
}

func (s *Service) FirmwareApply(ctx context.Context) (string, error) {
	if out, err := s.Sys.Run(ctx, s.Sys.OTA, "download"); err != nil {
		return out, err
	}
	return s.Sys.Run(ctx, s.Sys.OTA, "apply", "--keep", "1")
}

func (s *Service) RestoreFeeds(ctx context.Context) (string, error) {
	sys := s.Sys
	arch := ""
	if b, err := os.ReadFile(sys.Path("/etc/apk/arch")); err == nil {
		arch = strings.TrimSpace(string(b))
	}
	if arch == "" {
		arch = sys.ArchRaw(ctx)
	}
	kernel := ""
	if b, err := os.ReadFile(sys.Path("/etc/apk/world")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "kernel=") {
				kernel = strings.TrimPrefix(line, "kernel=")
			}
		}
	}
	if kernel == "" {
		return "", fmt.Errorf("无法读取内核版本（/etc/apk/world）")
	}
	distfeeds := sys.Path("/etc/apk/repositories.d/distfeeds.list")
	var kept []string
	if b, err := os.ReadFile(distfeeds); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			// Keep upstream lines, drop stale custom feeds for idempotency.
			if line != "" && !strings.Contains(line, "tatalvpai.vip") && !strings.Contains(line, "/targets/") {
				kept = append(kept, line)
			}
		}
	}
	kept = append(kept,
		"https://kmod.tatalvpai.vip/"+kernel+"/packages.adb",
		"https://opkg.tatalvpai.vip/openwrt-25.12/"+arch+"/packages.adb",
		"https://package.tatalvpai.vip/openwrt-25.12/"+arch+"/packages.adb",
	)
	if err := os.MkdirAll(filepath.Dir(distfeeds), 0o755); err != nil {
		return "", err
	}
	content := strings.Join(kept, "\n") + "\n"
	if err := os.WriteFile(distfeeds+".new", []byte(content), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(distfeeds+".new", distfeeds); err != nil {
		return "", err
	}
	out, _ := sys.Run(ctx, sys.APK, "update")
	return "插件源已恢复 ♪\n\n```\n" + content + "```\n" + out, nil
}

// NetworkPlan mirrors the iStoreOS quickstart network guide flow:
// pick a mode, bind WAN/LAN ports, fill parameters, confirm, apply.
type NetworkPlan struct {
	Mode     string // dhcp | pppoe | bypass
	WANPort  string // "" or "none" for bypass
	LANIP    string
	Mask     string
	Gateway  string
	DNS      string
	PPPoE    string
	Secret   string
	Masq     bool
	KeepDHCP bool
}

func (s *Service) ValidatePlan(p NetworkPlan) error {
	sys := s.Sys
	if p.LANIP != "" && !sys.ValidIPv4(p.LANIP) {
		return fmt.Errorf("LAN IP 格式错误")
	}
	if p.Mask != "" {
		if _, err := system.MaskToPrefix(p.Mask); err != nil {
			return err
		}
	}
	if p.Gateway != "" && !sys.ValidIPv4(p.Gateway) {
		return fmt.Errorf("网关格式错误")
	}
	if p.Mode == "pppoe" && (p.PPPoE == "" || p.Secret == "") {
		return fmt.Errorf("宽带账号密码不能为空")
	}
	if p.Mode == "bypass" && p.Gateway == "" {
		return fmt.Errorf("旁路由需要主路由 IP 作为网关")
	}
	return nil
}

func (s *Service) backupNetwork() error {
	sys := s.Sys
	if err := os.MkdirAll(sys.RollbackDir(), 0o755); err != nil {
		return err
	}
	for _, f := range []string{"network", "dhcp", "firewall"} {
		if b, err := os.ReadFile(sys.Path("/etc/config/" + f)); err == nil {
			_ = os.WriteFile(filepath.Join(sys.RollbackDir(), f), b, 0o644)
		}
	}
	_ = os.Remove(sys.KeepFile())
	return nil
}

// Independent watcher survives SSH drops; keep-file cancels the rollback.
func (s *Service) armRollback() {
	if os.Getenv("ZW_NO_ROLLBACK") != "" {
		return
	}
	sys := s.Sys
	go func() {
		time.Sleep(120 * time.Second)
		if _, err := os.Stat(sys.KeepFile()); err == nil {
			return
		}
		for _, f := range []string{"network", "dhcp", "firewall"} {
			if b, err := os.ReadFile(filepath.Join(sys.RollbackDir(), f)); err == nil {
				_ = os.WriteFile(sys.Path("/etc/config/"+f), b, 0o644)
			}
		}
		ctx := context.Background()
		for _, svc := range []string{"network", "dnsmasq", "firewall"} {
			_, _ = sys.Run(ctx, "/etc/init.d/"+svc, "restart")
		}
	}()
}

func (s *Service) KeepNetwork() (string, error) {
	if err := os.MkdirAll(s.Sys.StateDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(s.Sys.KeepFile(), nil, 0o644); err != nil {
		return "", err
	}
	return "网络配置已保留，回滚已取消 ♡", nil
}

func sectionByName(show, pkg, kind, name string) string {
	re := regexp.MustCompile(`(?m)^` + pkg + `\.(@` + kind + `\[\d+\])\.name='` + name + `'`)
	if m := re.FindStringSubmatch(show); m != nil {
		return m[1]
	}
	return ""
}

func (s *Service) ApplyNetwork(ctx context.Context, p NetworkPlan) (string, error) {
	sys := s.Sys
	if err := s.ValidatePlan(p); err != nil {
		return "", err
	}
	if err := s.backupNetwork(); err != nil {
		return "", err
	}
	set := func(k, v string) error { return sys.UCISet(ctx, k, v) }

	if p.WANPort != "" {
		ports := sys.Ports()
		var lanPorts []string
		for _, port := range ports {
			if port != p.WANPort {
				lanPorts = append(lanPorts, port)
			}
		}
		if len(lanPorts) == 0 && p.WANPort != "none" {
			return "", fmt.Errorf("至少保留一个 LAN 网口")
		}
		if p.WANPort == "none" {
			lanPorts = ports
		}
		dev := sectionByName(sys.UCIShow(ctx, "network"), "network", "device", "br-lan")
		if dev == "" {
			dev = "@device[0]"
		}
		sys.UCIDel(ctx, "network."+dev+".ports")
		for _, port := range lanPorts {
			if err := sys.UCIAddList(ctx, "network."+dev+".ports", port); err != nil {
				return "", err
			}
		}
		if err := set("network.lan.device", "br-lan"); err != nil {
			return "", err
		}
		if p.WANPort == "none" {
			_ = set("network.wan.proto", "none")
			sys.UCIDel(ctx, "network.wan.device")
		} else if err := set("network.wan.device", p.WANPort); err != nil {
			return "", err
		}
	}

	if p.LANIP != "" {
		prefix := 24
		if p.Mask != "" {
			var err error
			if prefix, err = system.MaskToPrefix(p.Mask); err != nil {
				return "", err
			}
		}
		sys.UCIDel(ctx, "network.lan.ipaddr")
		sys.UCIDel(ctx, "network.lan.netmask")
		// 25.12 expects CIDR list form; a bare address becomes /32.
		if err := sys.UCIAddList(ctx, "network.lan.ipaddr", fmt.Sprintf("%s/%d", p.LANIP, prefix)); err != nil {
			return "", err
		}
	}

	switch p.Mode {
	case "dhcp":
		_ = set("network.wan.proto", "dhcp")
		sys.UCIDel(ctx, "network.wan.username")
		sys.UCIDel(ctx, "network.wan.password")
		sys.UCIDel(ctx, "network.lan.gateway")
		sys.UCIDel(ctx, "dhcp.lan.ignore")
	case "pppoe":
		_ = set("network.wan.proto", "pppoe")
		_ = set("network.wan.username", p.PPPoE)
		_ = set("network.wan.password", p.Secret)
		// PPPoE IPv6 needs an explicit wan6; auto plus wan6 conflict.
		_ = set("network.wan.ipv6", "1")
		_ = set("network.wan6.proto", "dhcpv6")
		_ = set("network.wan6.device", "@wan")
	case "bypass":
		_ = set("network.lan.gateway", p.Gateway)
		dns := p.DNS
		if dns == "" {
			dns = p.Gateway
		}
		sys.UCIDel(ctx, "network.lan.dns")
		_ = sys.UCIAddList(ctx, "network.lan.dns", dns)
		if p.KeepDHCP {
			sys.UCIDel(ctx, "dhcp.lan.ignore")
		} else {
			_ = set("dhcp.lan.ignore", "1")
		}
		_ = set("network.wan.proto", "none")
		if zone := sectionByName(sys.UCIShow(ctx, "firewall"), "firewall", "zone", "lan"); zone != "" {
			masq := "0"
			if p.Masq {
				masq = "1"
			}
			_ = set("firewall."+zone+".masq", masq)
		}
	}
	if p.Mode != "bypass" && p.Gateway != "" {
		_ = set("network.lan.gateway", p.Gateway)
	}

	if err := sys.UCICommit(ctx, "network", "dhcp", "firewall"); err != nil {
		return "", err
	}
	s.armRollback()
	for _, svc := range []string{"network", "dnsmasq", "firewall"} {
		_, _ = sys.Run(ctx, "/etc/init.d/"+svc, "restart")
	}
	return "网络已应用 ♪\n\n若 120 秒内未确认保留，将自动回滚。\n重连后运行 `zerowrt keep` 确认保留。", nil
}

func (s *Service) ToggleIPv6(ctx context.Context, enable bool) (string, error) {
	sys := s.Sys
	if enable {
		_ = sys.UCISet(ctx, "network.wan.ipv6", "1")
		_ = sys.UCISet(ctx, "network.wan6.proto", "dhcpv6")
		_ = sys.UCISet(ctx, "network.wan6.device", "@wan")
		_ = sys.UCISet(ctx, "dhcp.lan.dhcpv6", "server")
		_ = sys.UCISet(ctx, "dhcp.lan.ra", "server")
	} else {
		_ = sys.UCISet(ctx, "network.wan.ipv6", "0")
		_ = sys.UCISet(ctx, "network.wan6.proto", "none")
		_ = sys.UCISet(ctx, "dhcp.lan.dhcpv6", "disabled")
		_ = sys.UCISet(ctx, "dhcp.lan.ra", "disabled")
	}
	if err := sys.UCICommit(ctx, "network", "dhcp"); err != nil {
		return "", err
	}
	_, _ = sys.Run(ctx, "/etc/init.d/network", "restart")
	_, _ = sys.Run(ctx, "/etc/init.d/odhcpd", "restart")
	return "IPv6 设置已应用 ♡", nil
}

func ping(ctx context.Context, host string) bool {
	return exec.CommandContext(ctx, "ping", "-c2", "-W2", host).Run() == nil
}

func (s *Service) Connectivity(ctx context.Context) (string, error) {
	var b strings.Builder
	gw := s.Sys.DefaultGateway()
	if gw != "" && ping(ctx, gw) {
		fmt.Fprintf(&b, "♪ [OK] 网关 %s 可达\n", gw)
	} else {
		b.WriteString("✿ [X] 网关不可达\n")
	}
	if ping(ctx, "223.5.5.5") {
		b.WriteString("♪ [OK] 外网 IP 可达\n")
	} else {
		b.WriteString("✿ [X] 外网 IP 不可达\n")
	}
	if _, err := net.DefaultResolver.LookupHost(ctx, "www.qq.com"); err == nil {
		b.WriteString("♪ [OK] DNS 解析正常\n")
	} else {
		b.WriteString("✿ [X] DNS 解析失败\n")
	}
	tmp := filepath.Join(os.TempDir(), "zw-check")
	if err := system.Download(ctx, "https://www.qq.com", tmp); err == nil {
		b.WriteString("♪ [OK] HTTPS 访问正常\n")
		_ = os.Remove(tmp)
	} else {
		b.WriteString("✿ [X] HTTPS 访问失败\n")
	}
	return b.String(), nil
}

func (s *Service) Speedtest(ctx context.Context) (string, error) {
	bin := "/usr/libexec/netspeedtest/speedtest"
	if _, err := os.Stat(bin); err != nil {
		var lookErr error
		if bin, lookErr = exec.LookPath("speedtest"); lookErr != nil {
			return "", fmt.Errorf("未找到 Ookla 测速程序（请先在 LuCI 网络测速页下载）")
		}
	}
	out, err := s.Sys.Run(ctx, bin, "--accept-license", "--accept-gdpr", "--format=json")
	if err != nil {
		return out, err
	}
	var result struct {
		Ping     struct{ Latency float64 } `json:"ping"`
		Download struct{ Bandwidth int64 } `json:"download"`
		Upload   struct{ Bandwidth int64 } `json:"upload"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		return out, err
	}
	// Ookla reports bandwidth in bytes/s.
	return fmt.Sprintf("下载: %.1f Mbps\n上传: %.1f Mbps\n延迟: %.1f ms ♪",
		float64(result.Download.Bandwidth)*8/1e6,
		float64(result.Upload.Bandwidth)*8/1e6, result.Ping.Latency), nil
}

func (s *Service) InstallOpenBox(ctx context.Context) (string, error) {
	sys := s.Sys
	tag, err := system.GitHubLatestTag(ctx, system.OpenBoxRepo)
	if err != nil {
		return "", err
	}
	arch, err := system.ArchTag(sys.ArchRaw(ctx))
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "openbox-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	url := fmt.Sprintf("https://github.com/%s/releases/download/%s/open-box-%s-openwrt-%s.apk",
		system.OpenBoxRepo, tag, tag, arch)
	apk := filepath.Join(tmp, "open-box.apk")
	if err := system.Download(ctx, url, apk); err != nil {
		return "", err
	}
	if err := system.Download(ctx, url+".sha256", apk+".sha256"); err == nil {
		if err := system.VerifySHA256(apk, apk+".sha256"); err != nil {
			return "", err
		}
	}
	// kmod-tun is a hard runtime requirement the apk does not declare.
	_, _ = sys.Run(ctx, sys.APK, "add", "kmod-tun")
	_, _ = sys.Run(ctx, sys.APK, "add", "kmod-nft-queue")
	out, err := sys.Run(ctx, sys.APK, "add", "--allow-untrusted", apk)
	return fmt.Sprintf("OpenBox %s（%s）安装完成 ♡\n%s", tag, arch, out), err
}

func (s *Service) InstallAdGuard(ctx context.Context) (string, error) {
	_, _ = s.Sys.Run(ctx, s.Sys.APK, "update")
	out, err := s.Sys.Run(ctx, s.Sys.APK, "add", "luci-app-adguardhome")
	return "AdGuardHome 安装完成 ♡\n" + out, err
}

func (s *Service) InstallUninstall(ctx context.Context) (string, error) {
	tmp, err := os.MkdirTemp("", "uninstall-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	installer := filepath.Join(tmp, "luci-app-uninstall.run")
	// Prebuilt packages live under the fixed "packages" tag, separate
	// from versioned wizard releases.
	url := fmt.Sprintf("https://github.com/%s/releases/download/packages/luci-app-uninstall.run", system.Repo)
	if err := system.Download(ctx, url, installer); err != nil {
		return "", err
	}
	_ = os.Chmod(installer, 0o755)
	cmd := exec.CommandContext(ctx, installer)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return "高级卸载安装完成 ♡", nil
}

func (s *Service) SelfUpdate(ctx context.Context) (string, error) {
	tag, err := system.GitHubLatestTag(ctx, system.Repo)
	if err != nil {
		return "", err
	}
	if strings.TrimPrefix(tag, "v") == system.Version {
		return "已是最新版本 v" + system.Version + " ♡", nil
	}
	tmp, err := os.MkdirTemp("", "wizard-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	arch := s.Sys.ArchRaw(ctx)
	if arch == "amd64" {
		arch = "x86_64"
	} else if strings.HasPrefix(arch, "aarch64") {
		arch = "arm64"
	}
	asset := "zerowrt-" + arch
	base := fmt.Sprintf("https://github.com/%s/releases/download/%s/", system.Repo, tag)
	bin := filepath.Join(tmp, "zerowrt")
	if err := system.Download(ctx, base+asset, bin); err != nil {
		return "", err
	}
	if err := system.Download(ctx, base+asset+".sha256", bin+".sha256"); err != nil {
		return "", err
	}
	if err := system.VerifySHA256(bin, bin+".sha256"); err != nil {
		return "", err
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	if b, err := os.ReadFile(self); err == nil {
		_ = os.WriteFile(self+".bak", b, 0o755)
	}
	_ = os.Chmod(bin, 0o755)
	// Atomic replace on the same filesystem; .bak stays for rollback.
	staged := self + ".new"
	if b, err := os.ReadFile(bin); err == nil {
		if err := os.WriteFile(staged, b, 0o755); err != nil {
			return "", err
		}
	} else {
		return "", err
	}
	if err := os.Rename(staged, self); err != nil {
		return "", err
	}
	return fmt.Sprintf("已更新到 %s（旧版备份 %s.bak）♡", tag, self), nil
}
