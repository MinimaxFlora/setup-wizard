// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
// Package theme provides skins, palettes, and rendering helpers for the panel.
package theme

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Palette is one resolved color set for card-based screens.
type Palette struct {
	Primary color.Color
	Accent  color.Color
	OK      color.Color
	Warn    color.Color
	Err     color.Color
	Text    color.Color
	Muted   color.Color
	Border  color.Color
	SelBg   color.Color
	SelFg   color.Color

	TextFaint    color.Color
	BorderStrong color.Color
	Surface      color.Color
	SurfaceAlt   color.Color
	GradA        color.Color
	GradB        color.Color
	// BarFg is text ink on a filled Primary bar (HeaderBar titles).
	BarFg  color.Color
	IsDark bool
}

// Dark is the default skin's dark palette.
func Dark() Palette { return DefaultSkin().Dark }

// Light is the default skin's light palette, darkened to stay readable on white.
func Light() Palette { return DefaultSkin().Light }

// Bold renders s bold in a caller-picked colour, for headings coloured by role.
func (p Palette) Bold(c color.Color, s string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(c).Render(s)
}

// Colored renders s in a caller-picked colour without Bold's weight change.
func (p Palette) Colored(c color.Color, s string) string {
	return lipgloss.NewStyle().Foreground(c).Render(s)
}

// Dim renders secondary text; Faint is the step below it.
func (p Palette) Dim(s string) string {
	return lipgloss.NewStyle().Foreground(p.Muted).Render(s)
}

// Label renders a field name in accent, marking the question rather than the answer.
func (p Palette) Label(s string) string {
	return lipgloss.NewStyle().Foreground(p.Accent).Bold(true).Render(s)
}

// Value renders the reading that belongs to a Label.
func (p Palette) Value(s string) string {
	return lipgloss.NewStyle().Foreground(p.Text).Render(s)
}

// SelectedRow uses a deep fill so text survives truecolor downgrade (e.g. LuCI ttyd).
func (p Palette) SelectedRow(s string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(p.SelFg).Background(p.SelBg).Render(s)
}

// State renders warn, else ok, else failure so unknown states never read as success.
func (p Palette) State(s string, ok bool, warn bool) string {
	switch {
	case warn:
		return lipgloss.NewStyle().Bold(true).Foreground(p.Warn).Render(s)
	case ok:
		return lipgloss.NewStyle().Bold(true).Foreground(p.OK).Render(s)
	default:
		return lipgloss.NewStyle().Bold(true).Foreground(p.Err).Render(s)
	}
}

// Truncate clips s to w display cells, ANSI-aware so styled text clips cleanly.
func Truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// Pad right-pads s to w display cells, counting cells (not runes or ANSI) for width.
func Pad(s string, w int) string {
	if w <= 0 {
		return s
	}
	pad := w - lipgloss.Width(s)
	if pad <= 0 {
		return s
	}
	return s + strings.Repeat(" ", pad)
}

// Box draws a framed card, raising sub-minimum widths instead of drawing them wrong.
func Box(title, content string, width int, border color.Color, titleColor color.Color) string {
	if width < 8 {
		width = 8
	}
	title = Truncate(title, width-6)
	tw := lipgloss.Width(title)
	fill := width - 5 - tw
	if fill < 0 {
		fill = 0
	}
	top := lipgloss.NewStyle().Foreground(border).Render("╭─ ") +
		lipgloss.NewStyle().Bold(true).Foreground(titleColor).Render(title) +
		lipgloss.NewStyle().Foreground(border).Render(" "+strings.Repeat("─", fill)+"╮")

	inner := width - 4
	lines := strings.Split(content, "\n")
	var body strings.Builder
	for _, ln := range lines {
		body.WriteString(lipgloss.NewStyle().Foreground(border).Render("│ "))
		body.WriteString(Pad(Truncate(ln, inner), inner))
		body.WriteString(lipgloss.NewStyle().Foreground(border).Render(" │"))
		body.WriteString("\n")
	}
	bottom := lipgloss.NewStyle().Foreground(border).Render("╰" + strings.Repeat("─", width-2) + "╯")
	return top + "\n" + body.String() + bottom
}

// Center centers s in width, measuring styled text so ANSI does not skew padding.
func Center(s string, width int) string {
	if width <= 0 {
		return s
	}
	pad := width - lipgloss.Width(s)
	if pad <= 0 {
		return s
	}
	return strings.Repeat(" ", pad/2) + s
}

// TopRule draws the opening border of a panel.
func TopRule(width int, c color.Color) string {
	if width < 2 {
		return ""
	}
	return lipgloss.NewStyle().Foreground(c).Render("╭" + strings.Repeat("─", width-2) + "╮")
}

// BottomRule draws the closing border of a panel.
func BottomRule(width int, c color.Color) string {
	if width < 2 {
		return ""
	}
	return lipgloss.NewStyle().Foreground(c).Render("╰" + strings.Repeat("─", width-2) + "╯")
}

// FrameLine wraps a body row in side borders, padded so the right border aligns.
func FrameLine(s string, width int, c color.Color) string {
	inner := width - 4
	if inner < 0 {
		inner = 0
	}
	return lipgloss.NewStyle().Foreground(c).Render("│ ") + Pad(Truncate(s, inner), inner) + lipgloss.NewStyle().Foreground(c).Render(" │")
}
