package server

// core_app.go: what the desktop app needs from the server it starts as a child process (openspec add-desktop-app): to ask whether something is running before it
// closes its window, and to ask the server to stop in an orderly way. Both are for the person at this machine.

import (
	"net/http"
	"strconv"
	"time"

	"veritmo/internal/server/api"
	"veritmo/internal/setup"
)

// handleBusy is GET /api/busy: whether a run is queued or active, or `veritmo setup` is installing in this folder, so that an app that is closing can ask
// before it stops them.
func (s *Server) handleBusy(w http.ResponseWriter, r *http.Request) {
	what, busy := s.workspace.AnyBusy()
	if s.installSeams.busy != nil {
		what, busy = s.installSeams.busy()
	}
	out := map[string]any{"busy": busy, "what": what}
	if !busy {
		activeIn := setup.ActiveIn
		if s.installSeams.activeIn != nil {
			activeIn = s.installSeams.activeIn
		}
		if a, ok := activeIn(s.installDir()); ok {
			out["busy"], out["what"] = true, "install (pid "+strconv.Itoa(a.PID)+")"
		}
	}
	api.WriteJSON(w, http.StatusOK, out)
}

// handleShutdown is POST /api/shutdown: the server ends in an orderly way after it has answered (the active run is recorded as interrupted, as with a signal).
// Only from this machine and only with an access token: the app starts the server with one made for the session, and a server without a token could be
// stopped by any program of the machine.
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if !s.auth.enabled || !isLocalRequest(r) {
		api.WriteError(w, http.StatusForbidden, api.CodeForbidden, "the server is stopped from this machine and with its access token")
		return
	}
	if s.cfg.Stop == nil {
		api.WriteError(w, http.StatusConflict, "unsupported", "this server was not started by `veritmo serve`, so it cannot stop itself")
		return
	}
	api.WriteJSON(w, http.StatusAccepted, map[string]any{"state": "stopping"})
	go func() { // after the answer is out
		time.Sleep(300 * time.Millisecond)
		s.cfg.Stop()
	}()
}
