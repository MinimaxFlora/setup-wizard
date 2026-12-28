// SPDX-License-Identifier: MIT
// Package features is the business logic behind every menu entry.
package features

import "github.com/MinimaxFlora/setup-wizard/internal/system"

// Service groups the feature actions over one host facade.
type Service struct{ Sys *system.System }

func New(sys *system.System) *Service { return &Service{Sys: sys} }
