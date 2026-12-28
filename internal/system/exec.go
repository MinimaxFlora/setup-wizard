// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// secretPattern redacts credential values from anything that might be
// shown to the user or written to a log, e.g. a failed uci set carrying
// the PPPoE password in its argument list.
var secretPattern = regexp.MustCompile(`(?i)(password|passwd|secret|token)=[^\s'"]+`)

// Redact strips credential values from text.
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

// Run executes a command and returns its combined output.
func (s *System) Run(ctx context.Context, name string, args ...string) (string, error) {
	return s.Exec(ctx, "", name, args...)
}

// RunStdin executes a command with stdin attached, for secrets that must
// never appear in the argument list.
func (s *System) RunStdin(ctx context.Context, stdin, name string, args ...string) error {
	_, err := s.Exec(ctx, stdin, name, args...)
	return err
}
