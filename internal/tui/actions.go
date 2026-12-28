// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/MinimaxFlora/setup-wizard/internal/domain"
	"github.com/MinimaxFlora/setup-wizard/internal/features"
	"github.com/MinimaxFlora/setup-wizard/internal/icons"
	"github.com/MinimaxFlora/setup-wizard/internal/mirror"
	"github.com/MinimaxFlora/setup-wizard/internal/theme"
)

func (a *App) basicMenu() *menu {
	ic := a.ic
	return &menu{title: "基本设置", items: []item{
		{icon: ic.Account, label: "重置 Root 密码", action: (*App).resetPasswordAction},
		{icon: ic.Trash, label: "恢复出厂设置", desc: "清除全部配置并重启", action: (*App).factoryResetAction},
		{icon: ic.Refresh, label: "检测固件更新", action: (*App).firmwareAction},
		{icon: ic.Download, label: "恢复插件源", desc: "重建 apk 插件源并更新索引", action: func(a *App) tea.Cmd {
			return a.startTask("恢复插件源", func(ctx context.Context) (string, error) {
				return a.svc.RestoreFeeds(ctx)
			}, reportTask("恢复插件源"))
		}},
	}}
}

func (a *App) resetPasswordAction() tea.Cmd {
	return a.openForm(&formModel{
		title:  "重置 Root 密码",
		fields: []field{{label: "新密码", password: true}, {label: "再次输入", password: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] == "" {
				return nil, fmt.Errorf("密码不能为空")
			}
			if v[0] != v[1] {
				return nil, fmt.Errorf("两次输入不一致")
			}
			return a.startTask("更新密码", func(ctx context.Context) (string, error) {
				return a.svc.ResetPassword(ctx, v[0])
			}, reportTask("重置 Root 密码")), nil
		},
	})
}

func (a *App) factoryResetAction() tea.Cmd {
	return a.openForm(&formModel{
		title:  "恢复出厂设置",
		fields: []field{{label: "清除全部配置并重启，确认？", confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				return nil, nil
			}
			return a.openForm(&formModel{
				title:  "再次确认",
				fields: []field{{label: "所有设置都会丢失，LAN 回到 10.0.0.1", confirm: true}},
				submit: func(a *App, v []string) (tea.Cmd, error) {
					if v[0] != "yes" {
						return nil, nil
					}
					return a.startTask("恢复出厂", func(ctx context.Context) (string, error) {
						return a.svc.FactoryReset(ctx)
					}, reportTask("恢复出厂设置")), nil
				},
			}), nil
		},
	})
}

func (a *App) firmwareAction() tea.Cmd {
	return a.startTask("检测固件更新", func(ctx context.Context) (string, error) {
		out, has, err := a.svc.FirmwareCheck(ctx)
		if err != nil {
			return out, err
		}
		if has {
			return out + "\n\n发现新固件。", nil
		}
		return out + "\n\n当前已是最新固件。", nil
	}, func(a *App, out string, err error) tea.Cmd {
		if err != nil || !strings.Contains(out, "发现新固件") {
			return reportTask("检测固件更新")(a, out, err)
		}
		return a.openForm(&formModel{
			title:  "固件更新",
			fields: []field{{label: "立即下载并升级（保留配置）？", confirm: true}},
			submit: func(a *App, v []string) (tea.Cmd, error) {
				if v[0] != "yes" {
					return nil, nil
				}
				return a.startTask("下载并刷写固件", func(ctx context.Context) (string, error) {
					return a.svc.FirmwareApply(ctx)
				}, reportTask("固件更新")), nil
			},
		})
	})
}

func (a *App) networkMenu() *menu {
	ic := a.ic
	return &menu{title: "网络设置", items: []item{
		{icon: ic.Globe, label: "网络向导", desc: "模式 / 网口绑定 / 参数", action: (*App).networkGuideAction},
		{icon: ic.Link, label: "IPv6 开关", submenu: (*App).ipv6Menu},
		{icon: ic.OK, label: "连通性检测", action: func(a *App) tea.Cmd {
			return a.startTask("连通性检测", func(ctx context.Context) (string, error) {
				return a.svc.Connectivity(ctx)
			}, reportTask("连通性检测"))
		}},
		{icon: ic.Speed, label: "网络测速", action: func(a *App) tea.Cmd {
			return a.startTask("测速中", func(ctx context.Context) (string, error) {
				return a.svc.Speedtest(ctx)
			}, reportTask("网络测速"))
		}},
		{icon: ic.Enabled, label: "确认保留新网络配置", desc: "取消 120 秒自动回滚", action: func(a *App) tea.Cmd {
			out, err := a.svc.KeepNetwork()
			return reportTask("保留配置")(a, out, err)
		}},
	}}
}

