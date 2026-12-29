// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import tea "charm.land/bubbletea/v2"

// icon is an icons.Set field name, resolved at render so live icon switching works.
type item struct {
	icon    string
	label   string
	desc    string
	submenu func(a *App) *menu
	action  func(a *App) tea.Cmd
}

type menu struct {
	title   string
	items   []item
	index   int
	binding bool // port-binding page: left/right/space toggle roles
}

// Order follows the setup journey; mirror and self-update live in basic settings, not duplicated here.
func (a *App) rootMenu() *menu {
	return &menu{title: a.t("menu.root"), items: []item{
		{icon: "Globe", label: a.t("menu.network"), desc: a.t("root.network.desc"), submenu: (*App).networkMenu},
		{icon: "Tool", label: a.t("menu.plugins"), desc: "AdGuardHome / Advanced uninstall / iStore / QuickStart", submenu: (*App).pluginMenu},
		{icon: "System", label: a.t("menu.basic"), desc: a.t("root.basic.desc"), submenu: (*App).basicMenu},
		{icon: "Service", label: a.t("menu.appearance"), desc: a.t("root.appearance.desc"), submenu: (*App).appearanceMenu},
	}}
}
