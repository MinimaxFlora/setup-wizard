// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var configFiles = []string{"network", "dhcp", "firewall"}

// rollbackSeconds is the confirmation window; tests shrink it via env.
func rollbackSeconds() int {
	if v := os.Getenv("ZW_ROLLBACK_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return 120
}

func newGeneration() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%d-%s", time.Now().Unix(), hex.EncodeToString(b[:]))
}

// backupNetwork snapshots the three config files for one generation.
// Any failure aborts the apply: a change without a backup could lock
// the user out with no way back. Backups are 0600 because the network
// config carries the PPPoE password.
func (s *Service) backupNetwork(gen string) error {
	dir := filepath.Join(s.Sys.RollbackDir(), gen)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, f := range configFiles {
		b, err := os.ReadFile(s.Sys.Path("/etc/config/" + f))
		if err != nil {
			return fmt.Errorf("备份 %s 配置失败，已中止: %w", f, err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			return fmt.Errorf("备份 %s 配置失败，已中止: %w", f, err)
		}
	}
	if err := os.MkdirAll(s.Sys.StateDir, 0o700); err != nil {
		return err
	}
	// A fresh apply invalidates any earlier confirmation.
	_ = os.Remove(s.Sys.KeepFile())
	return os.WriteFile(s.Sys.CurrentGenFile(), []byte(gen), 0o600)
}

// armRollback starts the detached watcher process. It must outlive the
// wizard and the SSH session, so it is a separate setsid process, never
// a goroutine in this process.
func (s *Service) armRollback(gen string) error {
	if os.Getenv("ZW_NO_ROLLBACK") != "" {
		return nil
	}
	if s.Sys.SpawnWatcher != nil {
		return s.Sys.SpawnWatcher(gen)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "rollback-watch", gen)
	cmd.Env = append(os.Environ(),
		"ZW_STATE_DIR="+s.Sys.StateDir,
		"ZW_ROOT="+s.Sys.Root,
		"ZW_UCI="+s.Sys.UCI,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动回滚守护进程失败: %w", err)
	}
	return cmd.Process.Release()
}

// KeepNetwork confirms the newest applied configuration.
func (s *Service) KeepNetwork() (string, error) {
	gen := ""
	if b, err := os.ReadFile(s.Sys.CurrentGenFile()); err == nil {
		gen = strings.TrimSpace(string(b))
	}
	if err := os.MkdirAll(s.Sys.StateDir, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(s.Sys.KeepFile(), []byte(gen), 0o600); err != nil {
		return "", err
	}
	return "网络配置已保留，回滚已取消", nil
}

// RollbackWatch is the detached watcher body, run via the hidden
// `rollback-watch` subcommand. It restores its generation's backup
// unless the user confirmed it or a newer apply superseded it.
func (s *Service) RollbackWatch(gen string) error {
	time.Sleep(time.Duration(rollbackSeconds()) * time.Second)
	if b, err := os.ReadFile(s.Sys.KeepFile()); err == nil &&
		strings.TrimSpace(string(b)) == gen {
		return nil
	}
	if b, err := os.ReadFile(s.Sys.CurrentGenFile()); err == nil &&
		strings.TrimSpace(string(b)) != gen {
		return nil // superseded by a newer apply; its watcher owns rollback
	}
	return s.restoreBackup(gen)
}

// restoreBackup puts one generation's config files back, clears any
// staged uci delta, and restarts the affected services.
func (s *Service) restoreBackup(gen string) error {
	dir := filepath.Join(s.Sys.RollbackDir(), gen)
	for _, f := range configFiles {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			return fmt.Errorf("读取回滚备份 %s 失败: %w", f, err)
		}
		// The watcher restoring its own backups is the sole exception to
		// the uci-only rule; uci cannot express a whole-file restore.
		if err := os.WriteFile(s.Sys.Path("/etc/config/"+f), b, 0o600); err != nil {
			return err
		}
	}
	ctx := context.Background()
	s.Sys.UCIRevert(ctx, configFiles...)
	for _, f := range configFiles {
		_ = os.Remove(s.Sys.Path("/tmp/.uci/" + f))
	}
	return s.restartServices(ctx)
}

func (s *Service) restartServices(ctx context.Context) error {
	var errs []string
	for _, svc := range []string{"network", "dnsmasq", "odhcpd", "firewall"} {
		if _, err := s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/"+svc), "restart"); err != nil {
			errs = append(errs, svc+": "+err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("服务重启失败: %s", strings.Join(errs, "; "))
	}
	return nil
}
