// SPDX-License-Identifier: MIT
// Package system wraps the host (uci, exec, downloads, probes); paths and commands are redirectable for off-device tests.
package system

import (
	"context"

	"github.com/MinimaxFlora/zerotools/internal/i18n"
	"os"
	"path/filepath"
)

const (
	Version = "1.0.0"
	Repo    = "MinimaxFlora/zerotools"
)

// ExecFunc runs one command; tests inject a recorder instead of real exec.
type ExecFunc func(ctx context.Context, stdin, name string, args ...string) (string, error)

type System struct {
	Root string // prefix for /etc/... paths (tests)
	UCI  string
	APK  string
	OTA  string
	Exec ExecFunc
	// FreeBytes probes available bytes on a path; tests inject a stub.
	FreeBytes func(path string) (uint64, error)
	// Tr is set once language is detected; nil falls back to message keys.
	Tr *i18n.Bundle
}

func (s *System) T(key string, args ...any) string {
	if s.Tr == nil {
		return i18n.New(i18n.Default).T(key, args...)
	}
	return s.Tr.T(key, args...)
}

func New() *System {
	return &System{
		Root:      os.Getenv("ZW_ROOT"),
		UCI:       envOr("ZW_UCI", "uci"),
		APK:       envOr("ZW_APK", "apk"),
		OTA:       envOr("ZW_OTA", "/usr/bin/ota"),
		Exec:      realExec,
		FreeBytes: freeBytes,
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func (s *System) Path(p string) string { return filepath.Join(s.Root, p) }
