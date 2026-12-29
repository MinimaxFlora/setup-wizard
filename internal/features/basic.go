// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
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

// FirmwareCheck treats unparseable OTA output as an error, never as "already latest".
func (s *Service) FirmwareCheck(ctx context.Context) (string, bool, error) {
	if err := s.otaAvailable(); err != nil {
		return "", false, err
	}
	out, err := s.Sys.Run(ctx, s.Sys.OTA, "check")
	if err != nil {
		return out, false, err
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(out), &body); err != nil {
		return out, false, i18n.Wrap("firmware.ota_parse", err)
	}
	for _, key := range []string{"update", "has_update", "available"} {
		if v, ok := body[key].(bool); ok {
			return out, v, nil
		}
	}
	return out, false, i18n.Errf("firmware.ota_no_field")
}

func (s *Service) FirmwareApply(ctx context.Context) (string, error) {
	if err := s.otaAvailable(); err != nil {
		return "", err
	}
	if out, err := s.Sys.Run(ctx, s.Sys.OTA, "download"); err != nil {
		return out, err
	}
	if out, err := s.Sys.Run(ctx, s.Sys.OTA, "status"); err != nil {
		return out, err
	}
	return s.Sys.Run(ctx, s.Sys.OTA, "apply", "--keep", "1")
}
