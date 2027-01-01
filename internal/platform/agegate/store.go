package agegate

// store.go: the records in the database of the settings, and the gate the program installs.

import (
	"errors"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"veritmo/internal/platform/store"
)

// Row is a record as the database keeps it.
type Row struct {
	SHA256   string    `gorm:"column:sha256;primaryKey;size:64"`
	Verdict  string    `gorm:"size:16"`
	Detector string    `gorm:"size:64"`
	Model    string    `gorm:"size:191"`
	At       time.Time `gorm:"column:checked_at"`
}

// TableName is the table of the records.
func (Row) TableName() string { return "age_checks" }

// RegisterStore tells a registry what the gate owns (server.DataRegistry calls it).
func RegisterStore(r *store.Registry) {
	r.AddModels(&Row{})
	r.AddMigration(&store.Migration{
		ID: "202612281400_age_checks",
		Migrate: func(tx *gorm.DB) error {
			// The struct is copied here: the migration does the same whatever the row becomes.
			type ageCheck struct {
				SHA256    string `gorm:"column:sha256;primaryKey;size:64"`
				Verdict   string `gorm:"size:16"`
				Detector  string `gorm:"size:64"`
				Model     string `gorm:"size:191"`
				CheckedAt time.Time
			}
			if tx.Migrator().HasTable("age_checks") {
				return nil
			}
			return tx.Table("age_checks").Migrator().CreateTable(&ageCheck{})
		},
		Rollback: func(tx *gorm.DB) error { return tx.Migrator().DropTable("age_checks") },
	})
}

type dbStore struct{ st *store.Store }

// NewStore is the records of an open, migrated database.
func NewStore(st *store.Store) Store { return dbStore{st} }

func (d dbStore) Get(sha string) (Record, bool, error) {
	var r Row
	err := d.st.DB.First(&r, "sha256 = ?", sha).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	return Record{SHA256: r.SHA256, Verdict: Verdict(r.Verdict), Detector: r.Detector, Model: r.Model, At: r.At}, true, nil
}

func (d dbStore) Put(r Record) error {
	row := Row{SHA256: r.SHA256, Verdict: string(r.Verdict), Detector: r.Detector, Model: r.Model, At: r.At}
	return d.st.DB.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

var installed atomic.Pointer[Gate]

// Install makes g the gate of this process. The returned function undoes it.
func Install(g *Gate) (release func()) {
	prev := installed.Swap(g)
	return func() { installed.CompareAndSwap(g, prev) }
}

// InstallIfNone is Install for a program part that must not take the place of the gate the program, or a test, already installed.
func InstallIfNone(g *Gate) (release func()) {
	if !installed.CompareAndSwap(nil, g) {
		return func() {}
	}
	return func() { installed.CompareAndSwap(g, nil) }
}

// closed is the gate of a process that installed none: it keeps what it draws in memory and lets no other file through.
var closed = &Gate{}

// Current is the gate of this process.
func Current() *Gate {
	if g := installed.Load(); g != nil {
		return g
	}
	return closed
}
