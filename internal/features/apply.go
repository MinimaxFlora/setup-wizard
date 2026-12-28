// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
)

// configFiles are the three UCI packages every network change touches.
var configFiles = []string{"network", "dhcp", "firewall"}

// commitAndRestart is the single apply path for network changes: staged
// writes commit and services restart immediately, with no rollback
// timer. Safety comes from validating everything before the first
// write; a failed write reverts the staged delta so nothing half-applies.
func (s *Service) commitAndRestart(ctx context.Context, t *tx, label string) error {
	if t.err != nil {
		s.Sys.UCIRevert(ctx, configFiles...)
		return i18n.Wrap("apply.write_failed", t.err, s.T(label))
	}
	if err := s.Sys.UCICommit(ctx, configFiles...); err != nil {
		s.Sys.UCIRevert(ctx, configFiles...)
		return i18n.Wrap("apply.commit_failed", err, s.T(label))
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
		return i18n.Errf("apply.restart_failed", strings.Join(errs, "; "))
	}
	return nil
}
