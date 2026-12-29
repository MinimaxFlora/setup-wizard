// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/MinimaxFlora/zerotools/internal/domain"
	"github.com/MinimaxFlora/zerotools/internal/features"
	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/icons"
	"github.com/MinimaxFlora/zerotools/internal/mirror"
	"github.com/MinimaxFlora/zerotools/internal/theme"
)

func (a *App) t(key string, args ...any) string { return a.tr.T(key, args...) }

// Language first so users who cannot read the current UI can fix it; factory reset stays last as the destructive item.
func (a *App) basicMenu() *menu {
	return &menu{title: a.t("menu.basic"), items: []item{
		{icon: "Globe", label: a.t("basic.language") + " · " + a.languageName(), desc: a.t("basic.language.desc"), submenu: (*App).languageMenu},
		{icon: "Download", label: a.t("menu.mirror"), desc: a.t("basic.mirror.desc"), submenu: (*App).mirrorMenu},
		{icon: "Refresh", label: a.t("menu.self_update"), desc: a.t("basic.self_update.desc"), action: (*App).selfUpdateAction},
		{icon: "Account", label: a.t("basic.reset_password"), action: (*App).resetPasswordAction},
		{icon: "Refresh", label: a.t("basic.firmware"), action: (*App).firmwareAction},
		{icon: "Download", label: a.t("basic.feeds"), desc: a.t("basic.feeds.desc"), submenu: (*App).feedsMenu},
		{icon: "Info", label: a.t("basic.diagnostics"), desc: a.t("basic.diagnostics.desc"), action: func(a *App) tea.Cmd {
			return a.startTask(a.t("basic.diagnostics.gen"), func(ctx context.Context) (string, error) {
				return a.svc.Diagnostics(ctx)
			}, reportTask(a.t("basic.diagnostics")))
		}},
		{icon: "Info", label: a.t("basic.logs"), desc: a.t("basic.logs.desc"), action: func(a *App) tea.Cmd {
			return a.startStreamTask(a.t("basic.logs"), func(ctx context.Context, log func(string)) (string, error) {
				return a.svc.CaptureLogs(ctx, log)
			}, reportTask(a.t("basic.logs")))
		}},
		{icon: "Service", label: a.t("basic.ttyd"), desc: a.t("basic.ttyd.desc"), submenu: (*App).ttydMenu},
		{icon: "OK", label: a.t("basic.cert"), desc: a.t("basic.cert.desc"), action: (*App).certAction},
		{icon: "Trash", label: a.t("basic.factory"), desc: a.t("basic.factory.desc"), action: (*App).factoryResetAction},
	}}
}

func (a *App) languageName() string {
	for _, l := range i18n.Languages {
		if l.Code == a.tr.Code() {
			return l.Native
		}
	}
	return a.tr.Code()
}

func (a *App) languageMenu() *menu {
	items := []item{
		{icon: "Refresh", label: a.t("language.auto_luci"), action: func(a *App) tea.Cmd {
			return a.switchLanguage("")
		}},
	}
	for _, lang := range i18n.Languages {
		l := lang
		label := l.Native + " (" + l.Code + ")"
		if l.Code == a.tr.Code() {
			label = "✓ " + label
		}
		items = append(items, item{icon: "Globe", label: label, action: func(a *App) tea.Cmd {
			return a.switchLanguage(l.Code)
		}})
	}
	return &menu{title: a.t("language.title"), items: items}
}

// "" means follow LuCI; the stack is rebuilt so all strings re-render at once.
func (a *App) switchLanguage(code string) tea.Cmd {
	effective := code
	if effective == "" {
		effective = i18n.Detect("", a.sys.UCIGet(context.Background(), "luci.main.lang"), localeEnv())
	}
	a.tr.Set(effective)
	a.rebuildStack()
	sys := a.sys
	name := effective
	for _, l := range i18n.Languages {
		if l.Code == effective {
			name = l.Native
		}
	}
	a.toast = a.t("language.switched", name)
	return func() tea.Msg {
		if err := sys.SaveSettings(context.Background(), map[string]string{"language": code}); err != nil {
			return toastMsg(a.tr.Format(err))
		}
		return toastMsg("")
	}
}