func (a *App) ipv6Menu() *menu {
	return &menu{title: "IPv6", items: []item{
		{icon: a.ic.Enabled, label: "开启 IPv6", action: func(a *App) tea.Cmd {
			return a.startTask("开启 IPv6", func(ctx context.Context) (string, error) {
				return a.svc.ToggleIPv6(ctx, true)
			}, reportTask("IPv6 开关"))
		}},
		{icon: a.ic.Disabled, label: "关闭 IPv6", action: func(a *App) tea.Cmd {
			return a.startTask("关闭 IPv6", func(ctx context.Context) (string, error) {
				return a.svc.ToggleIPv6(ctx, false)
			}, reportTask("IPv6 开关"))
		}},
	}}
}

// networkGuideAction walks mode -> port binding -> parameters -> summary.
func (a *App) networkGuideAction() tea.Cmd {
	a.guide = &guideState{plan: domain.NetworkPlan{
		LANIP:  a.status.LANIP,
		Prefix: a.sys.LANPrefix(context.Background()),
		Masq:   true,
	}}
	items := []item{}
	for _, mode := range []domain.Mode{domain.ModeDHCP, domain.ModePPPoE, domain.ModeBypass} {
		m := mode
		items = append(items, item{icon: a.ic.Globe, label: m.Label(), action: func(a *App) tea.Cmd {
			a.guide.plan.Mode = m
			if m == domain.ModeBypass {
				a.guide.plan.WANPort = "none"
				return a.guideParams()
			}
			return a.guidePorts()
		}})
	}
	a.stack = append(a.stack, &menu{title: "网络向导 · 选择模式", items: items})
	return nil
}

func (a *App) guidePorts() tea.Cmd {
	ports := a.sys.Ports()
	if len(ports) == 0 {
		a.report = &reportModel{title: "网络向导", body: "未检测到物理网口", isErr: true}
		return nil
	}
	items := []item{}
	for _, p := range ports {
		port := p
		desc := "其余网口为 LAN"
		if port == a.status.WANPort {
			desc = "当前 WAN 口，其余为 LAN"
		}
		items = append(items, item{icon: a.ic.Link, label: "WAN 口绑定 " + port, desc: desc,
			action: func(a *App) tea.Cmd {
				a.guide.plan.WANPort = port
				return a.guideParams()
			}})
	}
	a.stack = append(a.stack, &menu{title: "网络向导 · 网口绑定", items: items})
	return nil
}

func (a *App) guideParams() tea.Cmd {
	p := a.guide.plan
	fields := []field{
		{label: "LAN IP", value: p.LANIP},
		{label: "子网掩码", value: domain.PrefixToMask(p.Prefix)},
	}
	switch p.Mode {
	case domain.ModePPPoE:
		fields = append(fields,
			field{label: "宽带账号"},
			field{label: "宽带密码", password: true})
	case domain.ModeBypass:
		fields = append(fields,
			field{label: "主路由 IP（网关）"},
			field{label: "DNS（空格分隔，留空用网关）"},
			field{label: "LAN 区域地址伪装 masq（推荐）", confirm: true, yes: true},
			field{label: "本机提供 DHCP（须关主路由 DHCP）", confirm: true})
	}
	return a.openForm(&formModel{
		title:  "网络向导 · " + p.Mode.Label(),
		fields: fields,
		submit: func(a *App, v []string) (tea.Cmd, error) {
			plan := a.guide.plan
			plan.LANIP = v[0]
			prefix, err := domain.MaskToPrefix(v[1])
			if err != nil {
				return nil, err
			}
			plan.Prefix = prefix
			switch plan.Mode {
			case domain.ModePPPoE:
				plan.PPPoE, plan.Secret = v[2], v[3]
			case domain.ModeBypass:
				plan.Gateway = v[2]
				plan.DNS = domain.ParseDNS(v[3])
				plan.Masq = v[4] == "yes"
				plan.KeepDHCP = v[5] == "yes"
			}
			if err := plan.Validate(); err != nil {
				return nil, err
			}
			if err := plan.ValidatePorts(a.sys.Ports()); err != nil {
				return nil, err
			}
			a.guide.plan = plan
			return a.guideConfirm(), nil
		},
	})
}

