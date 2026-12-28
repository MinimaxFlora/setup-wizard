// SPDX-License-Identifier: MIT
// Package system wraps the host: uci, command execution, downloads,
// architecture and port probes. Everything is redirectable through the
// environment so the wizard stays testable off-device.
package system

import (
	"context"
	"os"
	"path/filepath"
)

const (
	Version = "1.0.0"
	Repo    = "MinimaxFlora/setup-wizard"
)

// ExecFunc runs one command and returns its combined output. Tests inject
// a recorder; production uses the real exec implementation.
type ExecFunc func(ctx context.Context, stdin, name string, args ...string) (string, error)

// System is the host facade shared by every feature.
type System struct {
	Root string // prefix for /etc/... paths (tests)
	UCI  string
	APK  string
	OTA  string
	Exec ExecFunc
}

func New() *System {
	return &System{
		Root: os.Getenv("ZW_ROOT"),
		UCI:  envOr("ZW_UCI", "uci"),
		APK:  envOr("ZW_APK", "apk"),
		OTA:  envOr("ZW_OTA", "/usr/bin/ota"),
		Exec: realExec,
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Path prefixes an absolute host path with the test root.
func (s *System) Path(p string) string { return filepath.Join(s.Root, p) }
