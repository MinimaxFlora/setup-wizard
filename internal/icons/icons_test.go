// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package icons

import (
	"os"
	"testing"

	"charm.land/lipgloss/v2"
)

// palettes names every palette the panel can draw with, so a new one cannot be
// added without also being checked here.
func palettes() map[string]Set {
	return map[string]Set{
		"symbols": Symbols(),
		"ascii":   ASCII(),
	}
}

// TestEveryGlyphIsOneColumn is the invariant the whole layout rests on: icons are
// drawn inside fixed-width rows, so a glyph that renders two cells wide would
// shift everything after it.
func TestEveryGlyphIsOneColumn(t *testing.T) {
	for name, set := range palettes() {
		for field, glyph := range map[string]string{
			"Host": set.Host, "Service": set.Service, "Running": set.Running,
			"Stopped": set.Stopped, "Enabled": set.Enabled, "Disabled": set.Disabled,
			"Bullet": set.Bullet, "Arrow": set.Arrow, "OK": set.OK, "Warn": set.Warn,
			"Err": set.Err, "Info": set.Info, "Core": set.Core, "Rocket": set.Rocket,
			"Globe": set.Globe, "Account": set.Account, "Subscribe": set.Subscribe,
			"Link": set.Link, "QR": set.QR, "Tool": set.Tool, "Refresh": set.Refresh,
			"Speed": set.Speed,
			"Trash": set.Trash, "Download": set.Download,
		} {
			if glyph == "" {
				t.Errorf("%s.%s is empty", name, field)
				continue
			}
			if got := lipgloss.Width(glyph); got != 1 {
				t.Errorf("%s.%s = %q is %d cells wide, want 1", name, field, glyph, got)
			}
		}
	}
}

// TestPalettesHaveDistinctIDs keeps Detect readable: the id is what a diagnostics
// screen prints, and two palettes answering to the same name would make that
// output a lie.
func TestPalettesHaveDistinctIDs(t *testing.T) {
	seen := map[string]bool{}
	for _, set := range palettes() {
		if seen[set.ID] {
			t.Fatalf("duplicate palette id %q", set.ID)
		}
		seen[set.ID] = true
	}
}

func TestDetectSelectsPalette(t *testing.T) {
	// Pin a capable terminal so CI's dumb/C-locale env cannot flip the default.
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LANG", "zh_CN.UTF-8")
	cases := map[string]string{
		"":          "symbols",
		"1":         "symbols",
		"on":        "symbols",
		"symbols":   "symbols",
		"unicode":   "symbols",
		"nerd":      "symbols",
		"0":         "ascii",
		"off":       "ascii",
		"false":     "ascii",
		"ascii":     "ascii",
		"plain":     "ascii",
		"  ASCII  ": "ascii",
	}
	for value, want := range cases {
		t.Setenv("SETUP_WIZARD_ICONS", value)
		if got := Detect().ID; got != want {
			t.Errorf("SETUP_WIZARD_ICONS=%q gave %q, want %q", value, got, want)
		}
	}

	// An unset variable is the common case and must land on the default palette.
	if err := os.Unsetenv("SETUP_WIZARD_ICONS"); err != nil {
		t.Fatal(err)
	}
	if got := Detect().ID; got != "symbols" {
		t.Errorf("unset SETUP_WIZARD_ICONS gave %q, want symbols", got)
	}
}

// TestASCIINeverUsesLetters guards the ttyd feedback: fallback icons
// must be punctuation symbols, never bare letters like t/v/K.
func TestASCIINeverUsesLetters(t *testing.T) {
	set := ASCII()
	glyphs := []string{set.Host, set.Service, set.Running, set.Stopped,
		set.Enabled, set.Disabled, set.Bullet, set.Arrow, set.OK, set.Warn,
		set.Err, set.Info, set.Core, set.System, set.Rocket, set.Globe,
		set.Account, set.Subscribe, set.Link, set.QR, set.Tool, set.Speed,
		set.Refresh, set.Trash, set.Download}
	for _, g := range glyphs {
		for _, r := range g {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				t.Errorf("ascii glyph %q is a letter", g)
			}
		}
	}
}

func TestDetectEnvTerminals(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"ttyd xterm", map[string]string{"TERM": "xterm-256color"}, "symbols"},
		{"ttyd NO_COLOR", map[string]string{"TERM": "xterm", "NO_COLOR": "1"}, "symbols"},
		{"dumb", map[string]string{"TERM": "dumb"}, "ascii"},
		{"C locale", map[string]string{"TERM": "xterm", "LANG": "C"}, "ascii"},
		{"utf8 locale", map[string]string{"TERM": "xterm", "LANG": "zh_CN.UTF-8"}, "symbols"},
		{"explicit ascii", map[string]string{"TERM": "xterm-256color", "SETUP_WIZARD_ICONS": "ascii"}, "ascii"},
		{"explicit symbols on dumb", map[string]string{"TERM": "dumb", "SETUP_WIZARD_ICONS": "symbols"}, "symbols"},
	}
	for _, c := range cases {
		if got := DetectEnv(env(c.vars)).ID; got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
