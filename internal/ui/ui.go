// SPDX-License-Identifier: MIT
package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"github.com/MinimaxFlora/setup-wizard/internal/features"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

var (
	mauve   = lipgloss.Color("#CBA6F7")
	blue    = lipgloss.Color("#89B4FA")
	teal    = lipgloss.Color("#94E2D5")
	green   = lipgloss.Color("#A6E3A1")
	text    = lipgloss.Color("#CDD6F4")
	subtext = lipgloss.Color("#A6ADC8")
	overlay = lipgloss.Color("#6C7086")
	surface = lipgloss.Color("#313244")

	cardStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(mauve).
			Padding(1, 2).
			Width(72)
	subtitleStyle = lipgloss.NewStyle().Foreground(subtext)
	chipLabel     = lipgloss.NewStyle().Foreground(overlay).Background(surface)
	chipValue     = lipgloss.NewStyle().Foreground(text).Bold(true).Background(surface)
	footerStyle   = lipgloss.NewStyle().Foreground(overlay)
	menuTitle     = lipgloss.NewStyle().Foreground(mauve).Bold(true)
	itemStyle     = lipgloss.NewStyle().Foreground(subtext)
	selectedStyle = lipgloss.NewStyle().Foreground(text).Bold(true).Background(surface)
	accentStyle   = lipgloss.NewStyle().Foreground(mauve).Bold(true)
	numStyle      = lipgloss.NewStyle().Foreground(blue)
	selNumStyle   = lipgloss.NewStyle().Foreground(teal).Bold(true).Background(surface)
	helpStyle     = lipgloss.NewStyle().Foreground(overlay).Italic(true)
	valueStyle    = lipgloss.NewStyle().Foreground(green).Bold(true)
)

// gradient renders text with a mauve-to-teal color ramp, one step per rune.
func gradient(s string) string {
	stops := [][3]int{{203, 166, 247}, {137, 180, 250}, {148, 226, 213}}
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		if r == ' ' {
			b.WriteRune(r)
			continue
		}
		t := 0.0
		if len(runes) > 1 {
			t = float64(i) / float64(len(runes)-1)
		}
		seg := 0
		if t > 0.5 {
			seg = 1
		}
		local := t*2 - float64(seg)
		c := stops[seg]
		n := stops[seg+1]
		rgb := fmt.Sprintf("#%02X%02X%02X",
			c[0]+int(float64(n[0]-c[0])*local),
			c[1]+int(float64(n[1]-c[1])*local),
			c[2]+int(float64(n[2]-c[2])*local))
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(rgb)).Bold(true).Render(string(r)))
	}
	return b.String()
}

func chip(label, value string) string {
	if value == "" {
		value = "--"
	}
	return lipgloss.NewStyle().Background(surface).Padding(0, 1).
		Render(chipLabel.Render(label+" ") + chipValue.Render(value))
}

type App struct {
	Sys *system.System
	Svc *features.Service
}

func (a *App) banner() string {
	ctx := context.Background()
	title := gradient("Z E R O W R T") + "  " +
		lipgloss.NewStyle().Foreground(text).Bold(true).Render("设置向导")
	sub := subtitleStyle.Render("Terminal Setup Wizard · 让路由器设置变得简单 ♪")
	chips := lipgloss.JoinHorizontal(lipgloss.Top,
		chip("固件", a.Sys.FirmwareVersion()), " ",
		chip("LAN", a.Sys.LANIP(ctx)), " ",
		chip("WAN", a.Sys.WANProto(ctx)), " ",
		chip("向导", "v"+system.Version))
	foot := footerStyle.Render("MinimaxFlora · setup-wizard")
	body := lipgloss.JoinVertical(lipgloss.Left, title, sub, "", chips, "", foot)
	return cardStyle.Render(body) + "\n"
}

type menuModel struct {
	app    *App
	title  string
	items  []string
	cursor int
	choice int
	done   bool
}

func (m menuModel) Init() tea.Cmd { return nil }

