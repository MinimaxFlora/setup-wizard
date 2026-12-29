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
	// Reload, never restart, network and firewall: a full network
	// restart tears down br-lan/lo and leaves LAN down while netifd
	// rebuilds, killing the user's LuCI/ttyd session. Reload is what
	// LuCI/ucitrack uses; netifd reconciles only changed interfaces.
	// dnsmasq/odhcpd restart is safe: neither owns the LAN address.
	steps := []struct{ svc, action string }{
		{"network", "reload"},
		{"dnsmasq", "restart"},
		{"odhcpd", "restart"},
		{"firewall", "reload"},
	}
	var errs []string
	for _, step := range steps {
		if _, err := s.Sys.Run(ctx, s.Sys.Path("/etc/init.d/"+step.svc), step.action); err != nil {
			errs = append(errs, step.svc+": "+err.Error())
		}
	}
	if len(errs) > 0 {
		return i18n.Errf("apply.restart_failed", strings.Join(errs, "; "))
	}
	return nil
}
