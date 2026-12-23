package workspace

// projectstore.go: the projects in the database (change move-projects-to-database). A project is a row with its definition (the text of its
// scenes.yaml, byte for byte) and what the listings say about it, derived from the text every time it is saved; the versions of the definition,
// the pages of its motion scenes and the records of the calls of the generation API are rows too. The folder of a project keeps its sources, its
// tmp/ and out/ and the working copy of the definition, which Materialize writes before a run and Ingest takes back (see projectsync.go).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"veritmo/internal/platform/store"
	"veritmo/internal/project/config"
	"veritmo/internal/video/motion"
)

// KeepVersions is how many versions of a definition a project keeps.
const KeepVersions = 20

// The kinds a project can be (the column kind): an ordinary project, the four the programs make for themselves.
const (
	kindProject   = "project"
	kindAnimation = "animation"
)

// ErrProjectExists is a project that already is in the database; ErrNoProject one that is not; ErrNoVersion a version that is not.
var (
	ErrProjectExists = errors.New("the project already exists")
	ErrNoProject     = errors.New("the project does not exist")
	ErrNoVersion     = errors.New("the version does not exist")
)

// ProjectRow is a project as the database keeps it.
type ProjectRow struct {
	ID     string `gorm:"primaryKey;size:191"`
	Name   string `gorm:"size:255"`
	Mode   string `gorm:"size:16;index"`
	Kind   string `gorm:"size:16;index"`
	Client string `gorm:"size:64;index"`
	// SongProject, SongTrack and SongVariant are the song the project was made from (config.SongSource); empty when it was not made from one.
	SongProject string `gorm:"size:191;index:idx_project_song,priority:1"`
	SongTrack   string `gorm:"size:191;index:idx_project_song,priority:2"`
	SongVariant int
	// HasStory says that the project has the story of a film (story/story.json in its folder): it is what makes the listings answer the kind `story`.
	// It is derived from the folder (SyncStory), never written by a person, and a save of the definition leaves it as it is.
	HasStory   bool `gorm:"index:idx_project_has_story"`
	Adult      *bool
	SceneCount int
	TrackCount int
	Valid      bool
	Error      store.Text
	// SizeBytes is what the disk held for the project when it was last measured; nil before the first measure.
	SizeBytes *int64
	// CacheBytes is what the cache of the project (cache/ and tmp/) took when it was last measured, with the size; nil before the first measure.
	CacheBytes    *int64
	DefinitionSHA string `gorm:"size:64"`
	// CreatedAt and UpdatedAt are always set here, in UTC: the database must not stamp them in the local zone (a text column of mixed zones does not sort).
	CreatedAt  time.Time `gorm:"autoCreateTime:false"`
	UpdatedAt  time.Time `gorm:"index;autoUpdateTime:false"`
	Definition store.Text
}

// TableName is the table of the projects.
func (ProjectRow) TableName() string { return "projects" }

// ProjectVersion is a definition a save replaced.
type ProjectVersion struct {
	ID        uint   `gorm:"primaryKey;autoIncrement"`
	ProjectID string `gorm:"size:191;uniqueIndex:idx_project_version,priority:1"`
	// Version is the number of the version inside its project, from 1.
	Version    int    `gorm:"uniqueIndex:idx_project_version,priority:2"`
	Reason     string `gorm:"size:64"`
	Bytes      int
	CreatedAt  time.Time `gorm:"autoCreateTime:false"`
	Definition store.Text
}

// TableName is the table of the versions.
func (ProjectVersion) TableName() string { return "project_versions" }

// ProjectPage is the page of a motion scene (or of its overlay) and its provenance.
type ProjectPage struct {
	ProjectID string    `gorm:"primaryKey;size:191"`
	Scene     string    `gorm:"primaryKey;size:191"`
	Overlay   bool      `gorm:"primaryKey"`
	SHA       string    `gorm:"size:64"`
	UpdatedAt time.Time `gorm:"autoUpdateTime:false"`
	HTML      store.Text
	Meta      store.Text // motion.Meta as JSON; empty for a page with no provenance file
}