func (m menuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			m.choice, m.done = 0, true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.items) {
				m.cursor++
			}
		case "enter":
			m.choice, m.done = m.cursor, true
			return m, tea.Quit
		default:
			if len(msg.String()) == 1 && msg.String()[0] >= '0' && msg.String()[0] <= '9' {
				n := int(msg.String()[0] - '0')
				if n <= len(m.items) {
					m.choice, m.done = n, true
					return m, tea.Quit
				}
			}
		}
	}
	return m, nil
}

func cleanLabel(s string) string {
	r := []rune(s)
	if len(r) > 2 && strings.ContainsRune("☆♡♪✿", r[0]) {
		return strings.TrimSpace(string(r[1:]))
	}
	return s
}

func (m menuModel) View() string {
	var b strings.Builder
	b.WriteString(m.app.banner())
	b.WriteString("\n  " + menuTitle.Render("◆ "+m.title) + "\n\n")
	render := func(idx int, label string) {
		num := fmt.Sprintf("%02d", idx)
		if m.cursor == idx {
			line := accentStyle.Render("┃ ") + selNumStyle.Render(num) +
				selectedStyle.Render("  "+label+"  ")
			b.WriteString("  " + line + "\n")
		} else {
			b.WriteString("    " + numStyle.Render(num) + "  " +
				itemStyle.Render(label) + "\n")
		}
	}
	for i, item := range m.items {
		render(i+1, cleanLabel(item))
	}
	render(0, "返回 / 退出")
	b.WriteString("\n  " + helpStyle.Render("↑↓ 选择 · Enter 确认 · 数字快捷键 · q 返回") + "\n")
	return b.String()
}

func (a *App) menu(title string, items ...string) int {
	m := menuModel{app: a, title: title, items: items, cursor: 1}
	final, err := tea.NewProgram(m).Run()
	if err != nil {
		return 0
	}
	return final.(menuModel).choice
}

type taskMsg struct {
	out string
	err error
}

type taskModel struct {
	spinner spinner.Model
	label   string
	run     func() (string, error)
	result  taskMsg
	done    bool
}

func (m taskModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, func() tea.Msg {
		out, err := m.run()
		return taskMsg{out: out, err: err}
	})
}

func (m taskModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case taskMsg:
		m.result, m.done = msg, true
		return m, tea.Quit
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m taskModel) View() string {
	if m.done {
		return ""
	}
	return "\n  " + m.spinner.View() + " " + lipgloss.NewStyle().Foreground(text).Render(m.label+"…") + "\n"
}

// Long operations run as Bubble Tea commands so the UI never blocks.
func (a *App) task(label string, run func() (string, error)) (string, error) {
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	sp.Style = lipgloss.NewStyle().Foreground(mauve)
	final, err := tea.NewProgram(taskModel{spinner: sp, label: label, run: run}).Run()
	if err != nil {
		return run()
	}
	result := final.(taskModel).result
	return result.out, result.err
}

func renderMarkdown(text string) string {
	r, err := glamour.NewTermRenderer(glamour.WithAutoStyle(), glamour.WithWordWrap(100))
	if err != nil {
		return text
	}
	out, err := r.Render(text)
	if err != nil {
		return text
	}
	return strings.TrimSpace(out)
}

func (a *App) show(title, text string) {
	fmt.Println(a.banner())
	fmt.Println("\n  " + menuTitle.Render("◆ "+cleanLabel(title)))
	fmt.Println(renderMarkdown(text))
	_ = huh.NewForm(huh.NewGroup(
		huh.NewConfirm().Title("按回车继续").Affirmative("继续").Negative("返回"),
	).WithTheme(huh.ThemeCatppuccin())).Run()
}

func (a *App) showErr(err error) {
	a.show("出错啦", "**"+err.Error()+"**")
}

func confirm(title string) bool {
	var ok bool
	_ = huh.NewForm(huh.NewGroup(
		huh.NewConfirm().Title(title).Affirmative("确认").Negative("取消").Value(&ok),
	).WithTheme(huh.ThemeCatppuccin())).Run()
	return ok
}

