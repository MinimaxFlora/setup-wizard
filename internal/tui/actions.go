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
	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"github.com/MinimaxFlora/setup-wizard/internal/icons"
	"github.com/MinimaxFlora/setup-wizard/internal/mirror"
	"github.com/MinimaxFlora/setup-wizard/internal/theme"
)

// t translates a message key in the active interface language.
func (a *App) t(key string, args ...any) string { return a.tr.T(key, args...) }

// basicMenu holds system-level settings in the order users look for
// them, mirroring LuCI's System menu: language first (so a user who
// cannot read the current language can fix that before anything else),
// then download acceleration and self-update, account and firmware,
// feed repair and diagnostics, and factory reset last as the
// destructive item. Nothing here duplicates a root-menu entry.
func (a *App) basicMenu() *menu {
	return &menu{title: a.t("menu.basic"), items: []item{
		{icon: "Globe", label: a.t("basic.language") + " · " + a.languageName(), desc: a.t("basic.language.desc"), submenu: (*App).languageMenu},
		{icon: "Download", label: a.t("menu.mirror"), desc: a.t("basic.mirror.desc"), submenu: (*App).mirrorMenu},
		{icon: "Refresh", label: a.t("menu.self_update"), desc: a.t("basic.self_update.desc"), action: (*App).selfUpdateAction},
		{icon: "Account", label: a.t("basic.reset_password"), action: (*App).resetPasswordAction},
		{icon: "Refresh", label: a.t("basic.firmware"), action: (*App).firmwareAction},
		{icon: "Download", label: a.t("basic.feeds"), desc: a.t("basic.feeds.desc"), action: func(a *App) tea.Cmd {
			return a.startTask(a.t("basic.feeds"), func(ctx context.Context) (string, error) {
				return a.svc.RestoreFeeds(ctx)
			}, reportTask(a.t("basic.feeds")))
		}},
		{icon: "Info", label: a.t("basic.diagnostics"), desc: a.t("basic.diagnostics.desc"), action: func(a *App) tea.Cmd {
			return a.startTask(a.t("basic.diagnostics.gen"), func(ctx context.Context) (string, error) {
				return a.svc.Diagnostics(ctx)
			}, reportTask(a.t("basic.diagnostics")))
		}},
		{icon: "Trash", label: a.t("basic.factory"), desc: a.t("basic.factory.desc"), action: (*App).factoryResetAction},
	}}
}

// languageName is the active language's native name.
func (a *App) languageName() string {
	for _, l := range i18n.Languages {
		if l.Code == a.tr.Code() {
			return l.Native
		}
	}
	return a.tr.Code()
}

// languageMenu lists every LuCI language by its native name. Choosing one
// switches the whole interface live and persists the choice; the first
// entry clears the choice and follows LuCI's language again.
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

// switchLanguage applies a language choice ("" = follow LuCI), persists
// it, and rebuilds the menu stack so every visible string re-renders in
// the new language immediately.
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