func (a *App) guideConfirm() tea.Cmd {
	p := a.guide.plan
	summary := fmt.Sprintf("模式 %s · WAN 口 %s · LAN %s/%d", p.Mode.Label(), p.WANPort, p.LANIP, p.Prefix)
	if p.Mode == domain.ModeBypass {
		summary += fmt.Sprintf("\n主路由 %s · masq %v · 本机 DHCP %v\n客户端网关/DNS 需指向旁路由 %s（或由主路由 DHCP 下发）",
			p.Gateway, p.Masq, p.KeepDHCP, p.LANIP)
	}
	return a.openForm(&formModel{
		title:  "网络向导 · 确认配置",
		fields: []field{{label: summary + "\n应用后连接将中断，120 秒未确认自动回滚。应用？", confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				a.guide = nil
				return nil, nil
			}
			plan := a.guide.plan
			a.guide = nil
			// Pop the guide menus back to 网络设置.
			for len(a.stack) > 2 {
				a.stack = a.stack[:len(a.stack)-1]
			}
			return a.startTask("应用网络配置", func(ctx context.Context) (string, error) {
				return a.svc.ApplyNetwork(ctx, plan)
			}, func(a *App, out string, err error) tea.Cmd {
				if err != nil {
					return reportTask("网络向导")(a, out, err)
				}
				return a.openForm(&formModel{
					title:  "网络向导",
					fields: []field{{label: out + "\n连接正常，保留新配置？", confirm: true, yes: true}},
					submit: func(a *App, v []string) (tea.Cmd, error) {
						if v[0] != "yes" {
							a.toast = "未确认，120 秒后自动回滚"
							return nil, nil
						}
						out, err := a.svc.KeepNetwork()
						return reportTask("网络向导")(a, out, err), nil
					},
				})
			}), nil
		},
	})
}

func (a *App) pluginMenu() *menu {
	items := []item{}
	for _, p := range features.Plugins {
		plugin := p
		items = append(items, item{icon: a.ic.Tool, label: plugin.Name, desc: plugin.Desc,
			action: func(a *App) tea.Cmd { return a.pluginAction(plugin) }})
	}
	return &menu{title: "插件市场（加速源: " + a.Mirror().Name + "）", items: items}
}

func (a *App) pluginAction(p features.Plugin) tea.Cmd {
	return a.openForm(&formModel{
		title:  p.Name,
		fields: []field{{label: "下载并安装 " + p.Name + "（校验 sha256 后运行）？", confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				return nil, nil
			}
			src := a.Mirror()
			var installer string
			var cleanup func()
			return a.startTask("下载 "+p.Name, func(ctx context.Context) (string, error) {
				var err error
				installer, cleanup, err = a.svc.PreparePlugin(ctx, p, src)
				return "", err
			}, func(a *App, out string, err error) tea.Cmd {
				if err != nil {
					return reportTask(p.Name)(a, out, err)
				}
				return a.execInstaller(p.Name, installer, cleanup)
			}), nil
		},
	})
}

func (a *App) mirrorMenu() *menu {
	items := []item{}
	for _, s := range mirror.Sources {
		src := s
		label := src.Name
		if src.ID == a.status.MirrorID || (a.status.MirrorID == "" && src.ID == "direct") {
			label += "（当前）"
		}
		items = append(items, item{icon: a.ic.Download, label: label, action: func(a *App) tea.Cmd {
			return a.startTask("保存加速源", func(ctx context.Context) (string, error) {
				if err := a.sys.SetMirrorID(ctx, src.ID); err != nil {
					return "", err
				}
				return "加速源已切换为 " + src.Name + "\n插件下载与脚本更新将走该源，sha256 校验不变。", nil
			}, reportTask("加速源选择"))
		}})
	}
	return &menu{title: "加速源选择", items: items}
}

func (a *App) selfUpdateAction() tea.Cmd {
	src := a.Mirror()
	return a.startTask("检查脚本更新", func(ctx context.Context) (string, error) {
		return a.svc.SelfUpdate(ctx, src)
	}, reportTask("脚本更新"))
}

func (a *App) appearanceMenu() *menu {
	items := []item{}
	for _, s := range theme.Skins() {
		skin := s
		label := skin.Name
		if skin.ID == a.skin.ID {
			label += "（当前）"
		}
		items = append(items, item{icon: a.ic.Service, label: "皮肤 " + label, desc: skin.Note,
			action: func(a *App) tea.Cmd {
				a.skin = skin
				a.toast = "皮肤已切换为 " + skin.Name
				return nil
			}})
	}
	items = append(items,
		item{icon: a.ic.Host, label: "深色 / 浅色切换", action: func(a *App) tea.Cmd {
			a.dark = !a.dark
			a.auto = false
			return nil
		}},
		item{icon: a.ic.Bullet, label: "图标 Symbols / ASCII 切换", action: func(a *App) tea.Cmd {
			if a.ic.ID == "ascii" {
				a.ic = icons.Symbols()
			} else {
				a.ic = icons.ASCII()
			}
			return nil
		}},
	)
	return &menu{title: "外观", items: items}
}