func (a *App) rebuildStack() {
	a.stack = []*menu{a.rootMenu(), a.basicMenu(), a.languageMenu()}
	a.stack[0].index = 2 // basic settings
	a.stack[1].index = 0 // language
	for i, lang := range i18n.Languages {
		if lang.Code == a.tr.Code() {
			a.stack[2].index = i + 1
		}
	}
}

func (a *App) resetPasswordAction() tea.Cmd {
	return a.openForm(&formModel{
		title:  a.t("basic.reset_password"),
		fields: []field{{label: a.t("password.new"), password: true}, {label: a.t("password.again"), password: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] == "" {
				return nil, fmt.Errorf("%s", a.t("password.empty"))
			}
			if v[0] != v[1] {
				return nil, fmt.Errorf("%s", a.t("password.mismatch"))
			}
			return a.startTask(a.t("password.updating"), func(ctx context.Context) (string, error) {
				return a.svc.ResetPassword(ctx, v[0])
			}, reportTask(a.t("basic.reset_password"))), nil
		},
	})
}

func (a *App) factoryResetAction() tea.Cmd {
	return a.openForm(&formModel{
		title:  a.t("basic.factory"),
		fields: []field{{label: a.t("factory.confirm1"), confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				return nil, nil
			}
			return a.openForm(&formModel{
				title:  a.t("factory.confirm_again"),
				fields: []field{{label: a.t("factory.confirm2"), confirm: true}},
				submit: func(a *App, v []string) (tea.Cmd, error) {
					if v[0] != "yes" {
						return nil, nil
					}
					return a.startTask(a.t("factory.doing"), func(ctx context.Context) (string, error) {
						return a.svc.FactoryReset(ctx)
					}, reportTask(a.t("basic.factory"))), nil
				},
			}), nil
		},
	})
}

func (a *App) firmwareAction() tea.Cmd {
	hasUpdate := false
	return a.startTask(a.t("basic.firmware"), func(ctx context.Context) (string, error) {
		out, has, err := a.svc.FirmwareCheck(ctx)
		if err != nil {
			return out, err
		}
		hasUpdate = has
		if has {
			return out + "\n\n" + a.t("firmware.new_found"), nil
		}
		return out + "\n\n" + a.t("firmware.latest"), nil
	}, func(a *App, out string, err error) tea.Cmd {
		if err != nil || !hasUpdate {
			return reportTask(a.t("basic.firmware"))(a, out, err)
		}
		return a.openForm(&formModel{
			title:  a.t("firmware.update"),
			fields: []field{{label: a.t("firmware.apply_confirm"), confirm: true}},
			submit: func(a *App, v []string) (tea.Cmd, error) {
				if v[0] != "yes" {
					return nil, nil
				}
				return a.startTask(a.t("firmware.applying"), func(ctx context.Context) (string, error) {
					return a.svc.FirmwareApply(ctx)
				}, reportTask(a.t("firmware.update"))), nil
			},
		})
	})
}

// Binding before the guide, which runs on the bound WAN port; restore-default last as the recovery path.
func (a *App) networkMenu() *menu {
	return &menu{title: a.t("menu.network"), items: []item{
		{icon: "Link", label: a.t("net.port_binding"), desc: a.t("net.port_binding.desc"), action: (*App).portBindingAction},
		{icon: "Globe", label: a.t("net.guide"), desc: a.t("net.guide.desc"), action: (*App).networkGuideAction},
		{icon: "Link", label: a.t("net.ipv6"), submenu: (*App).ipv6Menu},
		{icon: "OK", label: a.t("net.diagnostics"), desc: a.t("net.diagnostics.desc"), action: func(a *App) tea.Cmd {
			return a.startStreamTask(a.t("net.diagnostics"), func(ctx context.Context, log func(string)) (string, error) {
				return a.svc.NetworkDiagnostics(ctx, log)
			}, reportTask(a.t("net.diagnostics")))
		}},
		{icon: "Trash", label: a.t("net.restore_default"),
			desc: "LAN 10.0.0.1/24 · WAN DHCP", action: (*App).restoreDefaultAction},
	}}
}

