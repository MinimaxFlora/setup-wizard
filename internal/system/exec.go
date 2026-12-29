// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// secretPattern redacts credentials (e.g. PPPoE password in uci args) from user-visible text and logs.
var secretPattern = regexp.MustCompile(`(?i)(password|passwd|secret|token)=[^\s'"]+`)

func Redact(s string) string {
	return secretPattern.ReplaceAllString(s, "$1=***")
}

func realExec(ctx context.Context, stdin, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s",
			name, Redact(strings.Join(args, " ")), err,
			Redact(strings.TrimSpace(string(out))))
	}
	return string(out), nil
}

func (s *System) Run(ctx context.Context, name string, args ...string) (string, error) {
	return s.Exec(ctx, "", name, args...)
}

// RunStdin passes secrets via stdin so they never appear in the argument list.
func (s *System) RunStdin(ctx context.Context, stdin, name string, args ...string) error {
	_, err := s.Exec(ctx, stdin, name, args...)
	return err
}
