//go:build !private

package server

import "veritmo/internal/assistant/usage"

// registerExtraRoutes adds no route: the public build has no compression service to set up.
func (s *Server) registerExtraRoutes() {}

// decorateUsage adds nothing: the public report has no block about compression.
func decorateUsage(*usage.Report) {}
