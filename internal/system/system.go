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
	Version = "2.1.1"
	Repo    = "MinimaxFlora/setup-wizard"
)

// ExecFunc runs one command and returns its combined output. Tests inject
// a recorder; production uses the real exec implementation.
type ExecFunc func(ctx context.Context, stdin, name string, args ...string) (string, error)

// System is the host facade shared by every feature.
type System struct {
	Root     string // prefix for /etc/... paths (tests)
	StateDir string // rollback backups and keep-file
	UCI      string
	APK      string
	OTA      string
	Exec     ExecFunc
	// SpawnWatcher starts the detached rollback watcher for a generation.
	// Nil means the real setsid re-exec implementation.
	SpawnWatcher func(gen string) error
}

func New() *System {
	state := os.Getenv("ZW_STATE_DIR")
	if state == "" {
		state = "/tmp/zerowrt-wizard"
	}
	return &System{
		Root:     os.Getenv("ZW_ROOT"),
		StateDir: state,
		UCI:      envOr("ZW_UCI", "uci"),
		APK:      envOr("ZW_APK", "apk"),
		OTA:      envOr("ZW_OTA", "/usr/bin/ota"),
		Exec:     realExec,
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

// RollbackDir holds per-generation network backups.
func (s *System) RollbackDir() string { return filepath.Join(s.StateDir, "rollback") }

// KeepFile records the generation the user confirmed; its content is the
// generation ID, so a stale keep can never cancel a newer rollback.
func (s *System) KeepFile() string { return filepath.Join(s.StateDir, "keep-network") }

// LastBackupDir is the persistent copy of the network configuration
// from before the most recent change, for one-tap restore. It lives
// under /etc so it survives reboots; files are 0600 (PPPoE password).
func (s *System) LastBackupDir() string { return s.Path("/etc/zerowrt-wizard/last-network") }

// CurrentGenFile records the newest armed rollback generation.
func (s *System) CurrentGenFile() string { return filepath.Join(s.StateDir, "rollback-current") }
