// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/MinimaxFlora/zerotools/internal/i18n"
)

// ResetPassword passes the password via stdin so it never appears in argv.
func (s *Service) ResetPassword(ctx context.Context, password string) (string, error) {
	if password == "" {
		return "", i18n.Errf("password.empty")
	}
	// BusyBox passwd reads the new password twice from stdin when piped.
	if err := s.Sys.RunStdin(ctx, password+"\n"+password+"\n", "passwd", "root"); err != nil {
		return "", err
	}
	return s.T("password.updated"), nil
}

func (s *Service) FactoryReset(ctx context.Context) (string, error) {
	if _, err := s.Sys.Run(ctx, "firstboot", "-y"); err != nil {
		return "", err
	}
	if _, err := s.Sys.Run(ctx, "reboot"); err != nil {
		return "", err
	}
	return s.T("factory.rebooting"), nil
}

func (s *Service) otaAvailable() error {
	if _, err := os.Stat(s.Sys.Path(s.Sys.OTA)); err == nil {
		return nil
	}
	if _, err := exec.LookPath(s.Sys.OTA); err != nil {
		return i18n.Errf("firmware.ota_missing", s.Sys.OTA)
	}
	return nil
}

// otaResult mirrors luci-app-ota (MinimaxFlora/OpenWrt-Action firmware):
// every subcommand prints one JSON object, ok=false exits non-zero with
// code/msg, check reports check.newer, and download runs in the background
// while status.state moves downloading -> downloaded|failed.
type otaResult struct {
	OK    bool   `json:"ok"`
	Code  string `json:"code"`
	Msg   string `json:"msg"`
	Check *struct {
		Newer *bool `json:"newer"`
		Local struct {
			Version string `json:"version"`
		} `json:"local"`
		Remote struct {
			Version string `json:"version"`
		} `json:"remote"`
	} `json:"check"`
	Status *struct {
		State string `json:"state"`
		Msg   string `json:"msg"`
	} `json:"status"`
}

// runOTA parses the JSON even on non-zero exit so ok=false code/msg surface.
func (s *Service) runOTA(ctx context.Context, args ...string) (*otaResult, error) {
	out, runErr := s.Sys.Run(ctx, s.Sys.OTA, args...)
	var res otaResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &res); err != nil {
		if runErr != nil {
			return nil, runErr
		}
		return nil, i18n.Wrap("firmware.ota_parse", err)
	}
	if !res.OK {
		msg := res.Msg
		if msg == "" {
			msg = res.Code
		}
		return &res, i18n.Errf("firmware.ota_failed", msg)
	}
	return &res, nil
}

// FirmwareCheck treats unparseable OTA output as an error, never as "already latest".
func (s *Service) FirmwareCheck(ctx context.Context) (string, bool, error) {
	if err := s.otaAvailable(); err != nil {
		return "", false, err
	}
	res, err := s.runOTA(ctx, "check")
	if err != nil {
		return "", false, err
	}
	if res.Check == nil || res.Check.Newer == nil {
		return "", false, i18n.Errf("firmware.ota_no_field")
	}
	summary := fmt.Sprintf("%s -> %s", res.Check.Local.Version, res.Check.Remote.Version)
	return summary, *res.Check.Newer, nil
}

// otaPollInterval is a var so tests can poll without real waiting.
var otaPollInterval = 2 * time.Second

// FirmwareApply follows the OTA flow: download (background), poll status
// until downloaded, only then apply; a failed state aborts before flashing.
func (s *Service) FirmwareApply(ctx context.Context) (string, error) {
	if err := s.otaAvailable(); err != nil {
		return "", err
	}
	if _, err := s.runOTA(ctx, "download"); err != nil {
		return "", err
	}
	deadline := time.Now().Add(30 * time.Minute)
	for {
		res, err := s.runOTA(ctx, "status")
		if err != nil {
			return "", err
		}
		if res.Status == nil {
			return "", i18n.Errf("firmware.ota_no_field")
		}
		switch res.Status.State {
		case "downloaded":
			if _, err := s.runOTA(ctx, "apply", "--keep", "1"); err != nil {
				return "", err
			}
			return s.T("firmware.applying"), nil
		case "failed":
			return "", i18n.Errf("firmware.ota_failed", res.Status.Msg)
		}
		if time.Now().After(deadline) {
			return "", i18n.Errf("firmware.ota_timeout")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(otaPollInterval):
		}
	}
}
