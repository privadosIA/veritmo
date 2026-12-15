// Package usage keeps what the calls to the language models cost and how long they took (counts only, never a prompt or an answer), prices the remote
// ones from a dated table the person can edit, and answers the reports of GET /api/usage. Where the build has a compressor it keeps its compressions too.
package usage

// models.go: the tables of the usage (change add-usage-costs): the calls to the language models, the compressions (where the build has a compressor) and the prices the
// person set. No row has a prompt or an answer: only counts.

import (
	"time"

	"gorm.io/gorm"

	"veritmo/internal/platform/store"
)

// Row is one call (or, once old, the sum of the calls of a day: Calls says how many).
type Row struct {
	ID           int64     `gorm:"primaryKey;autoIncrement"`
	Time         time.Time `gorm:"index"`
	Day          string    `gorm:"size:10;index"`
	Task         string    `gorm:"size:64;index"`
	ProviderID   string    `gorm:"size:64;index"`
	ProviderName string    `gorm:"size:255"`
	Remote       bool
	Model        string `gorm:"size:191;index"`
	TokensIn     int
	TokensCached int
	TokensOut    int
	CharsIn      int
	CharsOut     int
	Estimated    bool
	DurationMS   int64
	Result       string   `gorm:"size:16"`
	CostUSD      *float64 // nil: a remote model without a price
	CostSource   string   `gorm:"size:16"` // price_table | provider | none
	ProjectID    string   `gorm:"size:191;index"`
	JobID        string   `gorm:"size:64"`
	Device       string   `gorm:"size:8"`
	// CompressionID is the compression that fed the call.
	CompressionID *int64
	Calls         int `gorm:"default:1"`
}

// TableName is the table of the calls.
func (Row) TableName() string { return "llm_usage" }

// PriceRow is a price the person set (it wins over the shipped table).
type PriceRow struct {
	Model       string `gorm:"primaryKey;size:191"`
	Provider    string `gorm:"size:64"`
	Input       float64
	CachedInput float64
	Output      float64
	AsOf        string `gorm:"size:10"`
	Source      string `gorm:"size:255"`
	UpdatedAt   time.Time
}

// TableName is the table of the prices set by the person.
func (PriceRow) TableName() string { return "llm_prices" }

// RegisterStore tells a registry what the usage owns (server.DataRegistry calls it).
func RegisterStore(r *store.Registry) {
	r.AddModels(&Row{}, &PriceRow{})
	r.AddMigration(usageMigration())
	registerCompression(r)
}

func usageMigration() *store.Migration {
	return &store.Migration{
		ID: "202612121000_llm_usage",
		Migrate: func(tx *gorm.DB) error {
			// The structs are copied here: the migration must do the same whatever the rows become.
			type llmUsage struct {
				ID            int64     `gorm:"primaryKey;autoIncrement"`
				Time          time.Time `gorm:"index"`
				Day           string    `gorm:"size:10;index"`
				Task          string    `gorm:"size:64;index"`
				ProviderID    string    `gorm:"size:64;index"`
				ProviderName  string    `gorm:"size:255"`
				Remote        bool
				Model         string `gorm:"size:191;index"`
				TokensIn      int
				TokensCached  int
				TokensOut     int
				CharsIn       int
				CharsOut      int
				Estimated     bool
				DurationMS    int64
				Result        string `gorm:"size:16"`
				CostUSD       *float64
				CostSource    string `gorm:"size:16"`
				ProjectID     string `gorm:"size:191;index"`
				JobID         string `gorm:"size:64"`
				Device        string `gorm:"size:8"`
				CompressionID *int64
				Calls         int `gorm:"default:1"`
			}
			type llmPrice struct {
				Model       string `gorm:"primaryKey;size:191"`
				Provider    string `gorm:"size:64"`
				Input       float64
				CachedInput float64
				Output      float64
				AsOf        string `gorm:"size:10"`
				Source      string `gorm:"size:255"`
				UpdatedAt   time.Time
			}
			m := tx.Migrator()
			for table, model := range map[string]any{"llm_usage": &llmUsage{}, "llm_prices": &llmPrice{}} {
				if !m.HasTable(table) {
					if err := tx.Table(table).Migrator().CreateTable(model); err != nil {
						return err
					}
				}
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			for _, t := range []string{"llm_prices", "llm_usage"} {
				if err := tx.Migrator().DropTable(t); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