// rebuildStack reconstructs the navigation stack after a language switch,
// landing back on the language picker inside basic settings.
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
	return a.startTask(a.t("basic.firmware"), func(ctx context.Context) (string, error) {
		out, has, err := a.svc.FirmwareCheck(ctx)
		if err != nil {
			return out, err
		}
		if has {
			return out + "\n\n" + a.t("firmware.new_found"), nil
		}
		return out + "\n\n" + a.t("firmware.latest"), nil
	}, func(a *App, out string, err error) tea.Cmd {
		if err != nil || !strings.Contains(out, a.t("firmware.new_found")) {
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

// networkMenu order follows how users actually set up a router: bind the
// physical ports first, then run the mode guide on that binding, then
// the toggles and checks, with restore-default last as the recovery road.
func (a *App) networkMenu() *menu {
	return &menu{title: a.t("menu.network"), items: []item{
		{icon: "Link", label: a.t("net.port_binding"), desc: a.t("net.port_binding.desc"), action: (*App).portBindingAction},
		{icon: "Globe", label: a.t("net.guide"), desc: a.t("net.guide.desc"), action: (*App).networkGuideAction},
		{icon: "Link", label: a.t("net.ipv6"), submenu: (*App).ipv6Menu},
		{icon: "OK", label: a.t("net.connectivity"), action: func(a *App) tea.Cmd {
			return a.startTask(a.t("net.connectivity"), func(ctx context.Context) (string, error) {
				return a.svc.Connectivity(ctx)
			}, reportTask(a.t("net.connectivity")))
		}},
		{icon: "Speed", label: a.t("net.speedtest"), action: (*App).speedtestAction},
		{icon: "Trash", label: a.t("net.restore_default"),
			desc: "LAN 10.0.0.1/24 · WAN DHCP", action: (*App).restoreDefaultAction},
	}}
}

// applyAndReport runs a network change and reports the result. The
// change is validated before the first write and applies immediately;
// there is no post-apply confirmation or rollback timer.
func (a *App) applyAndReport(title string, apply func(ctx context.Context) (string, error)) tea.Cmd {
	return a.startTask(title, apply, func(a *App, out string, err error) tea.Cmd {
		return tea.Batch(reportTask(title)(a, out, err), a.collectStatus())
	})
}

// bindingState is the port-binding screen's working assignment: the one
// WAN port ("" = all LAN) over the physical port list. It is edited by
// toggling ports in place, iKuai-style, and only written on save.
type bindingState struct {
	ports []portRow
	wan   string            // staged WAN port, "" = all LAN
	orig  map[string]string // role per port in the live config
}

type portRow struct {
	name string
	link string // up | down | unknown
	mbps int
}

// portBindingAction opens the standalone LAN/WAN assignment screen: every
// physical port is a row showing its role and link state, Enter toggles
// that port between LAN and WAN, and the last row saves. It is kept
// separate from the network guide on purpose: binding is about which
// cable is which, the guide is about how the WAN side connects.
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
		label := fmt.Sprintf("%s  [%s]", r.name, a.t("port.role_"+role))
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

// togglePort flips one port between LAN and WAN in the working
// assignment. There is at most one WAN: promoting a port demotes the
// previous WAN to LAN, and demoting the WAN makes every port LAN
// (side-router wiring). A single port can never become WAN, so at
// least one LAN always remains.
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
	// Validation before anything is written: at least one LAN, at
	// most one WAN (all-LAN is allowed for side-router wiring), and
	// a single port can only be LAN. The toggle model makes most
	// violations unreachable, but the check stays explicit so the
	// rule is enforced at save time, not just by construction.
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

// networkGuideAction walks mode -> parameters -> summary, following
// iStoreOS quickstart's guide flow. Port binding is not part of it: the
// guide runs on the already-bound WAN port and says so, because mixing
// cable assignment into the dial-up form is what confused users.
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
				// Status collection is async; probe directly so a
				// fast user is not told no WAN is bound.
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
			// Pop the guide menus back to network settings.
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
		items = append(items, item{icon: "Tool", label: plugin.DisplayName(a.tr), desc: a.t(plugin.Desc),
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
			// The whole install (download, checksum, .run/apk
			// output) streams into the task card's log viewport;
			// the panel never suspends to the raw terminal.
			return a.startStreamTask(a.t("plugin.downloading", name),
				func(ctx context.Context, log func(string)) (string, error) {
					return a.svc.InstallPlugin(ctx, p, src, log)
				},
				func(a *App, out string, err error) tea.Cmd {
					body := out
					isErr := false
					if err != nil {
						body = a.tr.Format(err)
						isErr = true
					}
					if len(a.lastLog) > 0 {
						body += "\n\n" + strings.Join(a.lastLog, "\n")
					}
					a.report = &reportModel{title: name, body: body, isErr: isErr}
					return nil
				}), nil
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

// appearanceMenu holds skin and icon choices only. Dark/light lives
// solely on the d key advertised in the footer hints; duplicating it
// here as a menu row was removed at the maintainer's request.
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

// bypassSuggestion pre-fills the side-router form from the detected
// upstream, like quickstart's auto-fill: the current default gateway is
// the main router, and the suggested LAN address is .2 in its subnet
// when this box currently sits on the gateway address itself.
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

// speedtestAction checks for the Netspeed Test plugin first: without
// it the user gets an in-frame explanation (including the small-memory
// caveat and where to get it), never a bare error. With it, the test
// streams into the task log viewport like plugin installs.
func (a *App) speedtestAction() tea.Cmd {
	if !a.svc.SpeedtestInstalled(context.Background()) {
		a.report = &reportModel{title: a.t("net.speedtest"), body: a.t("speed.not_installed")}
		return nil
	}
	return a.startStreamTask(a.t("net.speedtest.doing"),
		func(ctx context.Context, log func(string)) (string, error) {
			return a.svc.Speedtest(ctx, log)
		}, reportTask(a.t("net.speedtest")))
}
