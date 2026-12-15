package usage

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Filter says which calls a report is about. Dates are days (YYYY-MM-DD, both included); empty is no limit.
type Filter struct {
	From, To string
	Project  string
	Provider string // the id of a provider
	Remote   *bool  // true: only remote providers, false: only this machine's
	Model    string
	Task     string
	// Exclude are projects whose calls do not count (the ones a server that hides adult content does not show).
	Exclude []string
}

// Groupings a report can have.
var Groupings = []string{"day", "provider", "model", "task", "project"}

func validDay(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// Validate checks the dates.
func (f Filter) Validate() error {
	for name, v := range map[string]string{"from": f.From, "to": f.To} {
		if v != "" && !validDay(v) {
			return fmt.Errorf("%s must be a day, YYYY-MM-DD", name)
		}
	}
	if f.From != "" && f.To != "" && f.From > f.To {
		return fmt.Errorf("from is after to")
	}
	return nil
}

func (f Filter) apply(db *gorm.DB) *gorm.DB {
	if f.From != "" {
		db = db.Where("day >= ?", f.From)
	}
	if f.To != "" {
		db = db.Where("day <= ?", f.To)
	}
	if f.Project != "" {
		db = db.Where("project_id = ?", f.Project)
	}
	if f.Provider != "" {
		db = db.Where("provider_id = ?", f.Provider)
	}
	if f.Remote != nil {
		db = db.Where("remote = ?", *f.Remote)
	}
	if f.Model != "" {
		db = db.Where("model = ?", f.Model)
	}
	if f.Task != "" {
		db = db.Where("task = ?", f.Task)
	}
	if len(f.Exclude) > 0 {
		db = db.Where("project_id NOT IN ?", f.Exclude)
	}
	return db
}

// Projects lists the projects that have calls in the filter's dates.
func (s *Store) Projects(f Filter) ([]string, error) {
	f.Project, f.Exclude = "", nil
	var out []string
	err := f.apply(s.db.Model(&Row{})).Where("project_id <> ''").Distinct().Order("project_id").Pluck("project_id", &out).Error
	return out, err
}

// Totals add up calls.
type Totals struct {
	Calls        int64    `json:"calls"`
	TokensIn     int64    `json:"tokens_in"`
	TokensCached int64    `json:"tokens_cached"`
	TokensOut    int64    `json:"tokens_out"`
	DurationMS   int64    `json:"duration_ms"`
	Errors       int64    `json:"errors"`
	CostUSD      *float64 `json:"cost_usd"` // nil when no call has a cost
	// Estimated is how many calls have estimated tokens (characters / 4).
	Estimated   int64 `json:"estimated_calls"`
	RemoteCalls int64 `json:"remote_calls"`
	LocalCalls  int64 `json:"local_calls"`
}

// Group is the totals of one value of the grouping.
type Group struct {
	Key string `json:"key"`
	// Label is the name to show when it is not the key (a provider's name).
	Label string `json:"label,omitempty"`
	Totals
}

// NoPrice is a remote model whose calls have no cost for want of a price.
type NoPrice struct {
	Model      string `json:"model"`
	ProviderID string `json:"provider_id"`
	Calls      int64  `json:"calls"`
}

// CompressionTotals sum the compressions of the compressor.
type CompressionTotals struct {
	Count       int64    `json:"count"`
	CharsIn     int64    `json:"chars_in"`
	CharsOut    int64    `json:"chars_out"`
	TokensIn    int64    `json:"tokens_in"`
	TokensOut   int64    `json:"tokens_out"`
	TokensSaved int64    `json:"tokens_saved"`
	SavedPct    float64  `json:"saved_pct"`
	SavedUSD    *float64 `json:"saved_usd"`
	DurationMS  int64    `json:"duration_ms"`
}

// CompressionGroup is the compressions of one engine or one result.
type CompressionGroup struct {
	Key string `json:"key"`
	CompressionTotals
}

// CompressionReport is the part of a report about the compressions. Only the private build fills it (the public one has no compressor).
type CompressionReport struct {
	// ServiceStats is the address of the statistics of the compression service itself, which Veritmo links to and does not copy; set by the server when it is on.
	ServiceStats string `json:"service_stats,omitempty"`
	CompressionTotals
	ByEngine []CompressionGroup `json:"by_engine"`
	ByResult []CompressionGroup `json:"by_result"`
}

// Report is the answer of GET /api/usage.
type Report struct {
	From        string             `json:"from,omitempty"`
	To          string             `json:"to,omitempty"`
	Group       string             `json:"group,omitempty"`
	Totals      Totals             `json:"totals"`
	Groups      []Group            `json:"groups"`
	WithoutCost []NoPrice          `json:"without_price"`
	Compression *CompressionReport `json:"compression,omitempty"`
	// AllLocal is true when no call went to a remote provider: everything was free and only tokens and time are shown.
	AllLocal bool `json:"all_local"`
	// PricesAsOf is the date of the shipped price table.
	PricesAsOf string `json:"prices_as_of"`
}

const totalsSelect = "COALESCE(SUM(calls),0) AS calls, COALESCE(SUM(tokens_in),0) AS tokens_in, COALESCE(SUM(tokens_cached),0) AS tokens_cached, " +
	"COALESCE(SUM(tokens_out),0) AS tokens_out, COALESCE(SUM(duration_ms),0) AS duration_ms, " +
	"COALESCE(SUM(CASE WHEN result <> 'ok' THEN calls ELSE 0 END),0) AS errors, SUM(cost_usd) AS cost_usd, " +
	"COALESCE(SUM(CASE WHEN estimated THEN calls ELSE 0 END),0) AS estimated, " +
	"COALESCE(SUM(CASE WHEN remote THEN calls ELSE 0 END),0) AS remote_calls, COALESCE(SUM(CASE WHEN remote THEN 0 ELSE calls END),0) AS local_calls"

// TotalsRow is what the totals query of the report scans: the sums of a set of calls before they become Totals.
type TotalsRow struct {
	Calls, TokensIn, TokensCached, TokensOut, DurationMS, Errors, Estimated, RemoteCalls, LocalCalls int64
	CostUSD                                                                                          *float64
}

func (r TotalsRow) totals() Totals {
	return Totals{Calls: r.Calls, TokensIn: r.TokensIn, TokensCached: r.TokensCached, TokensOut: r.TokensOut, DurationMS: r.DurationMS, Errors: r.Errors,
		CostUSD: r.CostUSD, Estimated: r.Estimated, RemoteCalls: r.RemoteCalls, LocalCalls: r.LocalCalls}
}

// Report answers what the calls that pass the filter add up to, grouped by one of Groupings ("" for none).
func (s *Store) Report(f Filter, group string) (Report, error) {
	if err := f.Validate(); err != nil {
		return Report{}, err
	}
	column := ""
	switch group {
	case "":
	case "day":
		column = "day"
	case "provider":
		column = "provider_id"
	case "model":
		column = "model"
	case "task":
		column = "task"
	case "project":
		column = "project_id"
	default:
		return Report{}, fmt.Errorf("group must be one of %s", strings.Join(Groupings, ", "))
	}
	asOf, _, _ := Shipped()
	rep := Report{From: f.From, To: f.To, Group: group, Groups: []Group{}, WithoutCost: []NoPrice{}, PricesAsOf: asOf}

	var t TotalsRow
	if err := f.apply(s.db.Model(&Row{})).Select(totalsSelect).Scan(&t).Error; err != nil {
		return rep, err
	}
	rep.Totals = t.totals()
	rep.AllLocal = rep.Totals.RemoteCalls == 0

	if column != "" {
		var rows []struct {
			GroupKey, GroupLabel string
			TotalsRow
		}
		sel := column + " AS group_key, "
		if column == "provider_id" {
			sel += "MAX(provider_name) AS group_label, "
		} else {
			sel += "'' AS group_label, "
		}
		order := "calls DESC"
		if column == "day" {
			order = "group_key ASC"
		}
		if err := f.apply(s.db.Model(&Row{})).Select(sel + totalsSelect).Group(column).Order(order).Scan(&rows).Error; err != nil {
			return rep, err
		}
		for _, r := range rows {
			label := r.GroupLabel
			if label == r.GroupKey {
				label = ""
			}
			rep.Groups = append(rep.Groups, Group{Key: r.GroupKey, Label: label, Totals: r.totals()})
		}
	}

	var np []NoPrice
	err := f.apply(s.db.Model(&Row{})).Where("remote = ? AND cost_usd IS NULL", true).
		Select("model, provider_id, SUM(calls) AS calls").Group("model, provider_id").Order("calls DESC").Scan(&np).Error
	if err != nil {
		return rep, err
	}
	if np != nil {
		rep.WithoutCost = np
	}

	if err := s.fillCompression(&rep, f); err != nil {
		return rep, err
	}
	return rep, nil
}

// CSVHeader is the first row of the export.
var CSVHeader = []string{"time", "task", "provider", "provider_name", "remote", "model", "tokens_in", "tokens_cached", "tokens_out", "estimated", "duration_ms",
	"result", "cost_usd", "cost_source", "project", "job", "device", "calls"}

// csvSafe keeps a spreadsheet from running a cell: a text that starts with a formula character gets a quote in front.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ExportCSV writes one row per call that passes the filter, oldest first, with no text of any prompt or answer.
func (s *Store) ExportCSV(w io.Writer, f Filter) error {
	if err := f.Validate(); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(CSVHeader); err != nil {
		return err
	}
	var rows []Row
	if err := f.apply(s.db.Model(&Row{})).Order("time ASC, id ASC").FindInBatches(&rows, 500, func(tx *gorm.DB, _ int) error {
		for _, r := range rows {
			cost := ""
			if r.CostUSD != nil {
				cost = strconv.FormatFloat(*r.CostUSD, 'f', -1, 64)
			}
			rec := []string{r.Time.UTC().Format(time.RFC3339), csvSafe(r.Task), csvSafe(r.ProviderID), csvSafe(r.ProviderName), strconv.FormatBool(r.Remote), csvSafe(r.Model),
				strconv.Itoa(r.TokensIn), strconv.Itoa(r.TokensCached), strconv.Itoa(r.TokensOut), strconv.FormatBool(r.Estimated), strconv.FormatInt(r.DurationMS, 10),
				r.Result, cost, r.CostSource, csvSafe(r.ProjectID), csvSafe(r.JobID), r.Device, strconv.Itoa(r.Calls)}
			if err := cw.Write(rec); err != nil {
				return err
			}
		}
		return nil
	}).Error; err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}
