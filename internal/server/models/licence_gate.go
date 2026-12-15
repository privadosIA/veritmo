package models

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"veritmo/internal/platform/licence"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
)

// ReasonLicenceAcceptanceRequired means a catalog entry under a licence that needs the person's explicit acceptance was asked for without it. It is the
// reason the 3D engines give too.
const ReasonLicenceAcceptanceRequired = "licence_acceptance_required"

// licenceGate refuses a catalog entry whose licence needs an explicit acceptance (modelcat.Entry.LicenceID) unless the request carries it
// (accept_licence: the licence's id), and records the acceptance when it does. A confirmation alone is not enough, and the server never accepts for anyone.
// It runs before anything is downloaded, so a refused request leaves no file behind.
func (h *Handler) licenceGate(req downloadRequest) *dlError {
	if req.ID == "" {
		return nil
	}
	entry, ok := h.findCatalog(req.ID)
	if !ok || entry.LicenceID == "" {
		return nil
	}
	id := entry.LicenceID
	if strings.TrimSpace(req.AcceptLicence) != id {
		name, url, summary := entry.License, "", ""
		if entry.Licence != nil {
			name, url, summary = entry.Licence.Name, entry.Licence.URL, entry.Licence.Summary
			if entry.Licence.Territory != "" { // a licence that limits where it applies is accepted whole: the territory, its policy and how to ask for a licence
				summary += " " + entry.Licence.Territory
			}
			if entry.Licence.Policy != "" {
				summary += " " + entry.Licence.Policy
			}
			if entry.Licence.Request != "" {
				summary += " " + entry.Licence.Request
			}
		}
		return &dlError{status: http.StatusBadRequest, code: ReasonLicenceAcceptanceRequired,
			msg: fmt.Sprintf("%s is under the %s (%s): %s Read it and, if the person agrees, send accept_licence: %q with the request. The server never accepts a licence for anyone.",
				entry.Name, name, url, summary, id)}
	}
	if err := settings.AcceptLicence(id, req.Client); err != nil {
		return &dlError{status: http.StatusInternalServerError, code: api.CodeInternal, msg: fmt.Sprintf("cannot record the acceptance: %v", err)}
	}
	return nil
}

// licenceIDKnown says whether an id is one the catalog asks the person to accept (the licence of an entry) or one of the licences with terms of their own.
func (h *Handler) licenceIDKnown(id string) bool {
	if _, ok := licence.Known(id); ok {
		return true
	}
	for _, e := range h.host.Catalog() {
		if e.LicenceID == id {
			return true
		}
	}
	return false
}

// POST /api/licences/{id}/accept {accept_licence, client?} records the acceptance of a licence without installing anything: for a model that is already on
// disk, whose licence was never accepted here (a file that carries a recipe names it). As in a download, the body must carry the licence's id as
// accept_licence: a client sends it only after the person read the licence, and the server never accepts for anyone. Repeating it keeps the first record.
func (h *Handler) handleLicenceAccept(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		AcceptLicence string `json:"accept_licence"`
		Client        string `json:"client"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if !h.licenceIDKnown(id) {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("licence %q is not one this server asks to accept", id))
		return
	}
	if strings.TrimSpace(req.AcceptLicence) != id {
		api.WriteJSON(w, http.StatusBadRequest, api.APIError{Error: api.APIErrorBody{Code: api.CodeInvalid, Reason: ReasonLicenceAcceptanceRequired,
			Message: fmt.Sprintf("send accept_licence: %q after the person read the licence. The server never accepts a licence for anyone.", id)}})
		return
	}
	if err := settings.AcceptLicence(id, req.Client); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot record the acceptance: %v", err))
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"licence": map[string]any{"id": id, "accepted": true, "acceptance": settings.Load().LicenceAcceptances[id]}})
}
