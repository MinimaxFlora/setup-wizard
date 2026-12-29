// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/system"
)

// TestMoveUninstallMenu: Lua and JS both hard-code admin/vum/uninstall; both must move or APIs 404.
func TestMoveUninstallMenu(t *testing.T) {
	root := t.TempDir()
	controller := filepath.Join(root, "usr/lib/lua/luci/controller/uninstall.lua")
	js := filepath.Join(root, "www/luci-static/resources/view/uninstall/main.js")
	for _, p := range []string{controller, js} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Real controller shape: the parent entry is assigned to a local that
	// following lines keep using; deleting that line crashed LuCI (e nil).
	lua := "local e\n" +
		"e = entry({'admin', 'vum'}, firstchild(), _('VUM插件库'), 60)\n" +
		"e.dependent = true\n" +
		"e.icon = '/luci-static/resources/icons/vumcj.svg'\n" +
		"local vum_plugin = false\n" +
		"entry({'admin', 'vum', 'uninstall'}, view('uninstall/main'), _('高级卸载'), 90)\n" +
		"entry({'admin', 'vum', 'uninstall', 'list'}, call('action_list')).leaf = true\n"
	if err := os.WriteFile(controller, []byte(lua), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(js, []byte("L.url('admin/vum/uninstall/list')"), 0o644); err != nil {
		t.Fatal(err)
	}
	sys := &system.System{Root: root, Exec: func(context.Context, string, string, ...string) (string, error) {
		return "", nil
	}}
	svc := &Service{Sys: sys, Tr: i18n.New("en")}
	var logs []string
	svc.moveUninstallMenu(context.Background(), func(s string) { logs = append(logs, s) })
	got, _ := os.ReadFile(controller)
	if strings.Contains(string(got), "'admin', 'vum'") {
		t.Errorf("controller still routes under vum:\n%s", got)
	}
	if !strings.Contains(string(got), "vumcj.svg") || !strings.Contains(string(got), "vum_plugin") {
		t.Errorf("non-route vum mentions must survive:\n%s", got)
	}
	if !strings.Contains(string(got), "e = {}") || !strings.Contains(string(got), "e.dependent = true") {
		t.Errorf("parent variable not preserved as dummy table:\n%s", got)
	}
	if !strings.Contains(string(got), "'admin', 'services', 'uninstall'") {
		t.Errorf("controller not moved to services:\n%s", got)
	}
	gotJS, _ := os.ReadFile(js)
	if string(gotJS) != "L.url('admin/services/uninstall/list')" {
		t.Errorf("js not rewritten: %s", gotJS)
	}
	if len(logs) != 1 {
		t.Errorf("expected one menu-moved log line, got %v", logs)
	}
	// Idempotent: a second run changes nothing and logs nothing.
	logs = nil
	svc.moveUninstallMenu(context.Background(), func(s string) { logs = append(logs, s) })
	if len(logs) != 0 {
		t.Errorf("second run should be a no-op, logged %v", logs)
	}
}

// A multi-line parent entry cannot be rewritten confidently: the file must
// be left untouched rather than risk breaking LuCI.
func TestMoveUninstallMenuAbortsOnUnknownShape(t *testing.T) {
	lua := "local e = entry({'admin', 'vum'},\n firstchild(), _('VUM'), 60)\ne.dependent = false\n"
	if _, ok := moveUninstallLua(lua); ok {
		t.Fatal("multi-line parent entry must abort migration")
	}
}

func TestPluginMarketStoreAndQuickStart(t *testing.T) {
	byID := map[string]Plugin{}
	for _, p := range Plugins {
		byID[p.ID] = p
	}
	store, ok := byID["store"]
	if !ok || store.Asset != "luci-app-store.run" {
		t.Fatalf("iStore market entry wrong: %+v", store)
	}
	if asset, err := store.AssetFor("aarch64_cortex-a53"); err != nil || asset != "luci-app-store.run" {
		t.Errorf("iStore is arch-generic: %s %v", asset, err)
	}
	qs, ok := byID["quickstart"]
	if !ok || qs.ArchOnly != "x86_64" {
		t.Fatalf("QuickStart market entry wrong: %+v", qs)
	}
	if asset, err := qs.AssetFor("x86_64"); err != nil || asset != "luci-app-quickstart-x86_64.run" {
		t.Errorf("QuickStart x86_64 asset: %s %v", asset, err)
	}
	for _, arch := range []string{"aarch64_generic", "aarch64_cortex-a53", "arm_cortex-a7"} {
		if _, err := qs.AssetFor(arch); err == nil {
			t.Errorf("QuickStart must refuse %s", arch)
		}
		if qs.Supported(arch) {
			t.Errorf("QuickStart Supported(%s) = true", arch)
		}
	}
	if !qs.Supported("x86_64") || !qs.Supported("") {
		t.Error("QuickStart must support x86_64 and unknown arch probe")
	}
}

// Small-flash devices must be refused before any download, with numbers.
func TestCheckSpaceRefusesWhenOverlayTooSmall(t *testing.T) {
	sys := &system.System{Root: t.TempDir(), FreeBytes: func(string) (uint64, error) { return 10 << 20, nil }}
	svc := &Service{Sys: sys, Tr: i18n.New("en")}
	p := Plugins[4] // PassWall2, largest estimate
	if err := svc.checkSpace(p); err == nil || !strings.Contains(svc.Tr.Format(err), "168") {
		t.Fatalf("expected no-space error with need, got %v", err)
	}
	sys.FreeBytes = func(string) (uint64, error) { return 1 << 30, nil }
	if err := svc.checkSpace(p); err != nil {
		t.Fatalf("enough space must pass: %v", err)
	}
	// Probe failure must not block installs on odd setups.
	sys.FreeBytes = func(string) (uint64, error) { return 0, os.ErrNotExist }
	if err := svc.checkSpace(p); err != nil {
		t.Fatalf("probe failure must not block: %v", err)
	}
	for _, pl := range Plugins {
		if pl.NeedMiB == 0 {
			t.Errorf("plugin %s missing space estimate", pl.ID)
		}
	}
}
