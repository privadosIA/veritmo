package server

// core_usage.go: the usage and costs of the language models (change add-usage-costs): what the routes about a project tell the meter and, in the
// next file part, the API that reads it.

import (
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/assistant/usage"
	"veritmo/internal/platform/store"
	"veritmo/internal/server/api"
)

// tagUsage makes the language-model calls a route makes count for the project it is about: `/api/projects/{id}/…` and the piece of music motion
// `/api/music-motion/pieces/{id}/…` (a piece is rendered as the project of the same id).
func tagUsage(pattern string, h http.HandlerFunc) http.HandlerFunc {
	_, path, _ := strings.Cut(pattern, " ")
	if !strings.HasPrefix(path, "/api/projects/{id}") && !strings.HasPrefix(path, "/api/music-motion/pieces/{id}") {
		return h
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue("id"); id != "" {
			r = r.WithContext(llm.WithUsage(r.Context(), id, ""))
		}
		h(w, r)
	}
}

// usageFilter reads the filters of GET /api/usage and of the export. It answers the 400 itself and reports whether the filter is good. A server that
// hides adult content leaves out the calls of the projects it hides: it never names them.
func (s *Server) usageFilter(w http.ResponseWriter, r *http.Request) (usage.Filter, bool) {
	q := r.URL.Query()
	f := usage.Filter{From: q.Get("from"), To: q.Get("to"), Project: q.Get("project"), Provider: q.Get("provider"), Model: q.Get("model"), Task: q.Get("task")}
	switch v := q.Get("remote"); v {
	case "":
	case "true", "false":
		b := v == "true"
		f.Remote = &b
	default:
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, `remote must be "true" or "false"`)
		return f, false
	}
	if err := f.Validate(); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return f, false
	}
	if s.content != ContentAll {
		projects, err := s.usage.Projects(f)
		if err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return f, false
		}
		for _, p := range projects {
			if !s.runProjectVisible(p) {
				f.Exclude = append(f.Exclude, p)
			}
		}
	}
	return f, true
}

// GET /api/usage?from&to&project&provider&remote&model&task&group=day|provider|model|task|project -> usage.Report: what the calls to the language models
// add up to (calls, tokens, time, errors, cost), the groups, the remote models with no price and, where the build has a compressor, what it saved.
func (s *Server) handleUsageGet(w http.ResponseWriter, r *http.Request) {
	f, ok := s.usageFilter(w, r)
	if !ok {
		return
	}
	rep, err := s.usage.Report(f, r.URL.Query().Get("group"))
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	decorateUsage(&rep)
	api.WriteJSON(w, http.StatusOK, rep)
}

// GET /api/usage/export.csv with the same filters: one row per call, no text of any prompt or answer.
func (s *Server) handleUsageExport(w http.ResponseWriter, r *http.Request) {
	f, ok := s.usageFilter(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage.csv"`)
	if err := s.usage.ExportCSV(w, f); err != nil {
		slog.Warn("usage export failed", "err", err)
	}
}

// usagePricesView is what GET and PUT /api/usage/prices answer.
type usagePricesView struct {
	// AsOf and Note are the date and the warning of the table that ships with the program.
	AsOf string `json:"as_of"`
	Note string `json:"note,omitempty"`
	// Defaults is the shipped table, Overrides what the person set and Effective what is used (the overrides win).
	Defaults  []usage.Price `json:"defaults"`
	Overrides []usage.Price `json:"overrides"`
	Effective []usage.Price `json:"effective"`
}

func (s *Server) usagePrices() usagePricesView {
	asOf, note, defaults := usage.Shipped()
	over := s.usage.Overrides()
	if over == nil {
		over = []usage.Price{}
	}
	return usagePricesView{AsOf: asOf, Note: note, Defaults: defaults, Overrides: over, Effective: s.usage.Prices().Effective()}
}

// pricesListSpec says what the table of prices can be sorted by (the table is searched in the model and the provider).
var pricesListSpec = store.ListSpec{Sortable: map[string]string{"model": "model", "provider": "provider"}, Default: "model"}

// GET /api/usage/prices[?limit=&offset=&sort=&q=] -> usagePricesView.
//
// Without parameters it answers the whole view, as it always did. With any of them `effective` is a page of the table in use (X-Total-Count and Link say
// where the others are), searched with `q` in the model and the provider and sorted by `model` (the default) or `provider`; the shipped table
// `defaults` is not repeated (it comes with no parameters), and `overrides`, which are the person's, come whole.
func (s *Server) handleUsagePricesGet(w http.ResponseWriter, r *http.Request) {
	params, err := store.ParseList(r, pricesListSpec)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	view := s.usagePrices()
	if !params.Paged {
		api.WriteJSON(w, http.StatusOK, view)
		return
	}
	all := append([]usage.Price(nil), view.Effective...) // a copy: it is sorted
	if q := strings.ToLower(params.Q); q != "" {
		kept := make([]usage.Price, 0, len(all))
		for _, p := range all {
			if strings.Contains(strings.ToLower(p.Model), q) || strings.Contains(strings.ToLower(p.Provider), q) {
				kept = append(kept, p)
			}
		}
		all = kept
	}
	name, desc := params.Sort, params.Desc
	if name == "" {
		name, desc = "model", false
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i].Model, all[j].Model
		if name == "provider" {
			a, b = all[i].Provider+"\x00"+all[i].Model, all[j].Provider+"\x00"+all[j].Model
		}
		if desc {
			return a > b
		}
		return a < b
	})
	view.Defaults = []usage.Price{}
	view.Effective = store.Slice(all, params)
	store.WriteListHeaders(w, r, int64(len(all)), params)
	api.WriteJSON(w, http.StatusOK, view)
}

// usagePricesRequest is the body of PUT /api/usage/prices.
type usagePricesRequest struct {
	// Prices replaces the prices the person set (USD per million tokens); an empty list goes back to the shipped table.
	Prices []usage.Price `json:"prices"`
}

// PUT /api/usage/prices {prices: [{model, input, cached_input?, output, provider?, source?}]}: replaces the prices the person set. The calls already
// recorded keep their cost (POST /api/usage/recalculate changes it on purpose). 400 for a price that is not valid; nothing changes then.
func (s *Server) handleUsagePricesPut(w http.ResponseWriter, r *http.Request) {
	var req usagePricesRequest
	if !api.DecodeJSONLimited(w, r, &req, 1<<20) {
		return
	}
	if err := s.usage.SetOverrides(req.Prices); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, s.usagePrices())
}

// POST /api/usage/recalculate -> {recalculated}: computes again, at the prices in use, the cost of the remote calls whose cost came from the price table
// or was missing (never one the provider reported).
func (s *Server) handleUsageRecalculate(w http.ResponseWriter, r *http.Request) {
	n, err := s.usage.Recalculate()
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]int64{"recalculated": n})
}

// DELETE /api/usage?before=YYYY-MM-DD -> {deleted}: forgets the calls and the compressions made before that day (the day itself stays).
func (s *Server) handleUsageForget(w http.ResponseWriter, r *http.Request) {
	before := r.URL.Query().Get("before")
	if before == "" {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "before is needed: the day (YYYY-MM-DD) before which everything is forgotten")
		return
	}
	n, err := s.usage.Forget(before)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "before must be a day, YYYY-MM-DD")
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]int64{"deleted": n})
}
