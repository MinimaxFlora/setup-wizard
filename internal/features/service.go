// SPDX-License-Identifier: MIT
// Package features is the business logic behind every menu entry.
package features

import (
	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
)

// Service groups the feature actions over one host facade.
type Service struct {
	Sys *system.System
	// Tr is the active translation bundle, shared with the TUI so task
	// output speaks the interface language.
	Tr *i18n.Bundle
}

// T translates a message key in the active language.
func (s *Service) T(key string, args ...any) string {
	if s.Tr == nil {
		return i18n.New(i18n.Default).T(key, args...)
	}
	return s.Tr.T(key, args...)
}

func New(sys *system.System) *Service { return &Service{Sys: sys} }