// Applies immediately after validation; deliberately no rollback timer or keep-confirmation.
func (a *App) applyAndReport(title string, apply func(ctx context.Context) (string, error)) tea.Cmd {
	return a.startTask(title, apply, func(a *App, out string, err error) tea.Cmd {
		return tea.Batch(reportTask(title)(a, out, err), a.collectStatus())
	})
}

// Staged assignment only (wan "" = all LAN); nothing is written until save.
type bindingState struct {
	ports []portRow
	wan   string
	orig  map[string]string // role per port in the live config
}

type portRow struct {
	name string
	link string // up | down | unknown
	mbps int
}

// Kept separate from the guide: binding is which cable is which, the guide is how WAN connects.
func (a *App) portBindingAction() tea.Cmd {
	infos := a.sys.PortInfos(context.Background())
	if len(infos) == 0 {
		a.report = &reportModel{title: a.t("net.port_binding"), body: a.t("net.no_ports"), isErr: true}
		return nil
	}
	a.binding = &bindingState{orig: map[string]string{}}
	for _, info := range infos {
		a.binding.ports = append(a.binding.ports, portRow{name: info.Name, link: info.Link, mbps: info.Mbps})
		a.binding.orig[info.Name] = info.Role
		if info.Role == "wan" {
			a.binding.wan = info.Name
		}
	}
	a.stack = append(a.stack, a.bindingMenu())
	return nil
}

func (a *App) bindingMenu() *menu {
	b := a.binding
	items := []item{}
	for _, row := range b.ports {
		r := row
		role := "lan"
		if r.name == b.wan {
			role = "wan"
		}
		lanBox, wanBox := "[x]", "[ ]"
		if role == "wan" {
			lanBox, wanBox = "[ ]", "[x]"
		}
		label := fmt.Sprintf("%s  %s %s  %s %s", r.name, lanBox, a.t("port.role_lan"), wanBox, a.t("port.role_wan"))
		if b.orig[r.name] != role {
			label += " *"
		}
		desc := a.t("port.link_" + r.link)
		if r.mbps > 0 {
			desc += fmt.Sprintf(" %d Mb/s", r.mbps)
		}
		if len(b.ports) < 2 {
			desc += " · " + a.t("port.single_lan_only")
		} else {
			desc += " · " + a.t("port.toggle_hint")
		}
		items = append(items, item{
			icon:  "Link",
			label: label,
			desc:  desc,
			action: func(a *App) tea.Cmd {
				a.togglePort(r.name)
				return nil
			},
		})
	}
	summary := a.t("port.summary_all_lan")
	if b.wan != "" {
		summary = a.t("port.summary_wan", b.wan)
	}
	if a.bindingChanged() {
		summary += " · " + a.t("port.changed")
	}
	items = append(items,
		item{icon: "OK", label: a.t("port.save"), desc: summary,
			action: func(a *App) tea.Cmd { return a.confirmPortBinding() }},
		item{icon: "Trash", label: a.t("port.cancel"),
			action: func(a *App) tea.Cmd {
				a.binding = nil
				a.stack = a.stack[:len(a.stack)-1]
				return nil
			}},
	)
	return &menu{title: a.t("net.port_binding"), items: items, binding: true}
}

