package workspace

// modelhashes.go: the table of content hashes of the installed model files (see package modelindex) and what the import of a file does with it: a model a
// picture names is found among the installed ones by name and by hash (change import-every-generator, design D6).

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/store"
	"veritmo/internal/project/comfyimport"
	"veritmo/internal/project/installplan"
	"veritmo/internal/project/modelindex"
	"veritmo/internal/project/recipeimport"
)

// How often the index looks for new or changed model files, and how long it trusts a pass before a search that found nothing makes another.
const (
	modelIndexEvery = 10 * time.Minute
	modelIndexStale = time.Minute
)

// modelHashesMigration creates the table model_hashes.
func modelHashesMigration() *store.Migration {
	return &store.Migration{
		ID: "202612161200_model_hashes",
		Migrate: func(tx *gorm.DB) error {
			if tx.Migrator().HasTable("model_hashes") {
				return nil
			}
			return tx.Table("model_hashes").Migrator().CreateTable(&modelindex.Row{})
		},
		Rollback: func(tx *gorm.DB) error { return tx.Migrator().DropTable("model_hashes") },
	}
}

// modelHashStore keeps the rows of the index in the database.
type modelHashStore struct{ db *gorm.DB }

func (s modelHashStore) Load() ([]modelindex.Row, error) {
	var rows []modelindex.Row
	return rows, s.db.Find(&rows).Error
}

func (s modelHashStore) Save(r modelindex.Row) error {
	return s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&r).Error
}

func (s modelHashStore) Delete(path string) error {
	return s.db.Where("path = ?", path).Delete(&modelindex.Row{}).Error
}

// modelIdx is the index of this server's models folder, started on first use and kept up to date in the background until the server stops.
func (h *Handler) modelIdx() *modelindex.Index {
	h.idxOnce.Do(func() {
		var st modelindex.Store
		if h.cfg.Store != nil {
			st = modelHashStore{db: h.cfg.Store.DB}
		}
		h.idx = modelindex.New(filepath.Join(h.host.AssetsRoot(), "models"), st, installplan.SafeFormat)
		go h.idx.Run(h.rm.rootCtx, modelIndexEvery)
	})
	return h.idx
}

// findByHash finds an installed model by a hash (the SHA-256, or a prefix of 8 or more characters). Until the first pass of the index has finished it reads the
// files itself, as before; afterwards a search that finds nothing makes a pass of its own when the last one is old.
func (h *Handler) findByHash(sha string) (string, bool) {
	idx := h.modelIdx()
	if !idx.Ready() {
		return (&hashIndex{root: filepath.Join(h.host.AssetsRoot(), "models")}).find(sha)
	}
	if name, ok := idx.FindHash(sha); ok {
		return name, true
	}
	if idx.Stale(modelIndexStale) {
		ctx, cancel := context.WithTimeout(h.rm.rootCtx, 30*time.Second)
		defer cancel()
		if idx.Refresh(ctx) == nil {
			return idx.FindHash(sha)
		}
	}
	return "", false
}

// modelMatcher is how an opened file's models are found among the installed ones: by name, then by SHA-256, AutoV2 and a shorter hash.
func (h *Handler) modelMatcher() recipeimport.Matcher {
	return func(ref comfyimport.ModelRef) (string, string, bool) {
		idx := h.modelIdx()
		if name, ok := idx.FindName(ref.File); ok {
			return name, "name", true
		}
		if !idx.Ready() { // the first pass is still hashing: a name is found by looking at the folder
			if rel, ok := modelindex.Locate(filepath.Join(h.host.AssetsRoot(), "models"), ref.File, installplan.SafeFormat); ok {
				return filepath.Base(rel), "name", true
			}
		}
		for _, c := range []struct{ how, hash string }{{"sha256", ref.SHA256}, {"autov2", ref.AutoV2}, {"short_hash", ref.ShortHash}} {
			if c.hash == "" {
				continue
			}
			if name, ok := h.findByHash(strings.ToLower(c.hash)); ok {
				return name, c.how, true
			}
		}
		return "", "", false
	}
}

// civitaiDownloads says whether this edition offers the download of a model from its Civitai version id.
func civitaiDownloads() bool { return edition.CivitaiEnabled() }