// TableName is the table of the pages.
func (ProjectPage) TableName() string { return "project_pages" }

// ManagedRow is the record of a call of the generation API (generation.json).
type ManagedRow struct {
	ID     string `gorm:"primaryKey;size:191"`
	Kind   string `gorm:"size:16;index"`
	RunID  string `gorm:"size:64"`
	Client string `gorm:"size:64;index"`
	// Label is what a person reads of the request (its prompt or its instruction, cut), which a list searches with `q`.
	Label     string    `gorm:"size:255"`
	CreatedAt time.Time `gorm:"index"`
	Doc       store.Text
}

// TableName is the table of the records.
func (ManagedRow) TableName() string { return "managed_records" }

// managedLabelColumn is the column the label migration adds: its own type, so the migration does the same whatever the rows become.
type managedLabelColumn struct {
	Label string `gorm:"size:255"`
}

// TableName is the table of the records.
func (managedLabelColumn) TableName() string { return "managed_records" }

// labelOfRequest is what a person reads of a request: the prompt of a generation or the instruction of an edit, on one line and cut.
func labelOfRequest(raw json.RawMessage) string {
	var req struct {
		Prompt      string `json:"prompt"`
		Instruction string `json:"instruction"`
		Text        string `json:"text"`
	}
	_ = json.Unmarshal(raw, &req)
	text := req.Prompt
	for _, alt := range []string{req.Instruction, req.Text} {
		if strings.TrimSpace(text) == "" {
			text = alt
		}
	}
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > 255 {
		text = string(r[:255])
	}
	return text
}

