// SPDX-License-Identifier: MIT
// Package i18n holds all user-visible strings; missing keys fall back to English, then the key, so partial translations never blank the UI.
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

// Language is a supported interface language keyed by its LuCI code (e.g. "zh-cn").
type Language struct {
	Code   string // LuCI code, also the locale file name
	Name   string
	Native string // shown in the picker
	RTL    bool
}

// Bundle is safe for concurrent use: language swaps race with task formatting.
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

// New loads code's bundle, falling back to Default when unknown or unreadable.
func New(code string) *Bundle {
	code = Normalize(code)
	table := load(code)
	if table == nil {
		code = Default
		table = load(code)
	}
	return &Bundle{code: code, table: table, en: english()}
}

// Default is zh-cn, LuCI's factory language on this firmware.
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

// T formats key; tests enforce placeholder parity with English so formatting cannot break.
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

// Normalize maps LuCI/POSIX/BCP-47 spellings to a LuCI code; "auto" yields "" so callers fall through.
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

// Detect tries the saved choice, LuCI, then the POSIX locale, then Default.
func Detect(saved, luciLang, locale string) string {
	for _, candidate := range []string{saved, luciLang, locale} {
		if code := Normalize(candidate); code != "" {
			return code
		}
	}
	return Default
}

// Error is a coded error: logic returns keys, the presentation layer formats them.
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

// Format translates coded errors recursively; a leftover placeholder takes the wrapped cause, else it is appended.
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