func (a *App) bindingChanged() bool {
	for _, row := range a.binding.ports {
		role := "lan"
		if row.name == a.binding.wan {
			role = "wan"
		}
		if a.binding.orig[row.name] != role {
			return true
		}
	}
	return false
}

// At most one WAN, and a lone port stays LAN so a LAN always remains.
func (a *App) togglePort(name string) {
	b := a.binding
	switch {
	case b.wan == name:
		b.wan = ""
	case len(b.ports) < 2:
		a.toast = a.t("port.single_lan_only")
		return
	default:
		b.wan = name
	}
	top := a.stack[len(a.stack)-1]
	index := top.index
	*a.stack[len(a.stack)-1] = *a.bindingMenu()
	a.stack[len(a.stack)-1].index = index
}

func (a *App) confirmPortBinding() tea.Cmd {
	b := a.binding
	// Re-checked at save time even though toggling makes violations unreachable.
	lan := len(b.ports)
	if b.wan != "" {
		lan--
	}
	switch {
	case lan < 1:
		a.toast = a.t("port.invalid_no_lan")
		return nil
	case len(b.ports) < 2 && b.wan != "":
		a.toast = a.t("port.single_lan_only")
		return nil
	}
	var lines []string
	for _, row := range b.ports {
		role := "lan"
		if row.name == b.wan {
			role = "wan"
		}
		if b.orig[row.name] != role {
			lines = append(lines, fmt.Sprintf("%s: %s → %s", row.name,
				a.t("port.role_"+b.orig[row.name]), a.t("port.role_"+role)))
		}
	}
	if len(lines) == 0 {
		lines = append(lines, a.t("port.no_change"))
	}
	summary := strings.Join(lines, "\n") + "\n" + a.t("port.reconnect", a.status.LANIP)
	wan := b.wan
	return a.openForm(&formModel{
		title:  a.t("port.confirm_title"),
		fields: []field{{label: a.t("port.confirm_body", summary), confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				return nil, nil
			}
			target := wan
			if target == "" {
				target = "none"
			}
			a.binding = nil
			for len(a.stack) > 2 {
				a.stack = a.stack[:len(a.stack)-1]
			}
			return a.applyAndReport(a.t("net.port_binding"), func(ctx context.Context) (string, error) {
				return a.svc.ApplyPortBinding(ctx, target)
			}), nil
		},
	})
}

func (a *App) restoreDefaultAction() tea.Cmd {
	return a.openForm(&formModel{
		title:  a.t("net.restore_default"),
		fields: []field{{label: a.t("restore.confirm_body"), confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				return nil, nil
			}
			return a.applyAndReport(a.t("net.restore_default"), func(ctx context.Context) (string, error) {
				return a.svc.RestoreDefaultNetwork(ctx)
			}), nil
		},
	})
}

func (a *App) ipv6Menu() *menu {
	return &menu{title: "IPv6", items: []item{
		{icon: "Enabled", label: a.t("ipv6.enable"), action: func(a *App) tea.Cmd {
			return a.startTask(a.t("ipv6.enable"), func(ctx context.Context) (string, error) {
				return a.svc.ToggleIPv6(ctx, true)
			}, reportTask(a.t("net.ipv6")))
		}},
		{icon: "Disabled", label: a.t("ipv6.disable"), action: func(a *App) tea.Cmd {
			return a.startTask(a.t("ipv6.disable"), func(ctx context.Context) (string, error) {
				return a.svc.ToggleIPv6(ctx, false)
			}, reportTask(a.t("net.ipv6")))
		}},
	}}
}