// managedLabelMigration adds the label of a record and fills it from the request each record keeps.
func managedLabelMigration() *store.Migration {
	return &store.Migration{
		ID: "202612131020_managed_records_label",
		Migrate: func(tx *gorm.DB) error {
			if !tx.Migrator().HasColumn("managed_records", "label") {
				if err := tx.Migrator().AddColumn(&managedLabelColumn{}, "Label"); err != nil {
					return err
				}
			}
			var rows []struct {
				ID  string
				Doc store.Text
			}
			if err := tx.Table("managed_records").Select("id", "doc").Find(&rows).Error; err != nil {
				return err
			}
			for _, r := range rows {
				var info ManagedInfo
				if json.Unmarshal([]byte(r.Doc), &info) != nil {
					continue
				}
				if err := tx.Table("managed_records").Where("id = ?", r.ID).Update("label", labelOfRequest(info.Request)).Error; err != nil {
					return err
				}
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			if !tx.Migrator().HasColumn("managed_records", "label") {
				return nil
			}
			return tx.Migrator().DropColumn(&managedLabelColumn{}, "Label")
		},
	}
}

func projectsMigration() *store.Migration {
	return &store.Migration{
		ID: "202611192000_projects",
		Migrate: func(tx *gorm.DB) error {
			type projectRow struct {
				ID            string `gorm:"primaryKey;size:191"`
				Name          string `gorm:"size:255"`
				Mode          string `gorm:"size:16;index"`
				Kind          string `gorm:"size:16;index"`
				Client        string `gorm:"size:64;index"`
				Adult         *bool
				SceneCount    int
				TrackCount    int
				Valid         bool
				Error         store.Text
				SizeBytes     *int64
				DefinitionSHA string `gorm:"size:64"`
				CreatedAt     time.Time
				UpdatedAt     time.Time `gorm:"index"`
				Definition    store.Text
			}
			type projectVersion struct {
				ID         uint   `gorm:"primaryKey;autoIncrement"`
				ProjectID  string `gorm:"size:191;uniqueIndex:idx_project_version,priority:1"`
				Version    int    `gorm:"uniqueIndex:idx_project_version,priority:2"`
				Reason     string `gorm:"size:16"`
				Bytes      int
				CreatedAt  time.Time
				Definition store.Text
			}
			type projectPage struct {
				ProjectID string `gorm:"primaryKey;size:191"`
				Scene     string `gorm:"primaryKey;size:191"`
				Overlay   bool   `gorm:"primaryKey"`
				SHA       string `gorm:"size:64"`
				UpdatedAt time.Time
				HTML      store.Text
				Meta      store.Text
			}
			for table, model := range map[string]any{"projects": &projectRow{}, "project_versions": &projectVersion{}, "project_pages": &projectPage{}} {
				if tx.Migrator().HasTable(table) {
					continue
				}
				if err := tx.Table(table).Migrator().CreateTable(model); err != nil {
					return err
				}
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			for _, t := range []string{"project_pages", "project_versions", "projects"} {
				if err := tx.Migrator().DropTable(t); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// projectSongMigration adds the columns that say which song a project was made from (no project made before had one to fill in).
func projectSongMigration() *store.Migration {
	return &store.Migration{
		ID: "202612141200_projects_song_source",
		Migrate: func(tx *gorm.DB) error {
			m := tx.Migrator()
			for _, col := range []string{"SongProject", "SongTrack", "SongVariant"} {
				if !m.HasColumn(&projectSongColumns{}, col) {
					if err := m.AddColumn(&projectSongColumns{}, col); err != nil {
						return err
					}
				}
			}
			if !m.HasIndex(&projectSongColumns{}, "idx_project_song") {
				return m.CreateIndex(&projectSongColumns{}, "idx_project_song")
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			m := tx.Migrator()
			if m.HasIndex(&projectSongColumns{}, "idx_project_song") {
				if err := m.DropIndex(&projectSongColumns{}, "idx_project_song"); err != nil {
					return err
				}
			}
			for _, col := range []string{"SongProject", "SongTrack", "SongVariant"} {
				if m.HasColumn(&projectSongColumns{}, col) {
					if err := m.DropColumn(&projectSongColumns{}, col); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
}

// projectSongColumns are the columns projectSongMigration adds to the table of the projects.
type projectSongColumns struct {
	SongProject string `gorm:"size:191;index:idx_project_song,priority:1"`
	SongTrack   string `gorm:"size:191;index:idx_project_song,priority:2"`
	SongVariant int
}

func (projectSongColumns) TableName() string { return "projects" }

// projectVersionReasonMigration widens the reason of a version of a definition from 16 to 64 characters: the reasons the routes give ("song part removed") are longer
// than 16 and MariaDB refused them.
func projectVersionReasonMigration() *store.Migration {
	return &store.Migration{
		ID: "202612211200_project_versions_reason_64",
		Migrate: func(tx *gorm.DB) error {
			if err := tx.Migrator().AlterColumn(&projectVersionReason64{}, "Reason"); err != nil {
				return err
			}
			return keepVersionIndex(tx)
		},
		Rollback: func(tx *gorm.DB) error {
			// what does not fit again is cut, so the narrower column takes the rows
			if err := tx.Exec("UPDATE project_versions SET reason = SUBSTR(reason, 1, 16)").Error; err != nil {
				return err
			}
			if err := tx.Migrator().AlterColumn(&projectVersionReason16{}, "Reason"); err != nil {
				return err
			}
			return keepVersionIndex(tx)
		},
	}
}

// keepVersionIndex puts back the unique index of (project, version): SQLite rebuilds the table to change a column and the rebuild loses it.
func keepVersionIndex(tx *gorm.DB) error {
	if m := tx.Migrator(); !m.HasIndex(&ProjectVersion{}, "idx_project_version") {
		return m.CreateIndex(&ProjectVersion{}, "idx_project_version")
	}
	return nil
}

// projectVersionReason64 and projectVersionReason16 are the column of project_versions at each width.
type projectVersionReason64 struct {
	Reason string `gorm:"size:64"`
}

func (projectVersionReason64) TableName() string { return "project_versions" }

type projectVersionReason16 struct {
	Reason string `gorm:"size:16"`
}

func (projectVersionReason16) TableName() string { return "project_versions" }

// projectHasStoryMigration adds the column that says that a project has a story (the reconcile at the start of the server fills it in for the ones that had one).
func projectHasStoryMigration() *store.Migration {
	return &store.Migration{
		ID: "202612171000_projects_has_story",
		Migrate: func(tx *gorm.DB) error {
			m := tx.Migrator()
			if !m.HasColumn(&projectHasStoryColumn{}, "HasStory") {
				if err := m.AddColumn(&projectHasStoryColumn{}, "HasStory"); err != nil {
					return err
				}
			}
			if !m.HasIndex(&projectHasStoryColumn{}, "idx_project_has_story") {
				return m.CreateIndex(&projectHasStoryColumn{}, "idx_project_has_story")
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			m := tx.Migrator()
			if m.HasIndex(&projectHasStoryColumn{}, "idx_project_has_story") {
				if err := m.DropIndex(&projectHasStoryColumn{}, "idx_project_has_story"); err != nil {
					return err
				}
			}
			if m.HasColumn(&projectHasStoryColumn{}, "HasStory") {
				return m.DropColumn(&projectHasStoryColumn{}, "HasStory")
			}
			return nil
		},
	}
}

// projectHasStoryColumn is the column projectHasStoryMigration adds to the table of the projects.
type projectHasStoryColumn struct {
	HasStory bool `gorm:"index:idx_project_has_story"`
}

func (projectHasStoryColumn) TableName() string { return "projects" }

// projectCacheBytesMigration adds the column that keeps the size of each project's cache (listed apart from its whole size).
func projectCacheBytesMigration() *store.Migration {
	type projectRow struct {
		CacheBytes *int64
	}
	return &store.Migration{
		ID: "202612101200_projects_cache_bytes",
		Migrate: func(tx *gorm.DB) error {
			if tx.Migrator().HasColumn("projects", "cache_bytes") {
				return nil
			}
			return tx.Table("projects").Migrator().AddColumn(&projectRow{}, "CacheBytes")
		},
		Rollback: func(tx *gorm.DB) error {
			if !tx.Migrator().HasColumn("projects", "cache_bytes") {
				return nil
			}
			return tx.Table("projects").Migrator().DropColumn(&projectRow{}, "CacheBytes")
		},
	}
}

func managedRecordsMigration() *store.Migration {
	return &store.Migration{
		ID: "202611192010_managed_records",
		Migrate: func(tx *gorm.DB) error {
			type managedRecord struct {
				ID        string    `gorm:"primaryKey;size:191"`
				Kind      string    `gorm:"size:16;index"`
				RunID     string    `gorm:"size:64"`
				Client    string    `gorm:"size:64;index"`
				CreatedAt time.Time `gorm:"index"`
				Doc       store.Text
			}
			if tx.Migrator().HasTable("managed_records") {
				return nil
			}
			return tx.Table("managed_records").Migrator().CreateTable(&managedRecord{})
		},
		Rollback: func(tx *gorm.DB) error { return tx.Migrator().DropTable("managed_records") },
	}
}

// sha is the hash of a text, as the columns and the comparisons with the files use it.
func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// projectKindOf is the kind of a project read from its id.
func projectKindOf(id string) string {
	switch {
	case IsAnimationProject(id):
		return kindAnimation
	case managedKindOfID(id) != "":
		return string(managedKindOfID(id))
	}
	return kindProject
}

// deriveProject fills the columns the listings use from the text of a definition: it parses it with the loader of the pipeline and, when that
// fails, marks the row invalid with the message and reads the client with a lenient reader (what the list always did for an invalid file).
// managedClient is the client the request of a managed project stored; it is used when the text names none.
func deriveProject(id string, definition []byte, managedClient string) ProjectRow {
	row := ProjectRow{ID: id, Kind: projectKindOf(id), Definition: store.Text(definition), DefinitionSHA: sha(definition)}
	var head struct {
		Client string `yaml:"client"`
	}
	_ = yaml.Unmarshal(definition, &head)
	client := head.Client
	cfg, err := config.LoadBytes(definition)
	if err != nil {
		row.Error = store.Text(err.Error())
	} else {
		mode := cfg.Output.Mode
		if mode == "" {
			mode = config.ModeVideo
		}
		row.Valid, row.Name, row.Mode = true, cfg.Project, string(mode)
		row.SceneCount, row.TrackCount, row.Adult = len(cfg.Scenes), len(cfg.Tracks), cfg.Adult
		if src := cfg.SongSource; src != nil {
			row.SongProject, row.SongTrack, row.SongVariant = src.Project, src.Track, src.Variant
		}
		if cfg.Client != "" {
			client = cfg.Client
		}
	}
	if client == "" {
		client = managedClient
	}
	if client == "" {
		if row.Kind == kindProject {
			client = clientEmbedded
		} else {
			client = ClientUnknown
		}
	}
	row.Client = client
	return row
}

// projectStore is the projects of the database.
type projectStore struct {
	db *store.Store
	mu sync.Map // project id -> *sync.Mutex: Save, Materialize and Ingest of one project take turns
	// synced is, for each project, the hash of the definition the last Materialize wrote or Ingest took back.
	synced sync.Map
	// onDelete are what other areas delete with a project, in the same transaction (the songs of the library).
	onDelete []func(tx *store.Store, id string) error
}

func newProjectStore(db *store.Store) *projectStore { return &projectStore{db: db} }

// lock takes the turn of a project and returns what gives it back.
func (p *projectStore) lock(id string) func() {
	m, _ := p.mu.LoadOrStore(id, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// Get reads a project with its definition.
func (p *projectStore) Get(id string) (ProjectRow, error) {
	var r ProjectRow
	if err := p.db.DB.Where("id = ?", id).Take(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ProjectRow{}, ErrNoProject
		}
		return ProjectRow{}, err
	}
	return r, nil
}

// Exists says whether the project is in the database.
func (p *projectStore) Exists(id string) bool {
	var n int64
	p.db.DB.Model(&ProjectRow{}).Where("id = ?", id).Count(&n)
	return n > 0
}

// managedClientOf is the client the stored request of a managed project names, "" when there is none.
func (p *projectStore) managedClientOf(id string) string {
	var rec ManagedRow
	if p.db.DB.Select("client").Where("id = ?", id).Take(&rec).Error != nil {
		return ""
	}
	return rec.Client
}

// Create keeps a new project: its row (and no version). ErrProjectExists when the id is taken.
func (p *projectStore) Create(id string, definition []byte) error {
	defer p.lock(id)()
	row := deriveProject(id, definition, p.managedClientOf(id))
	now := time.Now().UTC()
	row.CreatedAt, row.UpdatedAt = now, now
	res := p.db.DB.Create(&row)
	if res.Error != nil {
		var n int64
		if p.db.DB.Model(&ProjectRow{}).Where("id = ?", id).Count(&n); n > 0 {
			return ErrProjectExists
		}
		return res.Error
	}
	return nil
}

// Save makes a text the definition of a project. When it changes it, the text it replaces is kept as a version (with the reason) and the
// derived columns are filled again; the same text changes nothing and adds no version. The project must exist (ErrNoProject).
func (p *projectStore) Save(id string, definition []byte, reason string) (changed bool, err error) {
	defer p.lock(id)()
	return p.save(p.db, id, definition, reason)
}

// versionReasonMax is the size of the reason column of project_versions (64 since projectVersionReasonMigration; it was 16). A longer one is an error on MariaDB
// (SQLite does not mind), so it is cut as a safety net: the reason is a label of the change, not a message.
const versionReasonMax = 64

func clipReason(reason string) string {
	if r := []rune(reason); len(r) > versionReasonMax {
		return string(r[:versionReasonMax])
	}
	return reason
}

func (p *projectStore) save(st *store.Store, id string, definition []byte, reason string) (changed bool, err error) {
	reason = clipReason(reason)
	err = st.Tx(func(tx *store.Store) error {
		var old ProjectRow
		if e := tx.DB.Where("id = ?", id).Take(&old).Error; e != nil {
			if errors.Is(e, gorm.ErrRecordNotFound) {
				return ErrNoProject
			}
			return e
		}
		if old.DefinitionSHA == sha(definition) {
			return nil
		}
		changed = true
		var last int
		tx.DB.Model(&ProjectVersion{}).Where("project_id = ?", id).Select("COALESCE(MAX(version), 0)").Scan(&last)
		now := time.Now().UTC()
		if e := tx.DB.Create(&ProjectVersion{ProjectID: id, Version: last + 1, Reason: reason, Bytes: len(old.Definition), CreatedAt: now, Definition: old.Definition}).Error; e != nil {
			return e
		}
		if e := tx.DB.Where("project_id = ? AND version <= ?", id, last+1-KeepVersions).Delete(&ProjectVersion{}).Error; e != nil {
			return e
		}
		row := deriveProject(id, definition, p.managedClientOf(id))
		return tx.DB.Model(&ProjectRow{}).Where("id = ?", id).Updates(map[string]any{
			"name": row.Name, "mode": row.Mode, "client": row.Client, "song_project": row.SongProject, "song_track": row.SongTrack, "song_variant": row.SongVariant, "adult": row.Adult, "scene_count": row.SceneCount, "track_count": row.TrackCount,
			"valid": row.Valid, "error": row.Error, "definition_sha": row.DefinitionSHA, "definition": row.Definition, "updated_at": now,
		}).Error
	})
	return changed, err
}

// Delete removes the rows of a project (it and its versions and pages; the record of a managed project too). The folder is the caller's.
func (p *projectStore) Delete(id string) error {
	defer p.lock(id)()
	return p.db.Tx(func(tx *store.Store) error {
		for _, m := range []any{&ProjectVersion{}, &ProjectPage{}} {
			if err := tx.DB.Where("project_id = ?", id).Delete(m).Error; err != nil {
				return err
			}
		}
		if err := tx.DB.Where("id = ?", id).Delete(&ManagedRow{}).Error; err != nil {
			return err
		}
		for _, hook := range p.onDelete {
			if err := hook(tx, id); err != nil {
				return err
			}
		}
		res := tx.DB.Where("id = ?", id).Delete(&ProjectRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNoProject
		}
		return nil
	})
}

// Duplicate makes a project of another's definition and pages (not its versions, its record or its files).
func (p *projectStore) Duplicate(id, newID string) error {
	src, err := p.Get(id)
	if err != nil {
		return err
	}
	return p.db.Tx(func(tx *store.Store) error {
		ps := &projectStore{db: tx}
		if err := ps.Create(newID, []byte(src.Definition)); err != nil {
			return err
		}
		var pages []ProjectPage
		if err := tx.DB.Where("project_id = ?", id).Find(&pages).Error; err != nil {
			return err
		}
		for _, pg := range pages {
			pg.ProjectID = newID
			if err := tx.DB.Create(&pg).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// Versions lists the versions of a project, newest first, without their text.
func (p *projectStore) Versions(id string) ([]ProjectVersion, error) {
	if !p.Exists(id) {
		return nil, ErrNoProject
	}
	var out []ProjectVersion
	err := p.db.DB.Omit("definition").Where("project_id = ?", id).Order("version DESC").Find(&out).Error
	return out, err
}

// Version reads one version with its text.
func (p *projectStore) Version(id string, n int) (ProjectVersion, error) {
	var v ProjectVersion
	if err := p.db.DB.Where("project_id = ? AND version = ?", id, n).Take(&v).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if !p.Exists(id) {
				return v, ErrNoProject
			}
			return v, ErrNoVersion
		}
		return v, err
	}
	return v, nil
}

// Restore makes a version the definition of the project (the text it replaces becomes a version). The caller validates the text first, as any save.
func (p *projectStore) Restore(id string, n int) error {
	v, err := p.Version(id, n)
	if err != nil {
		return err
	}
	_, err = p.Save(id, []byte(v.Definition), "restore")
	return err
}

// SetSize keeps the size measured for a project.
// SetHasStory says whether the project has a story; a project that is not in the database is left alone.
func (p *projectStore) SetHasStory(id string, has bool) error {
	return p.db.DB.Model(&ProjectRow{}).Where("id = ? AND has_story <> ?", id, has).Update("has_story", has).Error
}

func (p *projectStore) SetSize(id string, bytes int64) error {
	return p.db.DB.Model(&ProjectRow{}).Where("id = ?", id).Update("size_bytes", bytes).Error
}

// SetStorage keeps the size measured for a project and, apart, what its cache takes of it.
func (p *projectStore) SetStorage(id string, total, cache int64) error {
	return p.db.DB.Model(&ProjectRow{}).Where("id = ?", id).Updates(map[string]any{"size_bytes": total, "cache_bytes": cache}).Error
}

// projectIDs are the ids of every project of the database, of any kind.
func (p *projectStore) projectIDs() ([]string, error) {
	var ids []string
	err := p.db.DB.Model(&ProjectRow{}).Order("id").Pluck("id", &ids).Error
	return ids, err
}

// TouchClient fills the client of a managed project from its record when the definition names none (the column is derived from the text, and the
// record is written after the project).
func (p *projectStore) TouchClient(id string) error {
	row, err := p.Get(id)
	if err != nil {
		return err
	}
	derived := deriveProject(id, []byte(row.Definition), p.managedClientOf(id))
	return p.db.DB.Model(&ProjectRow{}).Where("id = ?", id).Update("client", derived.Client).Error
}

// --- pages -------------------------------------------------------------------------------------

// Page reads the page of a scene (or of its overlay) and its provenance.
func (p *projectStore) Page(id, scene string, overlay bool) (html string, meta motion.Meta, hasMeta bool, found bool) {
	var pg ProjectPage
	if err := p.db.DB.Where("project_id = ? AND scene = ? AND overlay = ?", id, scene, overlay).Take(&pg).Error; err != nil {
		return "", motion.Meta{}, false, false
	}
	if pg.Meta != "" && json.Unmarshal([]byte(pg.Meta), &meta) == nil {
		hasMeta = true
	}
	return string(pg.HTML), meta, hasMeta, true
}

// PutPage keeps (creates or replaces) the page of a scene. meta nil keeps no provenance.
func (p *projectStore) PutPage(id, scene string, overlay bool, html string, meta *motion.Meta) error {
	var metaText store.Text
	if meta != nil {
		b, err := json.Marshal(meta)
		if err != nil {
			return err
		}
		metaText = store.Text(b)
	}
	pg := ProjectPage{ProjectID: id, Scene: scene, Overlay: overlay, SHA: sha([]byte(html)), UpdatedAt: time.Now().UTC(), HTML: store.Text(html), Meta: metaText}
	return p.db.DB.Clauses(clause.OnConflict{UpdateAll: true}).Create(&pg).Error
}

// DeletePage removes the page of a scene; false when there was none.
func (p *projectStore) DeletePage(id, scene string, overlay bool) (bool, error) {
	res := p.db.DB.Where("project_id = ? AND scene = ? AND overlay = ?", id, scene, overlay).Delete(&ProjectPage{})
	return res.RowsAffected > 0, res.Error
}

// Pages lists the pages of a project.
func (p *projectStore) Pages(id string) ([]ProjectPage, error) {
	var out []ProjectPage
	err := p.db.DB.Where("project_id = ?", id).Order("scene, overlay").Find(&out).Error
	return out, err
}

func (r ProjectRow) String() string { return fmt.Sprintf("%s (%s)", r.ID, strings.TrimSpace(r.Name)) }

// ProjectsListSpec says what the list of projects can be sorted and searched by.
var ProjectsListSpec = store.ListSpec{
	Sortable:   map[string]string{"id": "id", "name": "name", "updated_at": "updated_at"},
	Searchable: []string{"id", "name"},
	Default:    "id",
	Tie:        "id",
}

// ProjectFilter is what a listing keeps: the managed projects only when asked for, an animation never, the clients named, and what the content
// mode of the server shows.
type ProjectFilter struct {
	// IncludeManaged lists the generations and the edits of the generation API too, and IncludeAnimations the animations of the music mode.
	IncludeManaged, IncludeAnimations bool
	// Clients, when not empty, keeps only those clients.
	Clients []string
	// SongProject, SongTrack and SongVariant keep only the projects made from that song; each one that is set narrows the list (a nil variant is any).
	SongProject, SongTrack string
	SongVariant            *int
	// Kinds, when not empty, keeps only the projects of those kinds (`story` or a managed kind; ParseKinds checks them): a project of any of them.
	Kinds []string
	// HideAdult leaves out the projects marked for adults; OnlyReviewed keeps only the ones marked fine (the strict mode).
	HideAdult, OnlyReviewed bool
}

// List reads the projects (without their definitions) that the filter and the parameters keep, and how many that is in all.
func (p *projectStore) List(f ProjectFilter, params store.ListParams) ([]ProjectRow, int64, error) {
	base := p.db.DB.Model(&ProjectRow{}).Omit("definition")
	kinds := []string{kindProject}
	if f.IncludeManaged {
		kinds = append(kinds, string(KindGeneration), string(KindImageEdit), string(KindVideoEdit), string(KindModelGeneration))
	}
	if f.IncludeAnimations {
		kinds = append(kinds, kindAnimation)
	}
	base = base.Where("kind IN ?", kinds)
	if len(f.Kinds) > 0 {
		var conds []string
		var args []any
		var managed []string
		for _, k := range f.Kinds {
			if k == string(KindStory) {
				conds, args = append(conds, "(kind = ? AND has_story = ?)"), append(args, kindProject, true)
			} else if k == string(KindVideoclip) {
				// the kind of a project that has a story is story, whatever else it has
				// has_story is NULL in the rows that were there when the column was added (no default), and NULL = false is never true
				conds, args = append(conds, "(kind = ? AND (has_story IS NULL OR has_story = ?) AND song_project <> '')"), append(args, kindProject, false)
			} else {
				managed = append(managed, k)
			}
		}
		if len(managed) > 0 {
			conds, args = append(conds, "kind IN ?"), append(args, managed)
		}
		base = base.Where(strings.Join(conds, " OR "), args...)
	}
	if len(f.Clients) > 0 {
		base = base.Where("client IN ?", f.Clients)
	}
	if f.SongProject != "" {
		base = base.Where("song_project = ?", f.SongProject)
	}
	if f.SongTrack != "" {
		base = base.Where("song_track = ?", f.SongTrack)
	}
	if f.SongVariant != nil {
		base = base.Where("song_project <> '' AND song_variant = ?", *f.SongVariant)
	}
	switch {
	case f.OnlyReviewed:
		base = base.Where("adult = ?", false)
	case f.HideAdult:
		base = base.Where("(adult IS NULL OR adult = ?)", false)
	}
	base = store.Filter(base, params, ProjectsListSpec)
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	q := store.Order(base, params, ProjectsListSpec)
	if params.Limit > 0 {
		q = q.Limit(params.Limit)
	}
	if params.Offset > 0 {
		q = q.Offset(params.Offset)
	}
	var rows []ProjectRow
	if err := q.Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// PruneVersions deletes the versions of a project but the keep newest, and says how many bytes that freed.
func (p *projectStore) PruneVersions(id string, keep int) (int64, error) {
	var vs []ProjectVersion
	if err := p.db.DB.Omit("definition").Where("project_id = ?", id).Order("version DESC").Find(&vs).Error; err != nil {
		return 0, err
	}
	var freed int64
	var drop []uint
	for i, v := range vs {
		if i >= keep {
			drop = append(drop, v.ID)
			freed += int64(v.Bytes)
		}
	}
	if len(drop) == 0 {
		return 0, nil
	}
	return freed, p.db.DB.Where("id IN ?", drop).Delete(&ProjectVersion{}).Error
}
