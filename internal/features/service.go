// SPDX-License-Identifier: MIT
// Package features is the business logic behind every menu entry.
package features

import (
	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

type Service struct {
	Sys *system.System
	// Tr is shared with the TUI so task output matches the interface language.
	Tr *i18n.Bundle
}

func (s *Service) T(key string, args ...any) string {
	if s.Tr == nil {
		return i18n.New(i18n.Default).T(key, args...)
	}
	return s.Tr.T(key, args...)
}

func New(sys *system.System) *Service { return &Service{Sys: sys} }
