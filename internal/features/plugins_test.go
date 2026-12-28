// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// The uninstall package registers a top-level VUM menu in its Lua
// controller and hard-codes admin/vum/uninstall in its JS; both must
// move under Services together or the page APIs 404.
func TestMoveUninstallMenu(t *testing.T) {
	root := t.TempDir()
	controller := filepath.Join(root, "usr/lib/lua/luci/controller/uninstall.lua")
	js := filepath.Join(root, "www/luci-static/resources/view/uninstall/main.js")
	for _, p := range []string{controller, js} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lua := "entry({ 'admin', 'vum'}, firstchild(), _('VUM'), 60)\n" +
		"entry({ 'admin', 'vum', 'uninstall'}, view('uninstall/main'), _('x'), 90)\n" +
		"entry({ 'admin', 'vum', 'uninstall', 'list'}, call('action_list')).leaf = true\n"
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
	if strings.Contains(string(got), "vum") {
		t.Errorf("controller still mentions vum:\n%s", got)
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