func input(title, placeholder string, password bool) string {
	var v string
	field := huh.NewInput().Title(title).Placeholder(placeholder).Value(&v)
	if password {
		field = field.EchoMode(huh.EchoModePassword)
	}
	_ = huh.NewForm(huh.NewGroup(field).WithTheme(huh.ThemeCatppuccin())).Run()
	return strings.TrimSpace(v)
}

func (a *App) Run() error {
	for {
		switch a.menu("主菜单", "☆ 基本设置", "♡ 网络设置", "♪ 插件市场", "✿ 脚本更新") {
		case 1:
			a.basicMenu()
		case 2:
			a.networkMenu()
		case 3:
			a.pluginMenu()
		case 4:
			a.selfUpdate()
		default:
			fmt.Println(a.banner())
			fmt.Println("  " + valueStyle.Render("♪ 再见啦，欢迎下次使用 ZeroWrt 设置向导"))
			return nil
		}
	}
}

func (a *App) basicMenu() {
	ctx := context.Background()
	for {
		switch a.menu("基本设置", "☆ 重置 Root 密码", "✿ 恢复出厂设置", "♪ 检测固件更新", "♡ 恢复插件源") {
		case 1:
			p1 := input("新密码", "", true)
			p2 := input("再次输入", "", true)
			if p1 != p2 {
				a.showErr(fmt.Errorf("两次输入不一致"))
				continue
			}
			out, err := a.task("更新密码", func() (string, error) { return a.Svc.ResetPassword(ctx, p1) })
			a.report("重置 Root 密码", out, err)
		case 2:
			if confirm("恢复出厂将清除全部配置并重启，确认？") &&
				confirm("再次确认：所有设置都会丢失") {
				out, err := a.Svc.FactoryReset(ctx)
				a.report("恢复出厂设置", out, err)
			}
		case 3:
			out, has, err := a.task2("检测固件更新", func() (string, bool, error) {
				return a.Svc.FirmwareCheck(ctx)
			})
			if err != nil {
				a.showErr(err)
			} else if has && confirm("发现新固件，立即下载并升级（保留配置）？") {
				out, err := a.task("下载并刷写固件", func() (string, error) {
					return a.Svc.FirmwareApply(ctx)
				})
				a.report("固件更新", out, err)
			} else {
				a.show("检测固件更新", out+"\n\n**当前已是最新固件 ♡**")
			}
		case 4:
			out, err := a.task("恢复插件源", func() (string, error) { return a.Svc.RestoreFeeds(ctx) })
			a.report("恢复插件源", out, err)
		default:
			return
		}
	}
}

func (a *App) task2(label string, run func() (string, bool, error)) (string, bool, error) {
	var flag bool
	out, err := a.task(label, func() (string, error) {
		o, f, e := run()
		flag = f
		return o, e
	})
	return out, flag, err
}

func (a *App) report(title, out string, err error) {
	if err != nil {
		a.showErr(err)
		return
	}
	a.show(title, out)
}

func (a *App) networkMenu() {
	ctx := context.Background()
	for {
		switch a.menu("网络设置",
			"☆ 网络向导（模式 / 网口 / 参数）", "♡ IPv6 开关", "♪ 连通性检测", "✿ 网络测速") {
		case 1:
			a.networkGuide()
		case 2:
			switch a.menu("IPv6", "开启 IPv6", "关闭 IPv6") {
			case 1:
				out, err := a.task("开启 IPv6", func() (string, error) { return a.Svc.ToggleIPv6(ctx, true) })
				a.report("IPv6 开关", out, err)
			case 2:
				out, err := a.task("关闭 IPv6", func() (string, error) { return a.Svc.ToggleIPv6(ctx, false) })
				a.report("IPv6 开关", out, err)
			}
		case 3:
			out, err := a.task("连通性检测", func() (string, error) { return a.Svc.Connectivity(ctx) })
			a.report("连通性检测", out, err)
		case 4:
			out, err := a.task("测速中", func() (string, error) { return a.Svc.Speedtest(ctx) })
			a.report("网络测速", out, err)
		default:
			return
		}
	}
}

