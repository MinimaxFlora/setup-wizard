// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/MinimaxFlora/setup-wizard/internal/theme"
	"github.com/MinimaxFlora/setup-wizard/internal/ui"
)

// field is one form input: text, password, confirm or select.
type field struct {
	label    string
	value    string
	password bool
	confirm  bool
	yes      bool
	options  []string
	optIndex int
}

// formModel is a hosted screen, not a separate program: submit returns
// an error to keep the form open with the message inline.
type formModel struct {
	title  string
	fields []field
	index  int
	err    string
	submit func(a *App, values []string) (tea.Cmd, error)
}

func (a *App) openForm(f *formModel) tea.Cmd {
	a.form = f
	return nil
}

func (f *formModel) values() []string {
	out := make([]string, len(f.fields))
	for i, fld := range f.fields {
		switch {
		case fld.confirm:
			if fld.yes {
				out[i] = "yes"
			} else {
				out[i] = "no"
			}
		case len(fld.options) > 0:
			out[i] = fld.options[fld.optIndex]
		default:
			out[i] = strings.TrimSpace(fld.value)
		}
	}
	return out
}

func (a *App) handleFormKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	f := a.form
	key := msg.String()
	fld := &f.fields[f.index]
	switch key {
	case "esc":
		a.form = nil
		a.guide = nil
		return a, nil
	case "tab", "down":
		if len(fld.options) > 0 && key == "down" {
			if fld.optIndex < len(fld.options)-1 {
				fld.optIndex++
			}
			return a, nil
		}
		if f.index < len(f.fields)-1 {
			f.index++
		}
		return a, nil
	case "shift+tab", "up":
		if len(fld.options) > 0 && key == "up" {
			if fld.optIndex > 0 {
				fld.optIndex--
			}
			return a, nil
		}
		if f.index > 0 {
			f.index--
		}
		return a, nil
	case "left", "right":
		if fld.confirm {
			fld.yes = !fld.yes
		}
		return a, nil
	case "enter":
		if f.index < len(f.fields)-1 {
			f.index++
			return a, nil
		}
		cmd, err := f.submit(a, f.values())
		if err != nil {
			f.err = err.Error()
			return a, nil
		}
		// A submit may chain into the next form (guide params ->
		// summary confirm); only close when it did not replace us.
		if a.form == f {
			a.form = nil
		}
		return a, cmd
	case "backspace":
		if r := []rune(fld.value); len(r) > 0 {
			fld.value = string(r[:len(r)-1])
		}
		return a, nil
	}
	if fld.confirm {
		if key == "y" || key == "Y" {
			fld.yes = true
		} else if key == "n" || key == "N" {
			fld.yes = false
		}
		return a, nil
	}
	if len(fld.options) == 0 && msg.Text != "" {
		fld.value += msg.Text
	}
	return a, nil
}

func (a *App) formCard(w int) []string {
	st := a.style()
	f := a.form
	inner := ui.InnerWidth(st, w)
	var body []string
	for i, fld := range f.fields {
		cursor := "  "
		if i == f.index {
			cursor = a.ic.Arrow + " "
		}
		var shown string
		switch {
		case fld.confirm:
			yes, no := "[ ] "+a.t("form.yes"), "[ ] "+a.t("form.no")
			if fld.yes {
				yes = "[x] " + a.t("form.yes")
			} else {
				no = "[x] " + a.t("form.no")
			}
			shown = yes + "  " + no
		case len(fld.options) > 0:
			shown = "< " + fld.options[fld.optIndex] + " >"
		case fld.password:
			shown = strings.Repeat("*", len([]rune(fld.value)))
		default:
			shown = fld.value
		}
		if i == f.index && !fld.confirm && len(fld.options) == 0 {
			shown += "▌"
		}
		row := cursor + st.Label(fld.label) + "  " + st.Value(shown)
		body = append(body, theme.Pad(theme.Truncate(row, inner), inner))
	}
	if f.err != "" {
		body = append(body, st.Colored(st.Err, a.ic.Err+" "+f.err))
	}
	return ui.Card(st, f.title, "", body, w)
}