// Binding is excluded on purpose: mixing cable assignment into the dial-up form confused users.
func (a *App) networkGuideAction() tea.Cmd {
	a.guide = &guideState{plan: domain.NetworkPlan{
		LANIP:  a.status.LANIP,
		Prefix: a.sys.LANPrefix(context.Background()),
		Masq:   true,
	}}
	items := []item{}
	for _, mode := range []domain.Mode{domain.ModeDHCP, domain.ModePPPoE, domain.ModeBypass} {
		m := mode
		items = append(items, item{icon: "Globe", label: a.t(m.LabelKey()), action: func(a *App) tea.Cmd {
			a.guide.plan.Mode = m
			if m == domain.ModeBypass {
				a.guide.plan.WANPort = "none"
				return a.guideParams()
			}
			wan := a.status.WANPort
			if wan == "" {
				// Status is async; probe directly so a fast user is not told no WAN is bound.
				wan = a.sys.UCIGet(context.Background(), "network.wan.device")
			}
			if wan == "" || wan == "none" {
				a.report = &reportModel{title: a.t("net.guide"), body: a.t("guide.no_wan_bound"), isErr: true}
				return nil
			}
			a.guide.plan.WANPort = wan
			return a.guideParams()
		}})
	}
	a.stack = append(a.stack, &menu{title: a.t("guide.mode_title"), items: items})
	return nil
}

func (a *App) guideParams() tea.Cmd {
	p := a.guide.plan
	fields := []field{
		{label: "LAN IP", value: p.LANIP},
		{label: a.t("guide.netmask"), value: domain.PrefixToMask(p.Prefix)},
	}
	switch p.Mode {
	case domain.ModePPPoE:
		fields = append(fields,
			field{label: a.t("guide.pppoe_user")},
			field{label: a.t("guide.pppoe_pass"), password: true})
	case domain.ModeBypass:
		gateway, lanIP := a.bypassSuggestion()
		fields[0].value = lanIP
		fields = append(fields,
			field{label: a.t("guide.gateway"), value: gateway},
			field{label: a.t("guide.dns"), value: gateway},
			field{label: a.t("guide.masq"), confirm: true, yes: true},
			field{label: a.t("guide.keep_dhcp"), confirm: true})
	}
	return a.openForm(&formModel{
		title:  a.t("guide.params_title", a.t(p.Mode.LabelKey())),
		fields: fields,
		submit: func(a *App, v []string) (tea.Cmd, error) {
			plan := a.guide.plan
			plan.LANIP = v[0]
			prefix, err := domain.MaskToPrefix(v[1])
			if err != nil {
				return nil, fmt.Errorf("%s", a.tr.Format(err))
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
				return nil, fmt.Errorf("%s", a.tr.Format(err))
			}
			if err := plan.ValidatePorts(a.sys.Ports()); err != nil {
				return nil, fmt.Errorf("%s", a.tr.Format(err))
			}
			a.guide.plan = plan
			return a.guideConfirm(), nil
		},
	})
}

func (a *App) guideConfirm() tea.Cmd {
	p := a.guide.plan
	summary := a.t("guide.summary", a.t(p.Mode.LabelKey()), p.WANPort, p.LANIP, p.Prefix)
	if p.Mode == domain.ModeBypass {
		summary += a.t("guide.summary_bypass", p.Gateway, p.Masq, p.KeepDHCP, p.LANIP)
	}
	return a.openForm(&formModel{
		title:  a.t("guide.confirm_title"),
		fields: []field{{label: a.t("guide.confirm_body", summary), confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				a.guide = nil
				return nil, nil
			}
			plan := a.guide.plan
			a.guide = nil
			for len(a.stack) > 2 {
				a.stack = a.stack[:len(a.stack)-1]
			}
			return a.applyAndReport(a.t("net.guide"), func(ctx context.Context) (string, error) {
				return a.svc.ApplyNetwork(ctx, plan)
			}), nil
		},
	})
}

