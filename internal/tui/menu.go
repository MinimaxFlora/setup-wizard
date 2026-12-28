// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import tea "charm.land/bubbletea/v2"

// item is one menu row: either a submenu or an action.
type item struct {
	icon    string
	label   string
	desc    string
	submenu func(a *App) *menu
	action  func(a *App) tea.Cmd
}

// menu is one level of the navigation stack.
type menu struct {
	title string
	items []item
	index int
}

func (a *App) rootMenu() *menu {
	ic := a.ic
	return &menu{title: "主菜单", items: []item{
		{icon: ic.System, label: "基本设置", desc: "密码 / 出厂 / 固件 / 插件源", submenu: (*App).basicMenu},
		{icon: ic.Globe, label: "网络设置", desc: "模式 / 网口绑定 / IPv6 / 测速", submenu: (*App).networkMenu},
		{icon: ic.Tool, label: "插件市场", desc: "AdGuardHome / OpenClash / Nikki / PassWall", submenu: (*App).pluginMenu},
		{icon: ic.Download, label: "加速源选择", desc: "GitHub 下载加速（国内推荐）", submenu: (*App).mirrorMenu},
		{icon: ic.Refresh, label: "脚本更新", desc: "更新设置向导本身", action: (*App).selfUpdateAction},
		{icon: ic.Service, label: "外观", desc: "皮肤 / 明暗 / 图标", submenu: (*App).appearanceMenu},
	}}
}
