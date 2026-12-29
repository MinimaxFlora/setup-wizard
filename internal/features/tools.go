// SPDX-License-Identifier: MIT
package features

import (
	"archive/zip"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/system"
)

// NetworkDiagnostics extends the old connectivity check with mode/DNS/IPv6 state and fix hints.
func (s *Service) NetworkDiagnostics(ctx context.Context, log func(string)) (string, error) {
	if log == nil {
		log = func(string) {}
	}
	var b strings.Builder
	emit := func(text string) {
		b.WriteString(text)
		log(strings.TrimSpace(text))
	}
	proto := s.Sys.WANProto(ctx)
	emit(s.T("ndiag.wan", s.orUnknown(proto), s.orUnknown(s.Sys.UCIGet(ctx, "network.wan.device"))))
	gw := s.Sys.DefaultGateway()
	gwOK := gw != "" && ping(ctx, gw)
	if gwOK {
		emit(s.T("conn.gateway_ok", gw))
	} else {
		emit(s.T("conn.gateway_bad"))
		emit(s.T("ndiag.hint_gateway"))
	}
	if ping(ctx, "223.5.5.5") {
		emit(s.T("conn.internet_ok"))
	} else {
		emit(s.T("conn.internet_bad"))
		if proto == "pppoe" {
			emit(s.T("ndiag.hint_pppoe"))
		}
	}
	dnsCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, err := net.DefaultResolver.LookupHost(dnsCtx, "www.qq.com")
	cancel()
	if err == nil {
		emit(s.T("conn.dns_ok"))
	} else {
		emit(s.T("conn.dns_bad"))
		emit(s.T("ndiag.hint_dns"))
	}
	if httpsOK(ctx) {
		emit(s.T("conn.https_ok"))
	} else {
		emit(s.T("conn.https_bad"))
	}
	emit(s.T("ndiag.ipv6", s.orUnknown(s.Sys.UCIGet(ctx, "network.wan6.proto")),
		s.orUnknown(s.Sys.UCIGet(ctx, "network.lan.ip6assign")),
		s.orUnknown(s.Sys.UCIGet(ctx, "dhcp.@dnsmasq[0].filter_aaaa"))))
	return b.String(), nil
}

const LogsPath = "/tmp/zerotools-logs.txt"

var uciSecretLine = regexp.MustCompile(`(?i)(password|passwd|secret|token)='[^']*'`)