// networkGuide follows the iStoreOS quickstart guide flow: mode first,
// then WAN/LAN port binding, parameters, summary confirmation, apply.
func (a *App) networkGuide() {
	ctx := context.Background()
	plan := features.NetworkPlan{LANIP: a.Sys.LANIP(ctx), Mask: "255.255.255.0", Masq: true}

	switch a.menu("网络向导 · 选择模式",
		"♪ 主路由 · DHCP 自动获取", "☆ 主路由 · PPPoE 宽带拨号", "♡ 旁路由模式") {
	case 1:
		plan.Mode = "dhcp"
	case 2:
		plan.Mode = "pppoe"
	case 3:
		plan.Mode = "bypass"
	default:
		return
	}

	ports := a.Sys.Ports()
	if len(ports) == 0 {
		a.showErr(fmt.Errorf("未检测到物理网口"))
		return
	}
	if plan.Mode == "bypass" {
		plan.WANPort = "none"
	} else {
		items := make([]string, len(ports))
		for i, p := range ports {
			items[i] = "WAN 口绑定 " + p + "（其余为 LAN）"
		}
		choice := a.menu("网络向导 · 网口绑定", items...)
		if choice == 0 {
			return
		}
		plan.WANPort = ports[choice-1]
	}

	plan.LANIP = input("LAN IP", plan.LANIP, false)
	if plan.LANIP == "" {
		plan.LANIP = a.Sys.LANIP(ctx)
	}
	if mask := input("子网掩码", plan.Mask, false); mask != "" {
		plan.Mask = mask
	}
	switch plan.Mode {
	case "pppoe":
		plan.PPPoE = input("宽带账号", "", false)
		plan.Secret = input("宽带密码", "", true)
	case "bypass":
		plan.Gateway = input("主路由 IP（网关）", "", false)
		plan.DNS = input("DNS（留空用网关）", plan.Gateway, false)
		plan.Masq = confirm("LAN 区域地址伪装 masq（推荐开启）？")
		plan.KeepDHCP = confirm("启用 LAN 口 DHCP 服务（恢复默认时用）？")
	default:
		plan.Gateway = input("网关（主路由模式留空）", "", false)
	}
	if err := a.Svc.ValidatePlan(plan); err != nil {
		a.showErr(err)
		return
	}

	summary := fmt.Sprintf("模式: **%s** · WAN 口: **%s**\n\nLAN: **%s** / %s · 网关: **%s**\n\n应用后连接将中断，120 秒未确认自动回滚。",
		plan.Mode, plan.WANPort, plan.LANIP, plan.Mask, plan.Gateway)
	a.show("网络向导 · 确认配置", summary)
	if !confirm("应用网络配置？") {
		return
	}
	out, err := a.task("应用网络配置", func() (string, error) { return a.Svc.ApplyNetwork(ctx, plan) })
	if err != nil {
		a.showErr(err)
		return
	}
	a.show("网络向导", out)
	if confirm("连接正常，保留新配置？") {
		out, err := a.Svc.KeepNetwork()
		a.report("网络向导", out, err)
	}
}

func (a *App) pluginMenu() {
	ctx := context.Background()
	for {
		switch a.menu("插件市场", "☆ OpenBox", "♡ AdGuardHome", "✿ 高级卸载") {
		case 1:
			if confirm("下载并安装 OpenBox？") {
				out, err := a.task("安装 OpenBox", func() (string, error) { return a.Svc.InstallOpenBox(ctx) })
				a.report("OpenBox", out, err)
			}
		case 2:
			if confirm("从插件源安装 luci-app-adguardhome？") {
				out, err := a.task("安装 AdGuardHome", func() (string, error) {
					return a.Svc.InstallAdGuard(ctx)
				})
				a.report("AdGuardHome", out, err)
			}
		case 3:
			if confirm("下载高级卸载安装包并运行？") {
				out, err := a.Svc.InstallUninstall(ctx)
				a.report("高级卸载", out, err)
			}
		default:
			return
		}
	}
}

func (a *App) selfUpdate() {
	ctx := context.Background()
	out, err := a.task("检查脚本更新", func() (string, error) { return a.Svc.SelfUpdate(ctx) })
	a.report("脚本更新", out, err)
}
