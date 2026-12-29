// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"fmt"
	"strings"

	"github.com/MinimaxFlora/zerotools/internal/mirror"
	"github.com/MinimaxFlora/zerotools/internal/system"
	"github.com/MinimaxFlora/zerotools/internal/theme"
	"github.com/MinimaxFlora/zerotools/internal/ui"
)

// Rendering reads only the snapshot; it never probes the host.
func (a *App) frame() string {
	w := a.frameWidth()
	lines := []string{a.statusStrip(w)}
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
	cpu := "--"
	if a.cpuOK {
		cpu = fmt.Sprintf("%.0f%%", a.cpu)
	}
	return ui.Strip(a.style(), []ui.StripItem{
		{Icon: a.ic.Host, Label: a.t("status.firmware"), Value: orDash(st.Firmware)},
		{Icon: a.ic.Core, Label: a.t("status.kernel"), Value: orDash(st.Kernel)},
		{Icon: a.ic.Globe, Label: "LAN", Value: orDash(st.LANNet), Kind: ui.KindAccent},
		{Icon: a.ic.Link, Label: "WAN", Value: wan},
		{Icon: a.ic.Core, Label: "CPU", Value: cpu},
		{Icon: a.ic.Download, Label: a.t("status.mirror"), Value: mirror.ByID(st.MirrorID).DisplayName(a.tr)},
		{Icon: a.ic.Core, Label: a.t("status.wizard"), Value: "v" + system.Version},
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
	// The board adds only what the status strip cannot already show.
	left := [][2]string{
		{a.t("board.arch"), orDash(a.status.Arch)},
		{a.t("board.wan_port"), orDash(a.status.WANPort)},
	}
	right := [][2]string{
		{a.t("board.ports"), strings.Join(a.status.Ports, " ")},
		{a.t("menu.appearance"), a.skin.Name},
	}
	var body []string
	if inner >= 56 {
		body = ui.TwoCol(st, left, right, inner)
	} else {
		body = ui.KV(st, append(left, right...), inner)
	}
	return ui.Card(st, a.t("app.title"), a.skin.Name, body, w)
}

func (a *App) menuCard(w int) []string {
	st := a.style()
	m := a.stack[len(a.stack)-1]
	inner := ui.InnerWidth(st, w)
	// Window-scroll long menus (the language picker) instead of overflowing the frame.
	maxRows := a.height - 16
	if maxRows < 4 {
		maxRows = 4
	}
	start := 0
	if m.index >= maxRows {
		start = m.index - maxRows + 1
	}
	end := start + maxRows
	if end > len(m.items) {
		end = len(m.items)
	}
	var body []string
	for i := start; i < end; i++ {
		it := m.items[i]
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
		return st.Dim(a.t("hint.form"))
	case a.task != nil:
		return st.Dim(a.t("task.log_hint"))
	case a.report != nil:
		return st.Dim(a.t("hint.report"))
	default:
		return st.Dim(a.t("hint.menu"))
	}
}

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
