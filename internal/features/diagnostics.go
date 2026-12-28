// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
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
	fmt.Fprint(&b, s.T("diag.title"))
	fmt.Fprint(&b, s.T("diag.version", system.Version))
	fmt.Fprint(&b, s.T("diag.firmware", s.orUnknown(st.Firmware)))
	fmt.Fprint(&b, s.T("diag.arch", s.orUnknown(st.Arch)))
	fmt.Fprintf(&b, "LAN: %s\n", s.orUnknown(st.LANNet))
	fmt.Fprintf(&b, "WAN: %s (%s)\n", s.orUnknown(st.WANProto), s.orUnknown(st.WANPort))
	for _, p := range s.Sys.PortInfos(ctx) {
		fmt.Fprint(&b, s.T("diag.port", p.Name, s.T("port.role_"+p.Role), s.T("port.link_"+p.Link)))
	}
	fmt.Fprint(&b, s.T("diag.mirror", mirror.ByID(st.MirrorID).DisplayName(s.Tr)))
	fmt.Fprint(&b, s.T("diag.language", s.langCode()))
	for _, p := range Plugins {
		state := s.T("diag.not_installed")
		if _, err := s.Sys.Run(ctx, s.Sys.APK, "info", "-e", "luci-app-"+p.ID); err == nil {
			state = s.T("diag.installed")
		}
		fmt.Fprint(&b, s.T("diag.plugin", p.DisplayName(s.Tr), state))
	}
	report := b.String()
	path := s.Sys.Path(DiagnosticsPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		return "", i18n.Wrap("diag.write_failed", err)
	}
	return report + s.T("diag.written", DiagnosticsPath), nil
}

func (s *Service) orUnknown(v string) string {
	if v == "" {
		return s.T("common.unknown")
	}
	return v
}

func (s *Service) langCode() string {
	if s.Tr == nil {
		return i18n.Default
	}
	return s.Tr.Code()
}