func (a *App) pluginMenu() *menu {
	items := []item{}
	for _, p := range features.Plugins {
		plugin := p
		desc := a.t(plugin.Desc)
		if !plugin.Supported(a.status.Arch) {
			// Shown but not installable, so users learn which architectures it supports.
			desc += " (" + a.t("plugin.arch_only", plugin.DisplayName(a.tr), plugin.ArchList(), a.status.Arch) + ")"
			items = append(items, item{icon: "Tool", label: plugin.DisplayName(a.tr), desc: desc,
				action: func(a *App) tea.Cmd {
					a.report = &reportModel{title: plugin.DisplayName(a.tr),
						body: a.t("plugin.arch_only", plugin.DisplayName(a.tr), plugin.ArchList(), a.status.Arch), isErr: true}
					return nil
				}})
			continue
		}
		items = append(items, item{icon: "Tool", label: plugin.DisplayName(a.tr), desc: desc,
			action: func(a *App) tea.Cmd { return a.pluginAction(plugin) }})
	}
	return &menu{title: a.t("menu.plugins"), items: items}
}

func (a *App) pluginAction(p features.Plugin) tea.Cmd {
	name := p.DisplayName(a.tr)
	return a.openForm(&formModel{
		title:  name,
		fields: []field{{label: a.t("plugin.confirm", name), confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				return nil, nil
			}
			src := a.Mirror()
			// Install output streams in-frame; the panel never suspends to the raw terminal.
			return a.startStreamTaskMode(a.t("plugin.downloading", name),
				func(ctx context.Context, log func(string)) (string, error) {
					return a.svc.InstallPlugin(ctx, p, src, log)
				},
				func(a *App, out string, err error) tea.Cmd {
					body := out
					isErr := false
					if err != nil {
						body = a.tr.Format(err)
						isErr = true
						if lines := errorLines(a.lastLog); len(lines) > 0 {
							body += "\n\n" + strings.Join(lines, "\n")
						}
					} else {
						// Keep only notes the user must see, not the install log.
						for _, line := range a.lastLog {
							if line == a.t("plugin.uninstall.menu_moved") ||
								line == a.t("plugin.adguard.chmod_note") {
								body += "\n" + line
							}
						}
					}
					a.report = &reportModel{title: name, body: body, isErr: isErr}
					return nil
				}, true), nil
		},
	})
}

func (a *App) mirrorMenu() *menu {
	items := []item{}
	for _, s := range mirror.Sources {
		src := s
		label := src.DisplayName(a.tr)
		if src.ID == a.status.MirrorID || (a.status.MirrorID == "" && src.ID == "direct") {
			label += " " + a.t("common.current")
		}
		items = append(items, item{icon: "Download", label: label, action: func(a *App) tea.Cmd {
			return a.startTask(a.t("mirror.saving"), func(ctx context.Context) (string, error) {
				if err := a.sys.SetMirrorID(ctx, src.ID); err != nil {
					return "", err
				}
				return a.t("mirror.switched", src.DisplayName(a.tr)), nil
			}, reportTask(a.t("menu.mirror")))
		}})
	}
	return &menu{title: a.t("menu.mirror"), items: items}
}

func (a *App) selfUpdateAction() tea.Cmd {
	src := a.Mirror()
	return a.startTask(a.t("update.checking"), func(ctx context.Context) (string, error) {
		return a.svc.SelfUpdate(ctx, src)
	}, reportTask(a.t("menu.self_update")))
}

// Dark/light lives only on the footer d key; no duplicate menu row here.
func (a *App) appearanceMenu() *menu {
	items := []item{}
	for _, s := range theme.Skins() {
		skin := s
		label := skin.Name
		if skin.ID == a.skin.ID {
			label += " " + a.t("common.current")
		}
		items = append(items, item{icon: "Service", label: a.t("appearance.skin", label), desc: a.t(skin.Note),
			action: func(a *App) tea.Cmd {
				a.skin = skin
				a.toast = a.t("appearance.skin_switched", skin.Name)
				return a.persistAppearance()
			}})
	}
	items = append(items,
		item{icon: "Bullet", label: a.t("appearance.icons"), action: func(a *App) tea.Cmd {
			if a.ic.ID == "ascii" {
				a.ic = icons.Symbols()
			} else {
				a.ic = icons.ASCII()
			}
			return a.persistAppearance()
		}},
	)
	return &menu{title: a.t("menu.appearance"), items: items}
}

