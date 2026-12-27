// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

func TestArchTag(t *testing.T) {
	cases := map[string]string{
		"x86_64": "x64", "amd64": "x64",
		"aarch64_cortex-a53": "arm64", "arm64": "arm64",
	}
	for raw, want := range cases {
		got, err := system.ArchTag(raw)
		if err != nil || got != want {
			t.Fatalf("ArchTag(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := system.ArchTag("mips"); err == nil {
		t.Fatal("ArchTag(mips) should fail")
	}
}

func TestMaskToPrefix(t *testing.T) {
	if p, err := system.MaskToPrefix("255.255.255.0"); err != nil || p != 24 {
		t.Fatalf("prefix = %d, %v", p, err)
	}
	if _, err := system.MaskToPrefix("255.0.255.0"); err == nil {
		t.Fatal("non-contiguous mask should fail")
	}
}

func TestValidatePlan(t *testing.T) {
	svc := New(system.New())
	if err := svc.ValidatePlan(NetworkPlan{Mode: "bypass", LANIP: "999.1.1.1"}); err == nil {
		t.Fatal("invalid LAN IP should fail")
	}
	if err := svc.ValidatePlan(NetworkPlan{Mode: "pppoe"}); err == nil {
		t.Fatal("pppoe without credentials should fail")
	}
	if err := svc.ValidatePlan(NetworkPlan{Mode: "bypass", Gateway: "10.0.0.1"}); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreFeedsIdempotent(t *testing.T) {
	root := t.TempDir()
	sys := system.New()
	sys.Root = root
	sys.APK = "true"
	mustWrite(t, filepath.Join(root, "etc/apk/arch"), "x86_64\n")
	mustWrite(t, filepath.Join(root, "etc/apk/world"), "kernel=7.4~abc-r1\n")
	mustWrite(t, filepath.Join(root, "etc/apk/repositories.d/distfeeds.list"),
		"https://mirror.sjtu.edu.cn/openwrt/releases/25.12.7/packages/x86_64/base/packages.adb\n"+
			"https://kmod.tatalvpai.vip/old/packages.adb\n")
	svc := New(sys)
	for i := 0; i < 2; i++ {
		if _, err := svc.RestoreFeeds(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(filepath.Join(root, "etc/apk/repositories.d/distfeeds.list"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), "tatalvpai.vip") != 3 {
		t.Fatalf("expected 3 custom feeds, got:\n%s", b)
	}
	if !strings.Contains(string(b), "mirror.sjtu.edu.cn") {
		t.Fatalf("upstream line lost:\n%s", b)
	}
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
