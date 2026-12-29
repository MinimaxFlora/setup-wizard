// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	"github.com/MinimaxFlora/zerotools/internal/i18n"
)

// Settings is persisted in /etc/config/zerotools by ID and allowlist-validated, so tampering cannot redirect downloads or break rendering.
type Settings struct {
	Mirror string
	Skin   string
	Theme  string // dark | light | "" (follow terminal)
	Icons  string // symbols | ascii | ""
	// Language is the explicit choice (LuCI code); empty follows LuCI.
	Language string
}

// LoadSettings: missing config is normal first-run state, yielding zero values, never an error.
func (s *System) LoadSettings(ctx context.Context) Settings {
	return Settings{
		Mirror:   s.UCIGet(ctx, "zerotools.settings.mirror"),
		Skin:     s.UCIGet(ctx, "zerotools.settings.skin"),
		Theme:    s.UCIGet(ctx, "zerotools.settings.theme"),
		Icons:    s.UCIGet(ctx, "zerotools.settings.icons"),
		Language: s.UCIGet(ctx, "zerotools.settings.language"),
	}
}

// ensureSettingsConfig creates the empty file uci needs; without it, first-run section creation fails with "Entry not found".
func (s *System) ensureSettingsConfig() error {
	path := s.Path("/etc/config/zerotools")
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

// SaveSettings writes keys in one uci transaction, creating the config file first when needed.
func (s *System) SaveSettings(ctx context.Context, kv map[string]string) error {
	if len(kv) == 0 {
		return nil
	}
	if err := s.ensureSettingsConfig(); err != nil {
		return i18n.Wrap("settings.save_failed", err)
	}
	if err := s.UCISet(ctx, "zerotools.settings", "settings"); err != nil {
		return i18n.Wrap("settings.save_failed", err)
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := s.UCISet(ctx, "zerotools.settings."+k, kv[k]); err != nil {
			s.UCIRevert(ctx, "zerotools")
			return i18n.Wrap("settings.save_failed", err)
		}
	}
	if err := s.UCICommit(ctx, "zerotools"); err != nil {
		s.UCIRevert(ctx, "zerotools")
		return i18n.Wrap("settings.save_failed", err)
	}
	return nil
}
