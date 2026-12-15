package usage

import (
	"log/slog"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/platform/store"
)

// RetentionDays is how long every call is kept on its own: older ones are summed by day, task, provider, model and project.
const RetentionDays = 365

// Store records the calls (and, where the build has a compressor, the compressions) and answers the queries about them. It is the llm.Recorder of the program.
type Store struct {
	db  *gorm.DB
	now func() time.Time

	mu     sync.RWMutex
	prices *Prices
}

// New makes the store over the database of the program.
func New(st *store.Store) *Store {
	s := &Store{db: st.DB, now: time.Now}
	s.prices = NewPrices(s.loadPrices())
	return s
}

func (s *Store) setPrices(p *Prices) {
	s.mu.Lock()
	s.prices = p
	s.mu.Unlock()
}

// Prices is the price table in use.
func (s *Store) Prices() *Prices {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.prices
}

// Install makes every language-model call report to the store and sums the calls older than RetentionDays. The returned function undoes it.
func Install(s *Store) (release func()) {
	llm.SetRecorder(s)
	if err := s.Compact(RetentionDays); err != nil {
		slog.Warn("usage: the old calls could not be summed", "err", err)
	}
	return func() { llm.ReleaseRecorder(s) }
}

func dayOf(t time.Time) string { return t.UTC().Format("2006-01-02") }

// costOf is the cost of a call and where it came from: the provider's own figure, else the price table for a remote model (nil when the model has no
// price), else nothing (a local model costs 0).
func (s *Store) costOf(c llm.Call) (*float64, string) {
	if c.ProviderCost != nil {
		v := *c.ProviderCost
		return &v, "provider"
	}
	if !c.Remote {
		zero := 0.0
		return &zero, "none"
	}
	if p, ok := s.priceOf(c.Model, c.ModelUsed); ok {
		v := p.Cost(c.TokensIn, c.TokensCached, c.TokensOut)
		return &v, "price_table"
	}
	return nil, "none"
}

// RecordCall keeps one call and, where the build has a compressor, the compressions that fed it (llm.Recorder). It never fails the call: a row that cannot be written is logged.
func (s *Store) RecordCall(c llm.Call, fed []llm.Compression) {
	cost, source := s.costOf(c)
	row := Row{
		Time: c.Time, Day: dayOf(c.Time), Task: c.Task, ProviderID: c.ProviderID, ProviderName: c.ProviderName, Remote: c.Remote, Model: c.Model,
		TokensIn: c.TokensIn, TokensCached: c.TokensCached, TokensOut: c.TokensOut, CharsIn: c.CharsIn, CharsOut: c.CharsOut, Estimated: c.Estimated,
		DurationMS: c.Duration.Milliseconds(), Result: c.Result, CostUSD: cost, CostSource: source, ProjectID: c.Project, JobID: c.Job, Device: c.Device, Calls: 1,
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := s.keepCompressions(tx, c, fed, &row); err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		slog.Warn("usage: a call could not be recorded", "task", c.Task, "err", err)
	}
}

// Compact sums the calls older than the given days into one row per day, task, provider, model, project, result and device, and deletes the rest. The
// compressions are kept as they are (they are small).
func (s *Store) Compact(days int) error {
	cutoff := s.now().UTC().AddDate(0, 0, -days)
	var n int64
	if err := s.db.Model(&Row{}).Where("time < ?", cutoff).Count(&n).Error; err != nil || n == 0 {
		return err
	}
	type group struct {
		Day, Task, ProviderID, ProviderName, Model, Result, CostSource, ProjectID, Device string
		Remote, Estimated                                                                 bool
		Calls, TokensIn, TokensCached, TokensOut, CharsIn, CharsOut                       int
		DurationMS                                                                        int64
		CostUSD                                                                           *float64
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var groups []group
		err := tx.Model(&Row{}).Where("time < ?", cutoff).
			Select("day, task, provider_id, provider_name, model, result, cost_source, project_id, device, remote, estimated, " +
				"SUM(calls) AS calls, SUM(tokens_in) AS tokens_in, SUM(tokens_cached) AS tokens_cached, SUM(tokens_out) AS tokens_out, " +
				"SUM(chars_in) AS chars_in, SUM(chars_out) AS chars_out, SUM(duration_ms) AS duration_ms, SUM(cost_usd) AS cost_usd").
			Group("day, task, provider_id, provider_name, model, result, cost_source, project_id, device, remote, estimated").Scan(&groups).Error
		if err != nil {
			return err
		}
		if err := tx.Where("time < ?", cutoff).Delete(&Row{}).Error; err != nil {
			return err
		}
		for _, g := range groups {
			day, err := time.Parse("2006-01-02", g.Day)
			if err != nil {
				day = cutoff
			}
			row := Row{Time: day, Day: g.Day, Task: g.Task, ProviderID: g.ProviderID, ProviderName: g.ProviderName, Remote: g.Remote, Model: g.Model,
				TokensIn: g.TokensIn, TokensCached: g.TokensCached, TokensOut: g.TokensOut, CharsIn: g.CharsIn, CharsOut: g.CharsOut, Estimated: g.Estimated,
				DurationMS: g.DurationMS, Result: g.Result, CostUSD: g.CostUSD, CostSource: g.CostSource, ProjectID: g.ProjectID, Device: g.Device, Calls: g.Calls}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// Recalculate computes again, at the prices in use, the cost of the calls whose cost came from the price table or was missing (never the ones whose
// provider said the cost). It answers how many rows changed. History is not rewritten unless this is asked for.
func (s *Store) Recalculate() (int64, error) {
	var models []string
	if err := s.db.Model(&Row{}).Where("remote = ? AND cost_source <> ?", true, "provider").Distinct().Pluck("model", &models).Error; err != nil {
		return 0, err
	}
	var changed int64
	prices := s.Prices()
	for _, m := range models {
		p, ok := prices.Find(m)
		if !ok {
			continue
		}
		cached := p.CachedInput
		if cached <= 0 {
			cached = p.Input
		}
		res := s.db.Model(&Row{}).Where("model = ? AND remote = ? AND cost_source <> ?", m, true, "provider").Updates(map[string]any{
			"cost_usd":    gorm.Expr("((tokens_in - tokens_cached) * ? + tokens_cached * ? + tokens_out * ?) / 1000000.0", p.Input, cached, p.Output),
			"cost_source": "price_table",
		})
		if res.Error != nil {
			return changed, res.Error
		}
		changed += res.RowsAffected
	}
	return changed, nil
}

// Forget deletes the calls (and the compressions) made before a day (YYYY-MM-DD). It answers how many calls it deleted.
func (s *Store) Forget(before string) (int64, error) {
	if _, err := time.Parse("2006-01-02", before); err != nil {
		return 0, err
	}
	res := s.db.Where("day < ?", before).Delete(&Row{})
	if res.Error != nil {
		return 0, res.Error
	}
	if err := s.forgetCompressions(before); err != nil {
		return res.RowsAffected, err
	}
	return res.RowsAffected, nil
}

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// priceOf finds the price of a call: of the model that answered when the provider says which (an alias like gemini-pro-latest is answered by a real
// model), else of the one asked for.
func (s *Store) priceOf(asked, answered string) (Price, bool) {
	if answered != "" {
		if p, ok := s.Prices().Find(answered); ok {
			return p, true
		}
	}
	return s.Prices().Find(asked)
}
