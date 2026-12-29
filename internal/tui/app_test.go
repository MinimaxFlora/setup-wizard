// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/MinimaxFlora/zerotools/internal/features"
	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/icons"
	"github.com/MinimaxFlora/zerotools/internal/system"
	"github.com/MinimaxFlora/zerotools/internal/theme"
)

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

func testApp(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()
	for _, p := range []string{"eth0", "eth1"} {
		if err := os.MkdirAll(filepath.Join(root, "sys/class/net", p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sys := system.New()
	sys.Root = root
	sys.Exec = func(ctx context.Context, stdin, name string, args ...string) (string, error) {
		return "", nil
	}
	return New(sys, features.New(sys), Options{})
}

func TestSnapshotFitsTerminal(t *testing.T) {
	a := testApp(t)
	a.status = system.Status{Firmware: "25.12", LANNet: "10.0.0.1/24", WANProto: "dhcp", Arch: "x86_64"}
	a.ready = true
	for _, size := range [][2]int{{100, 36}, {80, 24}, {60, 20}, {40, 15}} {
		frame := a.Snapshot(size[0], size[1])
		lines := strings.Split(frame, "\n")
		if len(lines) > size[1] {
			t.Errorf("%dx%d: %d lines", size[0], size[1], len(lines))
		}
		for _, line := range lines {
			if w := lipgloss.Width(line); w > size[0] {
				t.Errorf("%dx%d: line width %d: %q", size[0], size[1], w, ansi.ReplaceAllString(line, ""))
			}
		}
		if !strings.Contains(ansi.ReplaceAllString(frame, ""), "主菜单") {
			t.Errorf("%dx%d: menu missing", size[0], size[1])
		}
	}
}

func TestKernelAndCPUInBoardNotStrip(t *testing.T) {
	a := testApp(t)
	a.status = system.Status{Firmware: "25.12", Kernel: "7.4", LANNet: "10.0.0.1/24", WANProto: "dhcp", WANPort: "eth1", Arch: "x86_64"}
	a.cpu, a.cpuOK, a.ready = 42, true, true
	lines := strings.Split(ansi.ReplaceAllString(a.Snapshot(100, 36), ""), "\n")
	if strings.Contains(lines[0], "7.4") || strings.Contains(lines[0], "42%") {
		t.Errorf("kernel/CPU leaked into status strip: %q", lines[0])
	}
	wanRow, kernelRow := -1, -1
	for i, line := range lines {
		if strings.Contains(line, "eth1") {
			wanRow = i
		}
		if strings.Contains(line, "7.4") && strings.Contains(line, "42%") {
			kernelRow = i
		}
	}
	if wanRow < 0 || kernelRow <= wanRow {
		t.Errorf("kernel/CPU row %d not below WAN port row %d", kernelRow, wanRow)
	}
}

func TestNavigationAndQuit(t *testing.T) {
	a := testApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
	if !a.View().AltScreen {
		t.Fatal("view must be alt-screen")
	}
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if len(a.stack) != 2 {
		t.Fatalf("enter should push submenu, stack=%d", len(a.stack))
	}
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	if len(a.stack) != 1 {
		t.Fatal("esc should pop")
	}
	_, cmd := a.Update(tea.KeyPressMsg(tea.Key{Code: 'q', Text: "q"}))
	if cmd == nil {
		t.Fatal("q should quit")
	}
}

func TestFormValidationKeepsOpen(t *testing.T) {
	a := testApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
	a.resetPasswordAction()
	if a.form == nil {
		t.Fatal("form should open")
	}
	for _, r := range "abc" {
		a.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	for _, r := range "xyz" {
		a.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if a.form == nil || a.form.err == "" {
		t.Fatal("mismatched passwords must keep the form open with an error")
	}
}

func TestNetworkMenuHasNoKeepOrRestoreLastItem(t *testing.T) {
	a := testApp(t)
	m := a.networkMenu()
	for _, it := range m.items {
		if strings.Contains(it.label, "确认保留") || strings.Contains(it.label, "恢复上次") {
			t.Fatalf("menu must not offer keep/restore-last: %q", it.label)
		}
	}
	found := map[string]bool{}
	for _, it := range m.items {
		found[it.label] = true
	}
	for _, want := range []string{"网络向导", "网口绑定", "一键恢复默认设置（恢复原状）"} {
		if !found[want] {
			t.Errorf("network menu missing %q", want)
		}
	}
}

func TestAppearanceMenuBottomItemsReadable(t *testing.T) {
	for _, skin := range []string{"jade", "graphite"} {
		a := testApp(t)
		if s, ok := theme.SkinByID(skin); ok {
			a.skin = s
		}
		a.status = system.Status{Firmware: "25.12.7", LANNet: "10.0.0.1/24", WANProto: "dhcp", Arch: "x86_64"}
		a.ready = true
		a.stack = append(a.stack, a.appearanceMenu())
		top := a.stack[len(a.stack)-1]
		for _, idx := range []int{len(top.items) - 2, len(top.items) - 1} {
			top.index = idx
			frame := ansi.ReplaceAllString(a.Snapshot(100, 36), "")
			if strings.Contains(frame, "深色 / 浅色切换") {
				t.Fatalf("%s idx %d: dark/light must not be a menu item (d key only):\n%s", skin, idx, frame)
			}
			if !strings.Contains(frame, "图标 Symbols / ASCII 切换") {
				t.Fatalf("%s idx %d: bottom items missing:\n%s", skin, idx, frame)
			}
			for _, line := range strings.Split(a.Snapshot(100, 36), "\n") {
				if w := lipgloss.Width(line); w > 100 {
					t.Fatalf("%s idx %d: line overflows: %d", skin, idx, w)
				}
			}
		}
	}
}

func TestDarkToggleKeyAndHints(t *testing.T) {
	a := testApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
	before := a.dark
	a.Update(tea.KeyPressMsg(tea.Key{Code: 'd', Text: "d"}))
	if a.dark == before {
		t.Fatal("d must toggle dark/light")
	}
	if !strings.Contains(ansi.ReplaceAllString(a.hints(), ""), "d 深浅切换") {
		t.Fatalf("hints must advertise d: %q", a.hints())
	}
}

func TestMenuLayoutOrder(t *testing.T) {
	a := testApp(t)
	root := a.rootMenu()
	wantRoot := []string{"网络设置", "插件市场", "基本设置", "外观"}
	for i, want := range wantRoot {
		if root.items[i].label != want {
			t.Errorf("root[%d]=%q want %q", i, root.items[i].label, want)
		}
	}
	net := a.networkMenu()
	if net.items[0].label != "网口绑定" || net.items[1].label != "网络向导" {
		t.Errorf("network menu must start with port binding then guide: %q, %q",
			net.items[0].label, net.items[1].label)
	}
	basic := a.basicMenu()
	if !strings.HasPrefix(basic.items[0].label, "语言") {
		t.Errorf("basic settings must start with language: %q", basic.items[0].label)
	}
	seen := map[string]bool{}
	for _, it := range root.items {
		seen[it.label] = true
	}
	for _, it := range basic.items {
		if seen[it.label] {
			t.Errorf("duplicated menu entry %q", it.label)
		}
	}
}

func TestLanguageMenuAndSwitch(t *testing.T) {
	a := testApp(t)
	m := a.languageMenu()
	if !strings.Contains(m.items[0].label, "跟随 LuCI") {
		t.Fatalf("first language entry must follow LuCI: %q", m.items[0].label)
	}
	if len(m.items) != 44 {
		t.Fatalf("language menu entries=%d want 44 (follow + 43)", len(m.items))
	}
	a.stack = []*menu{a.rootMenu(), a.basicMenu(), m}
	a.switchLanguage("de")
	if a.tr.Code() != "de" {
		t.Fatalf("language not switched: %s", a.tr.Code())
	}
	if got := a.stack[0].title; got == "主菜单" {
		t.Fatalf("stack not rebuilt in new language: %q", got)
	}
}

func TestPortBindingToggle(t *testing.T) {
	a := testApp(t)
	a.portBindingAction()
	if a.binding == nil {
		t.Fatal("binding screen must open")
	}
	top := a.stack[len(a.stack)-1]
	if !top.binding {
		t.Fatal("binding menu flag missing")
	}
	a.togglePort("eth0")
	if a.binding.wan != "eth0" {
		t.Fatalf("wan=%q want eth0", a.binding.wan)
	}
	a.togglePort("eth1")
	if a.binding.wan != "eth1" {
		t.Fatalf("wan=%q want eth1", a.binding.wan)
	}
	frame := ansi.ReplaceAllString(a.Snapshot(100, 36), "")
	if !strings.Contains(frame, "eth0  [x] LAN  [ ] WAN") || !strings.Contains(frame, "eth1  [ ] LAN  [x] WAN") {
		t.Fatalf("binding frame wrong:\n%s", frame)
	}
	a.togglePort("eth1")
	if a.binding.wan != "" {
		t.Fatalf("wan=%q want all LAN", a.binding.wan)
	}
}

// One progress bar with percent/size/rate replaces per-line download logs.
func TestProgressBar(t *testing.T) {
	task := &taskModel{}
	task.setProgress(50<<20, 100<<20)
	bar := task.progressBar(20)
	if !strings.Contains(bar, "50%") || !strings.Contains(bar, "50.0 MiB / 100.0 MiB") {
		t.Fatalf("bar = %q", bar)
	}
	if strings.Count(bar, "█") != 10 {
		t.Fatalf("filled cells wrong: %q", bar)
	}
}

func TestErrorLinesExtractsFailures(t *testing.T) {
	lines := []string{"Downloading...", "apk: installing", "ERROR: unable to select packages", "done"}
	got := errorLines(lines)
	if len(got) != 1 || !strings.Contains(got[0], "ERROR") {
		t.Fatalf("got %v", got)
	}
}

// Quiet install card: stage + bar only, raw installer lines stay hidden.
func TestQuietTaskCard(t *testing.T) {
	a := &App{tr: i18n.New("en"), skin: theme.DefaultSkin(), dark: true, ic: icons.Symbols(), width: 100, height: 36}
	a.task = &taskModel{title: "Downloading X", quiet: true, start: time.Now(),
		lines: []string{"Downloading luci-app-x.run ...", "apk: installing noise", "Verifying SHA-256 checksum ..."}}
	a.task.setProgress(25<<20, 100<<20)
	card := strings.Join(a.taskCard(100), "\n")
	if !strings.Contains(card, "25%") || !strings.Contains(card, "Verifying") {
		t.Fatalf("card missing bar/stage:\n%s", card)
	}
	if strings.Contains(card, "apk: installing noise") {
		t.Fatalf("raw log leaked into quiet card:\n%s", card)
	}
}
