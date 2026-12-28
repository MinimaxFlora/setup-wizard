// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
// Package icons holds the glyph palette the panel draws with. Every glyph is one
// narrow column wide and comes from the blocks, geometric shapes and arrows that
// terminals ship in their default fonts, so the interface needs no font
// installation and stays aligned on any machine. Plain ASCII stays available as
// an explicit fallback for terminals that cannot render Unicode at all.
package icons

import (
	"os"
	"strings"
)

// Set is the glyph palette for one rendering mode. The field names say what a
// glyph is used for, not which picture it is: a new look replaces the glyphs and
// leaves every call site alone.
type Set struct {
	ID        string
	Host      string
	Service   string
	Running   string
	Stopped   string
	Enabled   string
	Disabled  string
	Bullet    string
	Arrow     string
	OK        string
	Warn      string
	Err       string
	Info      string
	Core      string
	System    string
	Rocket    string
	Globe     string
	Account   string
	Subscribe string
	Link      string
	QR        string
	Tool      string
	Speed     string
	Refresh   string
	Trash     string
	Download  string
}

// Symbols is the default palette: one weight-consistent family of geometric
// shapes, diamonds, arrows and circles that reads clearly in monochrome.
func Symbols() Set {
	return Set{
		ID:        "symbols",
		Host:      "⌂",
		Service:   "⚙",
		Running:   "●",
		Stopped:   "○",
		Enabled:   "✓",
		Disabled:  "✗",
		Bullet:    "•",
		Arrow:     "▸",
		OK:        "✓",
		Warn:      "⚠",
		Err:       "✗",
		Info:      "ⓘ",
		Core:      "⬢",
		System:    "▤",
		Rocket:    "▴",
		Globe:     "◈",
		Account:   "◉",
		Subscribe: "⇅",
		Link:      "↗",
		QR:        "▦",
		Tool:      "✎",
		Speed:     "»",
		Refresh:   "↻",
		Trash:     "⌦",
		Download:  "↓",
	}
}

// ASCII is the fallback for terminals that cannot render Unicode. Every
// glyph is a punctuation mark with an obvious meaning, never a bare letter:
// a letter reads as a typo in a menu, a symbol reads as an icon.
func ASCII() Set {
	return Set{
		ID:        "ascii",
		Host:      "#",
		Service:   "*",
		Running:   "*",
		Stopped:   ".",
		Enabled:   "+",
		Disabled:  "-",
		Bullet:    "-",
		Arrow:     ">",
		OK:        "+",
		Warn:      "!",
		Err:       "!",
		Info:      "?",
		Core:      "*",
		System:    "#",
		Rocket:    "^",
		Globe:     "@",
		Account:   "+",
		Subscribe: "~",
		Link:      ">",
		QR:        "#",
		Tool:      "*",
		Speed:     "~",
		Refresh:   "~",
		Trash:     "-",
		Download:  ">",
	}
}

// Detect picks the palette from the environment.
func Detect() Set { return DetectEnv(os.Getenv) }

// DetectEnv is Detect with an injectable environment for tests. Only an
// explicit ASCII request or a terminal that cannot do Unicode (TERM=dumb,
// a C/POSIX locale) leaves the symbols palette; xterm-family terminals,
// including LuCI's ttyd, always get symbols. NO_COLOR is about colour,
// not glyphs, and must never downgrade the icons.
func DetectEnv(getenv func(string) string) Set {
	switch strings.ToLower(strings.TrimSpace(getenv("SETUP_WIZARD_ICONS"))) {
	case "0", "false", "no", "off", "ascii", "none", "plain":
		return ASCII()
	case "symbols", "unicode", "nerd", "1", "on", "true", "yes":
		return Symbols()
	}
	if term := strings.ToLower(strings.TrimSpace(getenv("TERM"))); term == "dumb" || term == "unknown" {
		return ASCII()
	}
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			if v == "C" || v == "POSIX" || strings.HasPrefix(v, "C.") {
				return ASCII()
			}
			break
		}
	}
	return Symbols()
}

// Glyph resolves an icon by field name so menus can store the name and
// re-render correctly after the icon set is switched live.
func (s Set) Glyph(name string) string {
	switch name {
	case "Host":
		return s.Host
	case "Service":
		return s.Service
	case "Running":
		return s.Running
	case "Stopped":
		return s.Stopped
	case "Enabled":
		return s.Enabled
	case "Disabled":
		return s.Disabled
	case "Bullet":
		return s.Bullet
	case "Arrow":
		return s.Arrow
	case "OK":
		return s.OK
	case "Warn":
		return s.Warn
	case "Err":
		return s.Err
	case "Info":
		return s.Info
	case "Core":
		return s.Core
	case "System":
		return s.System
	case "Rocket":
		return s.Rocket
	case "Globe":
		return s.Globe
	case "Account":
		return s.Account
	case "Subscribe":
		return s.Subscribe
	case "Link":
		return s.Link
	case "QR":
		return s.QR
	case "Tool":
		return s.Tool
	case "Speed":
		return s.Speed
	case "Refresh":
		return s.Refresh
	case "Trash":
		return s.Trash
	case "Download":
		return s.Download
	}
	return s.Bullet
}
