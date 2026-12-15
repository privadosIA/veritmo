package usage

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:embed prices.json
var shippedPrices []byte

// Price is what a model costs, in USD per million tokens.
type Price struct {
	Provider    string  `json:"provider,omitempty"`
	Model       string  `json:"model"`
	Input       float64 `json:"input"`
	CachedInput float64 `json:"cached_input,omitempty"`
	Output      float64 `json:"output"`
	AsOf        string  `json:"as_of,omitempty"`
	Source      string  `json:"source,omitempty"`
	// Until is the last day (YYYY-MM-DD) of an introductory price; from the next day Then is the price. Empty: the price does not change.
	Until string `json:"until,omitempty"`
	Then  *Price `json:"then,omitempty"`
	// Custom is true for a price the person set.
	Custom bool `json:"custom,omitempty"`
}

type shipped struct {
	AsOf   string  `json:"as_of"`
	Note   string  `json:"note"`
	Models []Price `json:"models"`
}

// Shipped is the table of prices that comes with the program, with its date.
func Shipped() (asOf, note string, prices []Price) {
	var s shipped
	if err := json.Unmarshal(shippedPrices, &s); err != nil {
		panic("usage: prices.json is not valid: " + err.Error()) // a build mistake, caught by the tests
	}
	for i := range s.Models {
		s.Models[i].AsOf = s.AsOf
	}
	return s.AsOf, s.Note, s.Models
}

// Prices is what the cost of a call is looked up in: the shipped table under the prices the person set.
type Prices struct {
	byModel map[string]Price
	now     func() time.Time
}

// NewPrices builds the table: shipped first, then the overrides (which win).
func NewPrices(overrides []Price) *Prices {
	p := &Prices{byModel: map[string]Price{}, now: time.Now}
	_, _, base := Shipped()
	for _, x := range base {
		p.byModel[strings.ToLower(x.Model)] = x
	}
	for _, x := range overrides {
		x.Custom = true
		p.byModel[strings.ToLower(x.Model)] = x
	}
	return p
}

// current is the price that applies today: an introductory price (Until) gives way to Then the day after it ends.
func (p *Prices) current(x Price) Price {
	if x.Until != "" && x.Then != nil && p.now().UTC().Format("2006-01-02") > x.Until {
		t := *x.Then
		t.Provider, t.Model, t.AsOf, t.Source, t.Custom = x.Provider, x.Model, x.AsOf, x.Source, x.Custom
		return t
	}
	return x
}

// Find returns the price of a model: its exact name, or the name of a model it is a dated version of (gpt-4.1-2025-04-14 is gpt-4.1; gpt-4.1-mini is not).
// A name behind a provider's prefix (openrouter's "openai/gpt-4.1") is looked up without it.
func (p *Prices) Find(model string) (Price, bool) {
	m := strings.ToLower(strings.TrimSpace(model))
	for _, name := range []string{m, afterSlash(m)} {
		if name == "" {
			continue
		}
		if x, ok := p.byModel[name]; ok {
			return p.current(x), true
		}
		best, found := Price{}, false
		for k, x := range p.byModel {
			if rest, ok := strings.CutPrefix(name, k+"-"); ok && startsWithDigit(rest) && len(k) > len(best.Model) {
				best, found = x, true
			}
		}
		if found {
			return p.current(best), true
		}
	}
	return Price{}, false
}

func afterSlash(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func startsWithDigit(s string) bool { return s != "" && s[0] >= '0' && s[0] <= '9' }

// Cost is what a call costs: the tokens not cached at the input price, the cached ones at the cached price (the input price when there is none) and
// the tokens written at the output price. tokensIn counts the cached tokens too.
func (x Price) Cost(tokensIn, tokensCached, tokensOut int) float64 {
	if tokensCached > tokensIn {
		tokensCached = tokensIn
	}
	cached := x.CachedInput
	if cached <= 0 {
		cached = x.Input
	}
	return (float64(tokensIn-tokensCached)*x.Input + float64(tokensCached)*cached + float64(tokensOut)*x.Output) / 1e6
}

// MaxPriceUSD is the dearest a million tokens can be set to: a typo (a price in cents) is refused rather than recorded.
const MaxPriceUSD = 10000

// Validate checks a price the person sends.
func (x Price) Validate() error {
	if strings.TrimSpace(x.Model) == "" || len(x.Model) > 191 {
		return fmt.Errorf("a price needs the model's name (up to 191 characters)")
	}
	for name, v := range map[string]float64{"input": x.Input, "cached_input": x.CachedInput, "output": x.Output} {
		if v < 0 || v > MaxPriceUSD {
			return fmt.Errorf("%s of %q is %v: USD per million tokens, from 0 to %d", name, x.Model, v, MaxPriceUSD)
		}
	}
	return nil
}

// loadPrices reads the prices the person set.
func (s *Store) loadPrices() []Price {
	var rows []PriceRow
	if err := s.db.Order("model").Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]Price, 0, len(rows))
	for _, r := range rows {
		out = append(out, Price{Provider: r.Provider, Model: r.Model, Input: r.Input, CachedInput: r.CachedInput, Output: r.Output, AsOf: r.AsOf, Source: r.Source, Custom: true})
	}
	return out
}

// Overrides are the prices the person set.
func (s *Store) Overrides() []Price { return s.loadPrices() }

// SetOverrides replaces the prices the person set. The costs already recorded do not change (see Recalculate).
func (s *Store) SetOverrides(list []Price) error {
	seen := map[string]bool{}
	for _, x := range list {
		if err := x.Validate(); err != nil {
			return err
		}
		k := strings.ToLower(strings.TrimSpace(x.Model))
		if seen[k] {
			return fmt.Errorf("the model %q is twice in the prices", x.Model)
		}
		seen[k] = true
	}
	today := time.Now().UTC().Format("2006-01-02")
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("1 = 1").Delete(&PriceRow{}).Error; err != nil {
			return err
		}
		for _, x := range list {
			asOf := x.AsOf
			if asOf == "" {
				asOf = today
			}
			row := PriceRow{Model: strings.TrimSpace(x.Model), Provider: x.Provider, Input: x.Input, CachedInput: x.CachedInput, Output: x.Output, AsOf: asOf, Source: x.Source, UpdatedAt: time.Now().UTC()}
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.setPrices(NewPrices(s.loadPrices()))
	return nil
}

// Effective lists the prices in use, sorted by model.
func (p *Prices) Effective() []Price {
	out := make([]Price, 0, len(p.byModel))
	for _, x := range p.byModel {
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Model) < strings.ToLower(out[j].Model) })
	return out
}
