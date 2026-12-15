package workspace

import (
	"net/http"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
	"veritmo/internal/server/api"
)

// GET /api/machine?device=auto|cpu|gpu:N
//
// What the computer is and what Veritmo can do with it, feature by feature: the same report as `veritmo machine --json`. Without a device it is the
// one the install the server runs in was made for (its record), and automatic when there is none; a device asked for always wins.
func (h *Handler) handleMachine(w http.ResponseWriter, r *http.Request) {
	table, err := capability.Load()
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	detect := machine.Detect
	if h.Overrides.Machine != nil {
		detect = h.Overrides.Machine
	}
	device, prefer := r.URL.Query().Get("device"), ""
	if device == "" { // no device asked for: the one this install was made for, and automatic when there is no record
		device, prefer = recordedDevice()
	}
	rep, err := capability.BuildReportFor(table, detect(r.Context()), device, prefer)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, rep)
}
