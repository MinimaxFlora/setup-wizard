// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
)

// Settings is the wizard's own persisted state in /etc/config/zerowrt:
// the acceleration source and the appearance choices. Values are stored
// by ID and validated against allowlists at the call site, so a tampered
// config cannot redirect downloads or break rendering.
type Settings struct {
	Mirror string
	Skin   string
	Theme  string // dark | light | "" (follow terminal)
	Icons  string // symbols | ascii | ""
	// Language is the user's explicit TUI language choice (LuCI code);
	// empty means follow LuCI's language.
	Language string
}

// LoadSettings reads persisted settings; a missing config file or section
// is the normal first-run state and yields zero values, never an error.
func (s *System) LoadSettings(ctx context.Context) Settings {
	return Settings{
		Mirror:   s.UCIGet(ctx, "zerowrt.settings.mirror"),
		Skin:     s.UCIGet(ctx, "zerowrt.settings.skin"),
		Theme:    s.UCIGet(ctx, "zerowrt.settings.theme"),
		Icons:    s.UCIGet(ctx, "zerowrt.settings.icons"),
		Language: s.UCIGet(ctx, "zerowrt.settings.language"),
	}
}

// ensureSettingsConfig creates the empty config file uci needs before it
// can create a section: on a fresh install /etc/config/zerowrt does not
// exist and `uci set zerowrt.settings=settings` fails with "Entry not
// found". Only the empty file is created here; every value still goes
// through uci.
func (s *System) ensureSettingsConfig() error {
	path := s.Path("/etc/config/zerowrt")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

// SaveSettings persists the given keys (mirror/skin/theme/icons/language) in one
// uci transaction, creating the config file first when needed.
func (s *System) SaveSettings(ctx context.Context, kv map[string]string) error {
	if len(kv) == 0 {
		return nil
	}
	if err := s.ensureSettingsConfig(); err != nil {
		return i18n.Wrap("settings.save_failed", err)
	}
	if err := s.UCISet(ctx, "zerowrt.settings", "settings"); err != nil {
		return i18n.Wrap("settings.save_failed", err)
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := s.UCISet(ctx, "zerowrt.settings."+k, kv[k]); err != nil {
			s.UCIRevert(ctx, "zerowrt")
			return i18n.Wrap("settings.save_failed", err)
		}
	}
	if err := s.UCICommit(ctx, "zerowrt"); err != nil {
		s.UCIRevert(ctx, "zerowrt")
		return i18n.Wrap("settings.save_failed", err)
	}
	return nil
}