// CaptureLogs collects system/network logs with secrets redacted, saved for feedback.
func (s *Service) CaptureLogs(ctx context.Context, log func(string)) (string, error) {
	if log == nil {
		log = func(string) {}
	}
	var b strings.Builder
	section := func(title, name string, args ...string) {
		log(title)
		fmt.Fprintf(&b, "\n===== %s =====\n", title)
		out, err := s.Sys.Run(ctx, name, args...)
		if err != nil && out == "" {
			fmt.Fprintf(&b, "(%v)\n", err)
			return
		}
		b.WriteString(out)
		if !strings.HasSuffix(out, "\n") {
			b.WriteString("\n")
		}
	}
	section("logread", "logread", "-l", "300")
	section("dmesg", "dmesg")
	section("ip addr", "ip", "-br", "addr")
	section("ip route", "ip", "route")
	for _, pkg := range []string{"network", "dhcp", "firewall"} {
		section("uci show "+pkg, "uci", "show", pkg)
	}
	text := uciSecretLine.ReplaceAllString(system.Redact(b.String()), "$1='***'")
	path := s.Sys.Path(LogsPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", i18n.Wrap("logs.write_failed", err)
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	tail := lines
	if len(tail) > 40 {
		tail = tail[len(tail)-40:]
	}
	return s.T("logs.written", LogsPath, len(lines)) + strings.Join(tail, "\n"), nil
}

// FeedMirror is an allowlisted OpenWrt release mirror host for apk distfeeds.
type FeedMirror struct {
	ID   string
	Host string
}

var FeedMirrors = []FeedMirror{
	{ID: "official", Host: "downloads.openwrt.org"},
	{ID: "sjtu", Host: "mirror.sjtu.edu.cn"},
	{ID: "ustc", Host: "mirrors.ustc.edu.cn"},
	{ID: "tuna", Host: "mirrors.tuna.tsinghua.edu.cn"},
	{ID: "aliyun", Host: "mirrors.aliyun.com"},
}

func (s *Service) distfeedsPath() string {
	return s.Sys.Path("/etc/apk/repositories.d/distfeeds.list")
}

// CurrentFeedMirror reports which known mirror the OpenWrt release lines use, "" if unknown.
func (s *Service) CurrentFeedMirror() string {
	b, err := os.ReadFile(s.distfeedsPath())
	if err != nil {
		return ""
	}
	for _, m := range FeedMirrors {
		if strings.Contains(string(b), "://"+m.Host+"/openwrt/releases/") ||
			strings.Contains(string(b), "://"+m.Host+"/releases/") {
			return m.ID
		}
	}
	return ""
}

var feedHostPattern = regexp.MustCompile(`^(https?://)[^/]+(/openwrt/releases/.*|/releases/.*)$`)

// SwitchFeedMirror rewrites only OpenWrt release lines; ZeroWrt plugin lines stay untouched.
// On apk update failure the previous file is restored so feeds never end up broken.
func (s *Service) SwitchFeedMirror(ctx context.Context, id string) (string, error) {
	var target *FeedMirror
	for i := range FeedMirrors {
		if FeedMirrors[i].ID == id {
			target = &FeedMirrors[i]
		}
	}
	if target == nil {
		return "", i18n.Errf("feeds.unknown_mirror", id)
	}
	path := s.distfeedsPath()
	orig, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	changed := 0
	var lines []string
	for _, line := range strings.Split(string(orig), "\n") {
		if m := feedHostPattern.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			// Mirror layouts differ: domestic mirrors nest under /openwrt, official serves /releases directly.
			rest := m[2]
			if target.ID == "official" {
				rest = strings.TrimPrefix(rest, "/openwrt")
			} else if strings.HasPrefix(rest, "/releases/") {
				rest = "/openwrt" + rest
			}
			line = m[1] + target.Host + rest
			changed++
		}
		lines = append(lines, line)
	}
	if changed == 0 {
		return "", i18n.Errf("feeds.no_release_lines")
	}
	content := strings.Join(lines, "\n")
	if err := os.WriteFile(path+".new", []byte(content), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(path+".new", path); err != nil {
		return "", err
	}
	out, err := s.Sys.Run(ctx, s.Sys.APK, "update")
	if err != nil {
		// Roll the file back: a mirror that cannot update must not strand the user.
		_ = os.WriteFile(path, orig, 0o644)
		return "", i18n.Wrap("feeds.switch_failed", err)
	}
	return s.T("feeds.switched", target.Host) + out, nil
}

// TTYDStatus reports the ttyd port/interface and whether the service is enabled.
func (s *Service) TTYDStatus(ctx context.Context) (port, iface string, enabled bool) {
	port = s.Sys.UCIGet(ctx, "ttyd.@ttyd[0].port")
	if port == "" {
		port = "7681"
	}
	iface = s.Sys.UCIGet(ctx, "ttyd.@ttyd[0].interface")
	_, err := os.Stat(s.Sys.Path("/etc/rc.d/S99ttyd"))
	if err != nil {
		// rc.d link names vary by START value; fall back to init script presence check via enabled command.
		if _, e := s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/ttyd"), "enabled"); e == nil {
			enabled = true
		}
	} else {
		enabled = true
	}
	return port, iface, enabled
}

// SetTTYD applies port/enable through uci and restarts only ttyd, never the network.
func (s *Service) SetTTYD(ctx context.Context, port string, enable bool) (string, error) {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || n == 80 || n == 443 || n == 22 {
		return "", i18n.Errf("ttyd.bad_port", port)
	}
	t := &tx{svc: s, ctx: ctx}
	t.set("ttyd.@ttyd[0].port", port)
	if t.err != nil {
		s.Sys.UCIRevert(ctx, "ttyd")
		return "", t.err
	}
	if err := s.Sys.UCICommit(ctx, "ttyd"); err != nil {
		s.Sys.UCIRevert(ctx, "ttyd")
		return "", err
	}
	action := "disable"
	if enable {
		action = "enable"
	}
	if _, err := s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/ttyd"), action); err != nil {
		return "", err
	}
	if enable {
		if _, err := s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/ttyd"), "restart"); err != nil {
			return "", err
		}
		return s.T("ttyd.enabled", port), nil
	}
	if _, err := s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/ttyd"), "stop"); err != nil {
		return "", err
	}
	return s.T("ttyd.disabled"), nil
}

const CertZipPath = "/tmp/cert.zip"

