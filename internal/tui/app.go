// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
// Package tui is the single Bubble Tea panel; rendering reads an async status snapshot from memory.
package tui

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/MinimaxFlora/zerotools/internal/domain"
	"github.com/MinimaxFlora/zerotools/internal/features"
	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"github.com/MinimaxFlora/zerotools/internal/icons"
	"github.com/MinimaxFlora/zerotools/internal/mirror"
	"github.com/MinimaxFlora/zerotools/internal/system"
	"github.com/MinimaxFlora/zerotools/internal/theme"
)

type statusMsg system.Status

type cpuMsg struct {
	pct float64
	ok  bool
}

type toastMsg string

// Options carries the appearance choices from flags and environment.
type Options struct {
	SkinID string
	Theme  string // dark | light | "" (follow terminal)
	Icons  string // symbols | ascii | ""
	Lang   string // LuCI language code | "" (saved choice, then LuCI)
}

// App is the single Bubble Tea model.
type App struct {
	sys  *system.System
	svc  *features.Service
	tr   *i18n.Bundle
	skin theme.Skin
	dark bool
	auto bool
	ic   icons.Set

	stack   []*menu
	width   int
	height  int
	sized   bool
	status  system.Status
	ready   bool
	cpu     float64
	cpuOK   bool
	sampler *system.CPUSampler

	form    *formModel
	task    *taskModel
	report  *reportModel
	toast   string
	guide   *guideState
	binding *bindingState
	lastLog []string
}

type guideState struct {
	plan domain.NetworkPlan
}

// New builds the App, resolving flags and environment over saved choices.
func New(sys *system.System, svc *features.Service, opts Options) *App {
	saved := sys.LoadSettings(context.Background())
	skin := theme.DefaultSkin()
	if id := firstNonEmpty(opts.SkinID, os.Getenv("SETUP_WIZARD_SKIN"), saved.Skin); id != "" {
		if sk, ok := theme.SkinByID(id); ok {
			skin = sk
		}
	}
	dark, auto := true, true
	switch strings.ToLower(firstNonEmpty(opts.Theme, os.Getenv("SETUP_WIZARD_THEME"), saved.Theme)) {
	case "light":
		dark, auto = false, false
	case "dark":
		dark, auto = true, false
	}
	ic := icons.Detect()
	switch strings.ToLower(firstNonEmpty(opts.Icons, os.Getenv("SETUP_WIZARD_ICONS"), saved.Icons)) {
	case "ascii", "plain", "none", "off":
		ic = icons.ASCII()
	case "symbols":
		ic = icons.Symbols()
	}
	// Language priority: flag, saved choice, LuCI, POSIX locale, default; the bundle is shared so all layers agree.
	lang := i18n.Detect(firstNonEmpty(opts.Lang, saved.Language),
		sys.UCIGet(context.Background(), "luci.main.lang"), localeEnv())
	tr := i18n.New(lang)
	sys.Tr, svc.Tr = tr, tr
	// NO_COLOR must not downgrade glyphs: ttyd sets it while rendering Unicode fine.
	a := &App{sys: sys, svc: svc, tr: tr, skin: skin, dark: dark, auto: auto, ic: ic, sampler: sys.NewCPUSampler()}
	a.stack = []*menu{a.rootMenu()}
	return a
}

// A save failure is only a toast; it must not block the live switch.
func (a *App) persistAppearance() tea.Cmd {
	themeName := "dark"
	if !a.dark {
		themeName = "light"
	}
	kv := map[string]string{"skin": a.skin.ID, "theme": themeName, "icons": a.ic.ID}
	sys := a.sys
	return func() tea.Msg {
		if err := sys.SaveSettings(context.Background(), kv); err != nil {
			return toastMsg(a.tr.Format(err))
		}
		return toastMsg("")
	}
}

// Bound only to the footer d key; no duplicate menu entry.
func (a *App) toggleDark() tea.Cmd {
	a.dark = !a.dark
	a.auto = false
	if a.dark {
		a.toast = a.t("appearance.dark_switched")
	} else {
		a.toast = a.t("appearance.light_switched")
	}
	return a.persistAppearance()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func (a *App) style() theme.Style { return a.skin.Style(a.dark) }

// Mirror returns the currently selected acceleration source.
func (a *App) Mirror() mirror.Source { return mirror.ByID(a.status.MirrorID) }

// Init returns commands so startup never blocks on probing.
func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{a.collectStatus(), a.cpuTick()}
	if a.auto {
		cmds = append(cmds, func() tea.Msg { return tea.RequestBackgroundColor() })
	}
	return tea.Batch(cmds...)
}

// cpuTick refreshes CPU usage every second from /proc/stat deltas.
func (a *App) cpuTick() tea.Cmd {
	sampler := a.sampler
	return tea.Tick(time.Second, func(time.Time) tea.Msg {
		pct, ok := sampler.Sample()
		return cpuMsg{pct: pct, ok: ok}
	})
}

