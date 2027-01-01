//go:build !private

package server

import "veritmo/internal/assistant/usage"

// registerExtraRoutes adds no route: this build has none of its own.
func (s *Server) registerExtraRoutes() {}

// decorateUsage adds nothing: the public report has no block about compression.
func decorateUsage(*usage.Report) {}
