// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"fmt"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/mirror"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
	"github.com/MinimaxFlora/setup-wizard/internal/theme"
	"github.com/MinimaxFlora/setup-wizard/internal/ui"
)

// frame draws the current screen into the fixed layout: status strip,
// board card, menu/form/task/report card, key hints. Rendering reads
// only the App snapshot; it never probes the host.
func (a *App) frame() string {
	w := a.frameWidth()
	lines := []string{a.statusStrip(w)}
	if remaining, pending := a.svc.PendingRollback(); pending && a.form == nil && a.task == nil {
		lines = append(lines, a.style().Accented(a.ic.Warn+
			" 网络改动已立即生效，"+itoa(remaining)+" 秒内请到「网络设置」确认保留，超时自动恢复旧配置防失联"))
	}
	switch {
	case a.form != nil:
		lines = append(lines, a.formCard(w)...)
	case a.task != nil:
		lines = append(lines, a.taskCard(w)...)
	case a.report != nil:
		lines = append(lines, a.reportCard(w)...)
	default:
		lines = append(lines, a.boardCard(w)...)
		lines = append(lines, a.menuCard(w)...)
	}
	if a.toast != "" {
		lines = append(lines, a.style().Accented(a.ic.Info+" "+a.toast))
	}
	lines = append(lines, a.hints())
	return ui.Fit(lines, a.width, a.height)
}

func (a *App) statusStrip(w int) string {
	st := a.status
	wan := st.WANProto
	if wan == "" {
		wan = "--"
	}
	return ui.Strip(a.style(), []ui.StripItem{
		{Icon: a.ic.Host, Label: "固件", Value: orDash(st.Firmware)},
		{Icon: a.ic.Globe, Label: "LAN", Value: orDash(st.LANNet), Kind: ui.KindAccent},
		{Icon: a.ic.Link, Label: "WAN", Value: wan},
		{Icon: a.ic.Download, Label: "加速源", Value: mirror.ByID(st.MirrorID).Name},
		{Icon: a.ic.Core, Label: "向导", Value: "v" + system.Version},
	}, w)
}

func orDash(s string) string {
	if s == "" {
		return "--"
	}
	return s
}

func (a *App) boardCard(w int) []string {
	st := a.style()
	inner := ui.InnerWidth(st, w)
	// The strip already carries firmware/LAN/WAN/mirror/version; the
	// board adds only what the strip cannot show.
	left := [][2]string{
		{"架构", orDash(a.status.Arch)},
		{"WAN 口", orDash(a.status.WANPort)},
	}
	right := [][2]string{
		{"网口", strings.Join(a.status.Ports, " ")},
		{"外观", a.skin.Name},
	}
	var body []string
	if inner >= 56 {
		body = ui.TwoCol(st, left, right, inner)
	} else {
		body = ui.KV(st, append(left, right...), inner)
	}
	return ui.Card(st, "ZEROWRT 设置向导", a.skin.Name, body, w)
}

func (a *App) menuCard(w int) []string {
	st := a.style()
	m := a.stack[len(a.stack)-1]
	inner := ui.InnerWidth(st, w)
	var body []string
	for i, it := range m.items {
		row := fmt.Sprintf("[%d] %s %s", i+1, a.ic.Glyph(it.icon), it.label)
		if it.desc != "" {
			row += "  " + it.desc
		}
		row = theme.Pad(theme.Truncate(row, inner), inner)
		if i == m.index {
			body = append(body, st.SelectedRow(a.ic.Arrow+row[1:]))
		} else {
			body = append(body, st.Value(row))
		}
	}
	return ui.Card(st, m.title, fmt.Sprintf("%d/%d", m.index+1, len(m.items)), body, w)
}

func (a *App) hints() string {
	st := a.style()
	switch {
	case a.form != nil:
		return st.Dim("Tab/Enter 下一项 · Esc 取消")
	case a.task != nil:
		return st.Dim("Esc 取消任务")
	case a.report != nil:
		return st.Dim("↑↓ 滚动 · Esc 返回")
	default:
		return st.Dim("↑↓ 选择 · Enter 确认 · 数字直达 · Esc 返回 · q 退出 · d 深浅切换")
	}
}

// wrapLines splits text into display lines of at most w columns.
func wrapLines(text string, w int) []string {
	var out []string
	for _, para := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		for len([]rune(para)) > w {
			out = append(out, theme.Truncate(para, w))
			para = string([]rune(para)[w:])
		}
		out = append(out, para)
	}
	return out
}

func itoa(n int) string { return fmt.Sprint(n) }
