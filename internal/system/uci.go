// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"regexp"
	"strings"

	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
)

// UCI access goes through the uci CLI, never direct config edits, so delta
// state and commit semantics stay identical to LuCI.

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

// UCIDel deletes a key; a missing key is not an error, a real failure is.
// UCIDel deletes an option; deleting an absent option is success
// (uci exits 1 for it), so cleanup of optional residue is idempotent.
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

// UCIAdd creates an anonymous section and returns its section ID.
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

// UCIRevert discards staged changes so a failed apply cannot leak into
// the next commit anyone makes.
func (s *System) UCIRevert(ctx context.Context, pkgs ...string) {
	for _, p := range pkgs {
		_, _ = s.Run(ctx, s.UCI, "-q", "revert", p)
	}
}

// SectionByName finds the section ID of kind whose name option equals
// name, for both anonymous (@zone[0]) and named (lan) sections in
// `uci show` output. Returns "" when absent.
func SectionByName(show, pkg, kind, name string) string {
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(pkg) +
		`\.(@` + regexp.QuoteMeta(kind) + `\[\d+\]|[A-Za-z0-9_]+)\.name='` +
		regexp.QuoteMeta(name) + `'$`)
	for _, m := range re.FindAllStringSubmatch(show, -1) {
		// A named section also appears as pkg.<name>=<kind>; the name
		// option line alone is enough to locate it.
		return m[1]
	}
	return ""
}

// HasBridgeVLAN reports whether the network config uses bridge VLAN
// filtering on br-lan, a topology port rebinding must not guess at.
func HasBridgeVLAN(show string) bool {
	return strings.Contains(show, "=bridge-vlan")
}

// ForwardingExists reports whether a lan->wan forwarding section exists.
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

// Mirror persistence lives in a dedicated uci config so it survives
// reboots and sysupgrade keep-config like every other setting.

func (s *System) MirrorID(ctx context.Context) string {
	return s.UCIGet(ctx, "zerowrt.settings.mirror")
}

func (s *System) SetMirrorID(ctx context.Context, id string) error {
	if err := s.SaveSettings(ctx, map[string]string{"mirror": id}); err != nil {
		return i18n.Wrap("settings.mirror_save_failed", err)
	}
	return nil
}
