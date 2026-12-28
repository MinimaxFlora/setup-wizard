// SPDX-License-Identifier: MIT
// Package i18n holds every user-visible string of the wizard in embedded
// per-language JSON files, one file per LuCI language code. The bundle is
// loaded once and swapped live when the user changes language; missing
// keys fall back to English, then to the key itself, so a partial
// translation can never blank the UI.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed locales/*.json
var localeFS embed.FS

// Language is one supported interface language, keyed by its LuCI code
// (the value luci.main.lang carries, e.g. "zh-cn").
type Language struct {
	Code   string // LuCI code, also the locale file name
	Name   string // English name
	Native string // name in the language itself, for the picker
	RTL    bool
}

// Bundle is a loaded translation table. It is safe for concurrent use:
// the TUI swaps the whole table on language change while tasks may still
// be formatting messages.
type Bundle struct {
	mu    sync.RWMutex
	code  string
	table map[string]string
	en    map[string]string
}

var (
	enOnce  sync.Once
	enTable map[string]string
)

func english() map[string]string {
	enOnce.Do(func() { enTable = load("en") })
	return enTable
}

func load(code string) map[string]string {
	b, err := localeFS.ReadFile("locales/" + code + ".json")
	if err != nil {
		return nil
	}
	var table map[string]string
	if err := json.Unmarshal(b, &table); err != nil {
		return nil
	}
	return table
}

// New loads the bundle for a LuCI language code, falling back to the
// default language when the code is unknown or its file is unreadable.
func New(code string) *Bundle {
	code = Normalize(code)
	table := load(code)
	if table == nil {
		code = Default
		table = load(code)
	}
	return &Bundle{code: code, table: table, en: english()}
}

// Default is the fallback language: ZeroWrt ships for Chinese users, and
// LuCI's own factory language on this firmware is Simplified Chinese.
const Default = "zh-cn"

// Code returns the active LuCI language code.
func (b *Bundle) Code() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.code
}

// Set switches the active language live; unknown codes are ignored.
func (b *Bundle) Set(code string) bool {
	code = Normalize(code)
	table := load(code)
	if table == nil {
		return false
	}
	b.mu.Lock()
	b.code, b.table = code, table
	b.mu.Unlock()
	return true
}

// T formats the message for key with fmt-style arguments. Placeholders in
// every locale file match the English source, which the package tests
// enforce, so formatting never breaks on a translated string.
func (b *Bundle) T(key string, args ...any) string {
	b.mu.RLock()
	s, ok := b.table[key]
	if !ok {
		s, ok = b.en[key]
	}
	b.mu.RUnlock()
	if !ok {
		return key
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// Normalize maps the many spellings of a language (LuCI codes, POSIX
// locales, BCP-47 tags) onto the LuCI code used here, or "" when the
// language is not supported. "auto" is LuCI's follow-the-browser value
// and normalizes to "" so callers fall through to the next source.
func Normalize(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, "_", "-")
	if i := strings.IndexAny(code, ".@"); i >= 0 {
		code = code[:i]
	}
	switch code {
	case "", "auto", "c", "posix":
		return ""
	case "zh", "zh-cn", "zh-hans", "zh-sg":
		return "zh-cn"
	case "zh-tw", "zh-hant", "zh-hk", "zh-mo":
		return "zh-tw"
	case "pt-br":
		return "pt-br"
	case "no", "nb", "nn", "nb-no", "nn-no":
		return "no"
	case "iw":
		return "he"
	case "tl":
		return "fil"
	}
	if supported(code) {
		return code
	}
	if i := strings.Index(code, "-"); i > 0 && supported(code[:i]) {
		return code[:i]
	}
	return ""
}

func supported(code string) bool {
	for _, l := range Languages {
		if l.Code == code {
			return true
		}
	}
	return false
}

// Detect picks the interface language by priority: the user's explicit
// wizard choice, then LuCI's language, then the POSIX locale, then the
// default. Each input may be empty or "auto".
func Detect(saved, luciLang, locale string) string {
	for _, candidate := range []string{saved, luciLang, locale} {
		if code := Normalize(candidate); code != "" {
			return code
		}
	}
	return Default
}

// Error is a coded, translatable error: business logic returns keys and
// arguments, the presentation layer formats them in the active language.
type Error struct {
	Key  string
	Args []any
	Err  error // wrapped cause, already formatted by its origin
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Key + ": " + e.Err.Error()
	}
	return e.Key
}

func (e *Error) Unwrap() error { return e.Err }

// Errf builds a coded error.
func Errf(key string, args ...any) error { return &Error{Key: key, Args: args} }

// Wrap builds a coded error wrapping a cause.
func Wrap(key string, err error, args ...any) error {
	return &Error{Key: key, Args: args, Err: err}
}

// Format renders any error in the bundle's language: coded errors are
// translated (recursing into wrapped coded causes), plain errors pass
// through as their message. A wrapped cause fills the template's last
// placeholder when one is left over, otherwise it is appended.
func (b *Bundle) Format(err error) string {
	if err == nil {
		return ""
	}
	ce, ok := err.(*Error)
	if !ok {
		return err.Error()
	}
	if ce.Err == nil {
		return b.T(ce.Key, ce.Args...)
	}
	cause := b.Format(ce.Err)
	if verbs(b.T(ce.Key)) > len(ce.Args) {
		return b.T(ce.Key, append(append([]any{}, ce.Args...), cause)...)
	}
	return b.T(ce.Key, ce.Args...) + ": " + cause
}

// verbs counts fmt placeholders, ignoring escaped %%.
func verbs(s string) int {
	n := 0
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '%' && s[i+1] != '%' {
			n++
			i++
		}
	}
	return n
}
