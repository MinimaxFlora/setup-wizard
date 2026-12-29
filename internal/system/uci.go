// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"regexp"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
)

// UCI access goes through the uci CLI, never direct config edits, matching LuCI delta/commit semantics.

func (s *System) UCIGet(ctx context.Context, key string) string {
	out, err := s.Exec(ctx, "", s.UCI, "-q", "get", key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (s *System) UCISet(ctx context.Context, key, value string) error {
	_, err := s.Run(ctx, s.UCI, "set", key+"="+value)
	return err
}

// UCIDel deletes an option; absent is success (uci exits 1), so cleanup is idempotent.
func (s *System) UCIDel(ctx context.Context, key string) error {
	if _, err := s.Exec(ctx, "", s.UCI, "-q", "get", key); err != nil {
		return nil
	}
	_, err := s.Run(ctx, s.UCI, "-q", "delete", key)
	return err
}

func (s *System) UCIAddList(ctx context.Context, key, value string) error {
	_, err := s.Run(ctx, s.UCI, "add_list", key+"="+value)
	return err
}

func (s *System) UCIAdd(ctx context.Context, pkg, kind string) (string, error) {
	out, err := s.Run(ctx, s.UCI, "add", pkg, kind)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (s *System) UCIShow(ctx context.Context, pkg string) (string, error) {
	return s.Run(ctx, s.UCI, "show", pkg)
}

func (s *System) UCICommit(ctx context.Context, pkgs ...string) error {
	for _, p := range pkgs {
		if _, err := s.Run(ctx, s.UCI, "commit", p); err != nil {
			return err
		}
	}
	return nil
}

// UCIRevert discards staged changes so a failed apply cannot leak into the next commit.
func (s *System) UCIRevert(ctx context.Context, pkgs ...string) {
	for _, p := range pkgs {
		_, _ = s.Run(ctx, s.UCI, "-q", "revert", p)
	}
}

// SectionByName finds a section ID by name option in uci show output, anonymous or named; "" when absent.
func SectionByName(show, pkg, kind, name string) string {
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(pkg) +
		`\.(@` + regexp.QuoteMeta(kind) + `\[\d+\]|[A-Za-z0-9_]+)\.name='` +
		regexp.QuoteMeta(name) + `'$`)
	for _, m := range re.FindAllStringSubmatch(show, -1) {
		return m[1]
	}
	return ""
}

// HasBridgeVLAN reports bridge VLAN filtering on br-lan, a topology rebinding must not guess at.
func HasBridgeVLAN(show string) bool {
	return strings.Contains(show, "=bridge-vlan")
}

func ForwardingExists(show string) bool {
	src := map[string]bool{}
	dst := map[string]bool{}
	re := regexp.MustCompile(`(?m)^firewall\.(@forwarding\[\d+\]|[A-Za-z0-9_]+)\.(src|dest)='(lan|wan)'$`)
	for _, m := range re.FindAllStringSubmatch(show, -1) {
		if m[2] == "src" && m[3] == "lan" {
			src[m[1]] = true
		}
		if m[2] == "dest" && m[3] == "wan" {
			dst[m[1]] = true
		}
	}
	for id := range src {
		if dst[id] {
			return true
		}
	}
	return false
}

func (s *System) MirrorID(ctx context.Context) string {
	return s.UCIGet(ctx, "zerowrt.settings.mirror")
}

func (s *System) SetMirrorID(ctx context.Context, id string) error {
	if err := s.SaveSettings(ctx, map[string]string{"mirror": id}); err != nil {
		return i18n.Wrap("settings.mirror_save_failed", err)
	}
	return nil
}