func (a *App) collectStatus() tea.Cmd {
	sys := a.sys
	return func() tea.Msg {
		return statusMsg(sys.CollectStatus(context.Background()))
	}
}

// Run starts the full-screen program.
func (a *App) Run() error {
	_, err := tea.NewProgram(a).Run()
	return err
}

// Snapshot renders one frame headlessly for --render and layout tests.
func (a *App) Snapshot(width, height int) string {
	a.width, a.height, a.sized = width, height, true
	if !a.ready {
		a.status = a.sys.CollectStatus(context.Background())
		a.ready = true
	}
	return a.frame()
}

func (a *App) frameWidth() int {
	w := a.width
	if w > 100 {
		w = 100
	}
	if w < 40 {
		w = 40
	}
	return w
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		if a.auto {
			a.dark = msg.IsDark()
		}
		return a, nil
	case tea.WindowSizeMsg:
		a.width, a.height, a.sized = msg.Width, msg.Height, true
		return a, nil
	case statusMsg:
		a.status = system.Status(msg)
		a.ready = true
		return a, nil
	case cpuMsg:
		if msg.ok {
			a.cpu, a.cpuOK = msg.pct, true
		}
		return a, a.cpuTick()
	case toastMsg:
		if msg != "" {
			a.toast = string(msg)
		}
		return a, nil
	case spinner.TickMsg:
		if a.task != nil && !a.task.done {
			var cmd tea.Cmd
			a.task.spin, cmd = a.task.spin.Update(msg)
			return a, cmd
		}
		return a, nil
	case taskDoneMsg:
		return a.finishTask(msg)
	case taskLogMsg:
		if a.task != nil {
			if rest, found := strings.CutPrefix(string(msg), features.ProgressPrefix); found {
				if f := strings.Fields(rest); len(f) == 2 {
					done, _ := strconv.ParseInt(f[0], 10, 64)
					total, _ := strconv.ParseInt(f[1], 10, 64)
					a.task.setProgress(done, total)
				}
				return a, listenLog(a.task.logCh)
			}
			a.task.lines = append(a.task.lines, string(msg))
			if len(a.task.lines) > 2000 {
				a.task.lines = a.task.lines[len(a.task.lines)-2000:]
			}
			return a, listenLog(a.task.logCh)
		}
		return a, nil
	case tea.KeyPressMsg:
		return a.handleKey(msg)
	}
	return a, nil
}

func (a *App) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		if a.task != nil && !a.task.done {
			a.task.cancel()
			return a, nil
		}
		return a, tea.Quit
	}
	switch {
	case a.form != nil:
		return a.handleFormKey(msg)
	case a.task != nil:
		switch key {
		case "esc":
			if !a.task.done {
				a.task.lines = append(a.task.lines, a.t("task.cancelling"))
				a.task.cancel()
			}
		case "up", "k":
			if a.task.scroll < len(a.task.lines) {
				a.task.scroll++
			}
		case "down", "j":
			if a.task.scroll > 0 {
				a.task.scroll--
			}
		}
		return a, nil
	case a.report != nil:
		switch key {
		case "esc", "enter", "q":
			a.report = nil
		case "up", "k":
			if a.report.scroll > 0 {
				a.report.scroll--
			}
		case "down", "j":
			a.report.scroll++
		}
		return a, nil
	}

	m := a.stack[len(a.stack)-1]
	if m.binding && (key == "left" || key == "right" || key == "space") {
		if m.index < len(a.binding.ports) {
			a.togglePort(a.binding.ports[m.index].name)
		}
		return a, nil
	}
	switch key {
	case "d":
		return a, a.toggleDark()
	case "q":
		return a, tea.Quit
	case "esc":
		if len(a.stack) > 1 {
			a.stack = a.stack[:len(a.stack)-1]
		}
	case "up", "k":
		if m.index > 0 {
			m.index--
		}
	case "down", "j":
		if m.index < len(m.items)-1 {
			m.index++
		}
	case "enter":
		return a, a.activate(m.items[m.index])
	default:
		if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			if n := int(key[0] - '1'); n < len(m.items) {
				m.index = n
				return a, a.activate(m.items[n])
			}
		}
	}
	return a, nil
}

func (a *App) activate(it item) tea.Cmd {
	a.toast = ""
	if it.submenu != nil {
		a.stack = append(a.stack, it.submenu(a))
		return nil
	}
	if it.action != nil {
		return it.action(a)
	}
	return nil
}

func (a *App) View() tea.View {
	if !a.sized {
		return tea.NewView("")
	}
	v := tea.NewView(a.frame())
	v.AltScreen = true
	return v
}

func localeEnv() string {
	return firstNonEmpty(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
}
