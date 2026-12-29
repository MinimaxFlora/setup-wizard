// SPDX-License-Identifier: MIT
package features

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeDistfeeds(t *testing.T, root, content string) {
	t.Helper()
	p := filepath.Join(root, "etc/apk/repositories.d/distfeeds.list")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSwitchFeedMirrorKeepsPluginLines(t *testing.T) {
	svc, rec, root := testService(t)
	writeDistfeeds(t, root, "https://mirror.sjtu.edu.cn/openwrt/releases/25.12.7/packages/x86_64/base/packages.adb\n"+
		"https://package.tatalvpai.vip/openwrt-25.12/x86_64/packages.adb\n")
	if got := svc.CurrentFeedMirror(); got != "sjtu" {
		t.Fatalf("current=%q want sjtu", got)
	}
	if _, err := svc.SwitchFeedMirror(context.Background(), "official"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "etc/apk/repositories.d/distfeeds.list"))
	if !strings.Contains(string(b), "https://downloads.openwrt.org/releases/25.12.7/") {
		t.Errorf("official line wrong:\n%s", b)
	}
	if !strings.Contains(string(b), "package.tatalvpai.vip") {
		t.Errorf("plugin line lost:\n%s", b)
	}
	if !rec.has("update") {
		t.Errorf("apk update not run: %v", rec.calls)
	}
	if _, err := svc.SwitchFeedMirror(context.Background(), "ustc"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(root, "etc/apk/repositories.d/distfeeds.list"))
	if !strings.Contains(string(b), "https://mirrors.ustc.edu.cn/openwrt/releases/") {
		t.Errorf("ustc line wrong:\n%s", b)
	}
}

func TestSwitchFeedMirrorRollsBackOnUpdateFailure(t *testing.T) {
	svc, rec, root := testService(t)
	orig := "https://mirror.sjtu.edu.cn/openwrt/releases/25.12.7/packages/x86_64/base/packages.adb\n"
	writeDistfeeds(t, root, orig)
	rec.failOn = "update"
	if _, err := svc.SwitchFeedMirror(context.Background(), "official"); err == nil {
		t.Fatal("switch must fail when apk update fails")
	}
	b, _ := os.ReadFile(filepath.Join(root, "etc/apk/repositories.d/distfeeds.list"))
	if string(b) != orig {
		t.Errorf("feeds not rolled back:\n%s", b)
	}
}

func TestCaptureLogsRedactsSecrets(t *testing.T) {
	svc, rec, root := testService(t)
	rec.network = "network.wan.password='topsecret'\n"
	out, err := svc.CaptureLogs(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "topsecret") {
		t.Errorf("logs leaked secret:\n%s", out)
	}
	data, err := os.ReadFile(filepath.Join(root, "tmp/zerotools-logs.txt"))
	if err != nil || strings.Contains(string(data), "topsecret") {
		t.Errorf("log file wrong: %v", err)
	}
}

func TestSetTTYDValidatesPort(t *testing.T) {
	svc, rec, _ := testService(t)
	for _, bad := range []string{"0", "65536", "80", "abc"} {
		if _, err := svc.SetTTYD(context.Background(), bad, true); err == nil {
			t.Errorf("port %s must be refused", bad)
		}
	}
	if _, err := svc.SetTTYD(context.Background(), "7682", true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"set ttyd.@ttyd[0].port=7682", "/etc/init.d/ttyd enable", "/etc/init.d/ttyd restart"} {
		if !rec.has(want) {
			t.Errorf("missing %q in %v", want, rec.calls)
		}
	}
}

func TestImportCertZip(t *testing.T) {
	svc, rec, root := testService(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1),
		Subject: pkix.Name{CommonName: "test"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	zipPath := filepath.Join(root, "tmp/cert.zip")
	if err := os.MkdirAll(filepath.Dir(zipPath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range map[string][]byte{"../evil/fullchain.pem": certPEM, "privkey.pem": keyPEM} {
		w, _ := zw.Create(name)
		w.Write(data)
	}
	zw.Close()
	f.Close()
	if _, err := svc.ImportCertZip(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "etc/uhttpd.crt")); err != nil {
		t.Errorf("cert not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "evil")); !os.IsNotExist(err) {
		t.Errorf("zip traversal escaped: %v", err)
	}
	for _, want := range []string{"set uhttpd.main.cert=/etc/uhttpd.crt", "/etc/init.d/uhttpd restart"} {
		if !rec.has(want) {
			t.Errorf("missing %q in %v", want, rec.calls)
		}
	}
}

func TestImportCertZipNginx(t *testing.T) {
	svc, rec, root := testService(t)
	if err := os.WriteFile(filepath.Join(root, "etc/config/nginx"), []byte("config server '_lan'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(2),
		Subject: pkix.Name{CommonName: "test"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	zipPath := filepath.Join(root, "tmp/cert.zip")
	os.MkdirAll(filepath.Dir(zipPath), 0o755)
	f, _ := os.Create(zipPath)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("fullchain.pem")
	w.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	w, _ = zw.Create("privkey.pem")
	w.Write(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	zw.Close()
	f.Close()
	if _, err := svc.ImportCertZip(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"set nginx._lan.ssl_certificate=/etc/nginx/conf.d/_lan.crt",
		"set nginx._lan.ssl_certificate_key=/etc/nginx/conf.d/_lan.key",
		"delete nginx._lan.uci_manage_ssl",
		"add_list nginx._lan.listen=443 ssl default_server",
		"add_list nginx._lan.listen=80 default_server",
		"/etc/init.d/nginx restart",
	} {
		if !rec.has(want) {
			t.Errorf("missing %q in %v", want, rec.calls)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "etc/nginx/conf.d/_lan.key")); err != nil {
		t.Errorf("nginx key not installed: %v", err)
	}
}