// ImportCertZip installs a user-uploaded ZIP holding cert+key for LuCI HTTPS (nginx or uhttpd).
// The zip is never extracted to disk by name: entries are matched by basename
// allowlist, so path traversal entries cannot escape.
func (s *Service) ImportCertZip(ctx context.Context) (string, error) {
	zipPath := s.Sys.Path(CertZipPath)
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", i18n.Errf("cert.zip_missing", CertZipPath)
	}
	defer r.Close()
	var certData, keyData []byte
	for _, f := range r.File {
		base := strings.ToLower(filepath.Base(f.Name))
		isCert := strings.HasSuffix(base, ".crt") || base == "cert.pem" || base == "fullchain.pem"
		isKey := strings.HasSuffix(base, ".key") || base == "key.pem" || base == "privkey.pem"
		if !isCert && !isKey {
			continue
		}
		if f.UncompressedSize64 > 1<<20 {
			return "", i18n.Errf("cert.too_large", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 1<<20))
		rc.Close()
		if err != nil {
			return "", err
		}
		if isCert && certData == nil {
			certData = data
		}
		if isKey && keyData == nil {
			keyData = data
		}
	}
	if certData == nil || keyData == nil {
		return "", i18n.Errf("cert.incomplete")
	}
	if !strings.Contains(string(certData), "BEGIN CERTIFICATE") ||
		!strings.Contains(string(keyData), "PRIVATE KEY") {
		return "", i18n.Errf("cert.bad_pem")
	}
	// Pair check before touching uhttpd: a mismatched pair would break LuCI HTTPS.
	if _, err := tls.X509KeyPair(certData, keyData); err != nil {
		return "", i18n.Errf("cert.bad_pem")
	}
	// ZeroWrt serves LuCI via nginx (UCI _lan server); stock OpenWrt uses uhttpd.
	nginx := false
	if _, err := os.Stat(s.Sys.Path("/etc/config/nginx")); err == nil {
		nginx = true
	}
	certRel, keyRel, svc, pkg := "/etc/uhttpd.crt", "/etc/uhttpd.key", "uhttpd", "uhttpd"
	if nginx {
		certRel, keyRel, svc, pkg = "/etc/nginx/conf.d/_lan.crt", "/etc/nginx/conf.d/_lan.key", "nginx", "nginx"
	}
	certPath, keyPath := s.Sys.Path(certRel), s.Sys.Path(keyRel)
	if err := os.MkdirAll(filepath.Dir(certPath), 0o755); err != nil {
		return "", err
	}
	for _, p := range []string{certPath, keyPath} {
		if b, err := os.ReadFile(p); err == nil {
			_ = os.WriteFile(p+".bak", b, 0o600)
		}
	}
	restoreFiles := func() {
		for _, p := range []string{certPath, keyPath} {
			if b, e := os.ReadFile(p + ".bak"); e == nil {
				_ = os.WriteFile(p, b, 0o600)
			}
		}
	}
	if err := os.WriteFile(certPath, certData, 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(keyPath, keyData, 0o600); err != nil {
		restoreFiles()
		return "", err
	}
	t := &tx{svc: s, ctx: ctx}
	if nginx {
		t.set("nginx._lan.ssl_certificate", certRel)
		t.set("nginx._lan.ssl_certificate_key", keyRel)
		t.set("nginx._lan.ssl_session_cache", "shared:SSL:32k")
		t.set("nginx._lan.ssl_session_timeout", "64m")
		// Without this, nginx-util check_ssl would regenerate a self-signed pair over ours.
		t.del("nginx._lan.uci_manage_ssl")
		// Keep port 80 alongside 443 so a bad cert can never lock the user out of LuCI.
		t.del("nginx._lan.listen")
		for _, listen := range []string{"80 default_server", "[::]:80 default_server", "443 ssl default_server", "[::]:443 ssl default_server"} {
			t.addList("nginx._lan.listen", listen)
		}
	} else {
		t.set("uhttpd.main.cert", certRel)
		t.set("uhttpd.main.key", keyRel)
		t.set("uhttpd.main.redirect_https", "1")
	}
	if t.err != nil {
		s.Sys.UCIRevert(ctx, pkg)
		restoreFiles()
		return "", t.err
	}
	if err := s.Sys.UCICommit(ctx, pkg); err != nil {
		s.Sys.UCIRevert(ctx, pkg)
		restoreFiles()
		return "", err
	}
	if _, err := s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/"+svc), "restart"); err != nil {
		restoreFiles()
		_, _ = s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/"+svc), "restart")
		return "", i18n.Wrap("cert.restart_failed", err)
	}
	return s.T("cert.installed"), nil
}
