// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
// Package icons provides one-column glyphs from default terminal fonts, with ASCII fallback.
package icons

import (
	"os"
	"strings"
)

// Set names glyphs by use, not picture, so a new look leaves call sites alone.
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

// Symbols is the default palette, readable in monochrome.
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

// ASCII is the non-Unicode fallback; glyphs are punctuation, never bare letters.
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

// DetectEnv is Detect with injectable env; only non-Unicode terminals fall back, never NO_COLOR.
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

// Glyph resolves by field name so menus survive a live icon-set switch.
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
