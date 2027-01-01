//go:build !private

package models

import (
	"net/http"

	"veritmo/internal/server/api"
)

// GET /api/civitai/resolve: there is no Civitai lookup.
func (h *Handler) handleCivitaiResolve(w http.ResponseWriter, r *http.Request) {
	api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "Veritmo does not resolve Civitai addresses")
}