// The gateway is the main router; if this box sits on it, suggest .2 to avoid the clash.
func (a *App) bypassSuggestion() (gateway, lanIP string) {
	gateway = a.sys.DefaultGateway()
	lanIP = a.guide.plan.LANIP
	if gateway == "" {
		gateway = a.status.LANIP
	}
	if gateway != "" && lanIP == gateway {
		if i := strings.LastIndex(gateway, "."); i > 0 {
			lanIP = gateway[:i+1] + "2"
		}
	}
	return gateway, lanIP
}

func (a *App) feedsMenu() *menu {
	current := a.svc.CurrentFeedMirror()
	items := []item{}
	for _, m := range features.FeedMirrors {
		mirror := m
		label := a.t("feeds.mirror." + mirror.ID)
		if mirror.ID == current {
			label += " " + a.t("common.current")
		}
		items = append(items, item{icon: "Download", label: label, desc: mirror.Host, action: func(a *App) tea.Cmd {
			return a.startTask(a.t("feeds.switching"), func(ctx context.Context) (string, error) {
				return a.svc.SwitchFeedMirror(ctx, mirror.ID)
			}, reportTask(a.t("basic.feeds")))
		}})
	}
	items = append(items, item{icon: "Refresh", label: a.t("feeds.restore_plugin"), desc: a.t("basic.feeds.desc"), action: func(a *App) tea.Cmd {
		return a.startTask(a.t("feeds.restore_plugin"), func(ctx context.Context) (string, error) {
			return a.svc.RestoreFeeds(ctx)
		}, reportTask(a.t("basic.feeds")))
	}})
	return &menu{title: a.t("basic.feeds"), items: items}
}

func (a *App) ttydMenu() *menu {
	port, iface, enabled := a.svc.TTYDStatus(context.Background())
	state := a.t("ttyd.state_off")
	if enabled {
		state = a.t("ttyd.state_on")
	}
	return &menu{title: a.t("basic.ttyd"), items: []item{
		{icon: "Info", label: a.t("ttyd.status", state, port, iface)},
		{icon: "Enabled", label: a.t("ttyd.enable"), action: func(a *App) tea.Cmd {
			return a.ttydForm(true)
		}},
		{icon: "Disabled", label: a.t("ttyd.disable"), action: func(a *App) tea.Cmd {
			p, _, _ := a.svc.TTYDStatus(context.Background())
			return a.startTask(a.t("basic.ttyd"), func(ctx context.Context) (string, error) {
				return a.svc.SetTTYD(ctx, p, false)
			}, reportTask(a.t("basic.ttyd")))
		}},
	}}
}

func (a *App) ttydForm(enable bool) tea.Cmd {
	port, _, _ := a.svc.TTYDStatus(context.Background())
	return a.openForm(&formModel{
		title:  a.t("basic.ttyd"),
		fields: []field{{label: a.t("ttyd.port"), value: port}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			return a.startTask(a.t("basic.ttyd"), func(ctx context.Context) (string, error) {
				return a.svc.SetTTYD(ctx, v[0], enable)
			}, reportTask(a.t("basic.ttyd"))), nil
		},
	})
}

func (a *App) certAction() tea.Cmd {
	return a.openForm(&formModel{
		title:  a.t("basic.cert"),
		fields: []field{{label: a.t("cert.confirm"), confirm: true}},
		submit: func(a *App, v []string) (tea.Cmd, error) {
			if v[0] != "yes" {
				return nil, nil
			}
			return a.startTask(a.t("basic.cert"), func(ctx context.Context) (string, error) {
				return a.svc.ImportCertZip(ctx)
			}, reportTask(a.t("basic.cert"))), nil
		},
	})
}
