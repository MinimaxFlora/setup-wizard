// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
)

// ResetPassword sets the root password via stdin so it never appears in
// the process argument list.
func (s *Service) ResetPassword(ctx context.Context, password string) (string, error) {
	if password == "" {
		return "", fmt.Errorf("密码不能为空")
	}
	// BusyBox passwd reads the new password twice from stdin when piped.
	if err := s.Sys.RunStdin(ctx, password+"\n"+password+"\n", "passwd", "root"); err != nil {
		return "", err
	}
	return "Root 密码已更新", nil
}

// FactoryReset wipes the overlay and reboots; LAN returns to 10.0.0.1.
func (s *Service) FactoryReset(ctx context.Context) (string, error) {
	if _, err := s.Sys.Run(ctx, "firstboot", "-y"); err != nil {
		return "", err
	}
	if _, err := s.Sys.Run(ctx, "reboot"); err != nil {
		return "", err
	}
	return "正在恢复出厂并重启…", nil
}

func (s *Service) otaAvailable() error {
	if _, err := os.Stat(s.Sys.Path(s.Sys.OTA)); err == nil {
		return nil
	}
	if _, err := exec.LookPath(s.Sys.OTA); err != nil {
		return fmt.Errorf("未找到 OTA 工具 %s", s.Sys.OTA)
	}
	return nil
}

// FirmwareCheck asks the ZeroWrt OTA tool whether an update exists.
// Unparseable output is an error, never reported as "already latest".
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
		return out, false, fmt.Errorf("无法解析 OTA 检查结果: %w", err)
	}
	for _, key := range []string{"update", "has_update", "available"} {
		if v, ok := body[key].(bool); ok {
			return out, v, nil
		}
	}
	return out, false, fmt.Errorf("OTA 检查结果缺少更新状态字段")
}

// FirmwareApply downloads and flashes firmware, keeping configuration.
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
