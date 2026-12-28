// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/mirror"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// DiagnosticsPath is where the report is written for the user to share.
const DiagnosticsPath = "/tmp/zerowrt-diagnostics.txt"

// Diagnostics builds a redacted report for problem feedback and writes
// it to DiagnosticsPath. It only reads non-secret fields by name, so
// PPPoE passwords and tokens can never leak into it.
func (s *Service) Diagnostics(ctx context.Context) (string, error) {
	st := s.Sys.CollectStatus(ctx)
	var b strings.Builder
	fmt.Fprintf(&b, "setup-wizard 诊断信息\n")
	fmt.Fprintf(&b, "向导版本: v%s\n", system.Version)
	fmt.Fprintf(&b, "固件: %s\n", orUnknown(st.Firmware))
	fmt.Fprintf(&b, "架构: %s\n", orUnknown(st.Arch))
	fmt.Fprintf(&b, "LAN: %s\n", orUnknown(st.LANNet))
	fmt.Fprintf(&b, "WAN: %s（%s）\n", orUnknown(st.WANProto), orUnknown(st.WANPort))
	for _, p := range s.Sys.PortInfos(ctx) {
		fmt.Fprintf(&b, "网口 %s: %s · %s\n", p.Name, p.Role, p.Link)
	}
	fmt.Fprintf(&b, "加速源: %s\n", mirror.ByID(st.MirrorID).Name)
	for _, p := range Plugins {
		state := "未安装"
		if _, err := s.Sys.Run(ctx, s.Sys.APK, "info", "-e", "luci-app-"+p.ID); err == nil {
			state = "已安装"
		}
		fmt.Fprintf(&b, "插件 %s: %s\n", p.Name, state)
	}
	report := b.String()
	path := s.Sys.Path(DiagnosticsPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		return "", fmt.Errorf("写入诊断文件失败: %w", err)
	}
	return report + "\n已写入 " + DiagnosticsPath + "，反馈问题时可附上该文件。", nil
}

func orUnknown(v string) string {
	if v == "" {
		return "未知"
	}
	return v
}
