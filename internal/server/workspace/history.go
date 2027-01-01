package workspace

// history.go implements the durable half of the run-control capability:
// GORM models for runs and their verbatim event lines, stored in SQLite
// through the pure-Go driver (design D4 — no CGO, swappable database), or in
// a MySQL or Postgres server that several servers can share (see
// specs/database-choice).

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"veritmo/internal/project/modelindex"

	"gorm.io/gorm"

	"veritmo/internal/platform/store"
	"veritmo/internal/project/config"
)

// RunState is where a run is in its life. It is written in the API and in the history as its text.
type RunState string

// The states of a run.
const (
	// StateQueued is a run waiting for its turn.
	StateQueued RunState = "queued"
	// StateRunning is a run the pipeline is working on.
	StateRunning RunState = "running"
	// StateSucceeded is a run that finished and made its result.
	StateSucceeded RunState = "succeeded"
	// StateFailed is a run that stopped with an error.
	StateFailed RunState = "failed"
	// StateCancelled is a run somebody stopped.
	StateCancelled RunState = "cancelled"
	// StateInterrupted is a run that was queued or running when the server stopped.
	StateInterrupted RunState = "interrupted"
)

// Run is one pipeline run: its options, lifecycle timestamps and outcome.
type Run struct {
	ID      string   `gorm:"primaryKey;size:64" json:"id"`
	Project string   `gorm:"size:191;index" json:"project"`
	State   RunState `gorm:"size:32;index" json:"state"`
	// Server is the server that made the run, for a history that several share (empty before it was recorded).
	Server     string `gorm:"size:100;index" json:"server,omitempty"`
	GPU        string `gorm:"size:191" json:"gpu"`
	KeepTmp    bool   `json:"keep_tmp"`
	Force      bool   `json:"force"`
	Only       string `gorm:"size:191" json:"only,omitempty"`
	VRAMWarnMB int    `json:"vram_warn_mb"`
	// Overlap is the look-ahead of the overlap option of this run (0: one phase after another).
	Overlap int               `json:"overlap,omitempty"`
	Mode    config.OutputMode `gorm:"size:32" json:"mode,omitempty"`
	// Preview marks the run of a preview: one scene or piece with its clip at half resolution, written to out/preview-<name>. PreviewSeed is the seed it used,
	// which the scene needs (`seed`) for the full render to be the same piece.
	Preview     bool   `json:"preview,omitempty"`
	PreviewSeed *int64 `json:"preview_seed,omitempty"`
	// Memory is the memory mode the run used: "low" when part of the models stayed in the RAM (the card was short or the run asked for it), "normal" when not
	// (empty for what ran before it was recorded, and for a run that did not reach the point where it is decided).
	Memory string `gorm:"size:16" json:"memory,omitempty"`
	// Client is the dashboard that asked for the run through the generation API, copied from the scenes.yaml of
	// its project (empty for ordinary projects and for what was made before clients existed; see clientOf).
	Client     string     `gorm:"size:32;index" json:"client,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Artifact   string     `gorm:"size:255" json:"artifact,omitempty"`
	Error      string     `json:"error,omitempty"`
	// ErrorCode and ErrorValues are Error for a screen to say in its language; empty when it is not one of the known reasons.
	ErrorCode   string         `gorm:"size:40" json:"error_code,omitempty"`
	ErrorValues map[string]any `gorm:"type:text;serializer:json" json:"error_values,omitempty"`
}

// The codes of the ends of a run that are not said by its error.
const (
	EndServerStopped = "server_stopped"
	EndCancelled     = "cancelled"
	EndResultGone    = "result_gone"
)

// RunEvent is one pipeline event exactly as emitted: Line holds the
// verbatim JSON object from the --json stream (no decomposition, so
// replay fidelity is byte-for-byte; see specs/run-event-streaming).
type RunEvent struct {
	ID    uint   `gorm:"primaryKey" json:"-"`
	RunID string `gorm:"size:64;index:idx_run_seq,unique,priority:1" json:"run_id"`
	Seq   int    `gorm:"index:idx_run_seq,unique,priority:2" json:"seq"`
	Line  string `json:"line"`
}

// terminalStates are the states a run can be deleted in.
var terminalStates = []RunState{StateSucceeded, StateFailed, StateCancelled, StateInterrupted}

// joinStates writes the states as a list of words.
func joinStates(states []RunState) string {
	words := make([]string, len(states))
	for i, s := range states {
		words[i] = string(s)
	}
	return strings.Join(words, ", ")
}

func isTerminalState(s RunState) bool {
	for _, t := range terminalStates {
		if s == t {
			return true
		}
	}
	return false
}

// historyStore wraps the GORM handle with the queries the server needs.
type historyStore struct {
	// visible, when set, says whether the runs of a project are shown (the content mode); nil shows all.
	visible func(project string) bool
	// modeOf says the kind of a project (video, images or music); empty when it cannot be read. The statistics
	// group and filter the runs with it.
	modeOf func(project string) string
	db     *gorm.DB
	// onRun are called with a run after it was queued or its state was saved (see Handler.OnRunChanged); they are set when the server is built.
	onRun []func(Run)
	// server is how this server is called in the history (see Run.Server); driver is the engine it is kept in.
	server, driver string
	// afterEventsDeleted is a test seam: it runs inside the delete
	// transaction, after the events and samples are gone and before the runs go, so a
	// test can prove that a failure leaves nothing half deleted.
	afterEventsDeleted func() error
}

// historyModels are the tables of the history, which RegisterStore gives to the data layer (the export and the copy to another engine walk
// them); the migration that creates them is in history_migration.go.
func historyModels() []any {
	return []any{&Run{}, &RunEvent{}, &RunSample{}, &Review{}, &Finding{}, &CalibrationSample{}}
}

// RegisterStore tells a registry what the run history owns: its tables and the migration that creates them. The program calls it when it
// builds the registry of its database (see server.DataRegistry); a test of this package builds its own.
func RegisterStore(r *store.Registry) {
	r.AddModels(historyModels()...)
	r.AddMigration(historyMigration())
	r.AddModels(&ProjectRow{}, &ProjectVersion{}, &ProjectPage{}, &ManagedRow{})
	r.AddMigration(projectsMigration())
	r.AddMigration(managedRecordsMigration())
	r.AddMigration(managedLabelMigration())
	r.AddMigration(projectCacheBytesMigration())
	r.AddMigration(projectSongMigration())
	r.AddMigration(projectHasStoryMigration())
	r.AddMigration(runPreviewMigration())
	r.AddMigration(runMemoryMigration())
	r.AddMigration(runErrorCodeMigration())
	r.AddModels(&SongRow{}, &PlaylistRow{}, &PlaylistSong{})
	r.AddMigration(songsMigration())
	r.AddModels(&modelindex.Row{})
	r.AddMigration(modelHashesMigration())
	r.AddModels(&TemplateRow{})
	r.AddMigration(templatesMigration())
	r.AddMigration(projectVersionReasonMigration())
}

// openHistoryOn builds the history on a database the caller has opened and migrated, as the server called server (see Run.Server),
// and marks any run left queued or running by a previous process as interrupted (startup recovery).
func openHistoryOn(st *store.Store, server string) (*historyStore, error) {
	h := &historyStore{db: st.DB, server: server, driver: st.Driver}
	if err := h.adoptUnowned(); err != nil {
		return nil, err
	}
	if err := h.recoverInterrupted(); err != nil {
		return nil, err
	}
	return h, nil
}

// adoptUnowned gives this server the rows recorded before the history knew which server made them: they can only
// be this one's (the history was a file of its own until now).
func (h *historyStore) adoptUnowned() error {
	if h.server == "" {
		return nil
	}
	for _, m := range []any{&Run{}, &Review{}, &CalibrationSample{}} {
		if err := h.db.Model(m).Where("server = ? OR server IS NULL", "").Update("server", h.server).Error; err != nil {
			return fmt.Errorf("cannot record which server made the history: %w", err)
		}
	}
	return nil
}

// newInstanceSuffix is chosen at the start of a server that keeps its history in a database other servers use: it ends
// the ids of runs and reviews so that two servers never make the same one (the counters start at 1 in each). A server
// with a history of its own has none.
func newInstanceSuffix(shared bool) string {
	if !shared {
		return ""
	}
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return "-" + hex.EncodeToString(b)
}

// recoverInterrupted marks stale non-terminal runs as interrupted.
func (h *historyStore) recoverInterrupted() error {
	now := time.Now().UTC()
	// Only this server's: in a history that several share, another server's running runs are running.
	res := h.db.Model(&Run{}).
		Where("state IN ? AND (server = ? OR server IS NULL OR server = '')", []RunState{StateQueued, StateRunning}, h.server).
		Updates(map[string]any{"state": StateInterrupted, "finished_at": &now, "error_code": EndServerStopped})
	if res.Error != nil {
		return fmt.Errorf("cannot recover interrupted runs: %w", res.Error)
	}
	return nil
}

func (h *historyStore) createRun(r *Run) error {
	if r.Server == "" {
		r.Server = h.server
	}
	if err := h.db.Create(r).Error; err != nil {
		return err
	}
	h.runChanged(r)
	return nil
}

func (h *historyStore) saveRun(r *Run) error {
	if err := h.db.Save(r).Error; err != nil {
		return err
	}
	h.runChanged(r)
	return nil
}

// runChanged tells the functions registered with OnRunChanged that a run was kept, with a copy of it: they run in the goroutine that saved it, with the
// lock of the run manager held, so they must neither wait for the manager nor take long.
func (h *historyStore) runChanged(r *Run) {
	for _, f := range h.onRun {
		f(*r)
	}
}

func (h *historyStore) appendEvent(runID string, seq int, line string) error {
	return h.db.Create(&RunEvent{RunID: runID, Seq: seq, Line: line}).Error
}

func (h *historyStore) getRun(id string) (*Run, error) {
	var r Run
	if err := h.db.First(&r, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

// listRuns returns runs newest-first, optionally filtered by project.
func (h *historyStore) listRuns(project string, limit int) ([]Run, error) {
	q := h.db.Order("created_at DESC, id DESC")
	if project != "" {
		q = q.Where("project = ?", project)
	}
	if limit > 0 && h.visible == nil {
		q = q.Limit(limit)
	}
	var runs []Run
	if err := q.Find(&runs).Error; err != nil {
		return nil, err
	}
	if h.visible != nil { // the limit counts the runs that are shown
		runs = h.onlyVisible(runs)
		if limit > 0 && len(runs) > limit {
			runs = runs[:limit]
		}
	}
	return runs, nil
}

// runQuery narrows and pages the runs of the history (GET /api/runs with offset, client or sort).
type runQuery struct {
	Project string
	// Modes keeps the runs of the projects of those modes (the ones `mode` names); Clients the runs of those clients (names, unknown or embedded).
	Modes   []string
	Clients []string
	// Asc is the order of created_at the other way round: newest first unless it is set.
	Asc           bool
	Limit, Offset int
}

// apiRunPrefixes are the names of the projects the generation API makes: a run of one of them with no client is of an unknown client; any other
// run with no client is of the dashboard of the server itself (see clientOf).
func apiRunPrefixes() []string {
	return []string{GenPrefix, PiecePrefix, EditPrefix, VideoPrefix, ModelGenPrefix}
}

// clientCondition is the SQL condition of the runs of some clients and its arguments, as clientOf says whose a run is.
func clientCondition(clients []string) (string, []any) {
	var named []string
	var parts []string
	var args []any
	apiRuns := func() (string, []any) {
		var conds []string
		var as []any
		for _, p := range apiRunPrefixes() {
			conds = append(conds, "project LIKE ?")
			as = append(as, p+"%")
		}
		return "(" + strings.Join(conds, " OR ") + ")", as
	}
	for _, c := range clients {
		switch c {
		case ClientUnknown:
			cond, as := apiRuns()
			parts, args = append(parts, "((client IS NULL OR client = '') AND "+cond+")"), append(args, as...)
		case clientEmbedded:
			cond, as := apiRuns()
			parts, args = append(parts, "((client IS NULL OR client = '') AND NOT "+cond+")"), append(args, as...)
		default:
			named = append(named, c)
		}
	}
	if len(named) > 0 {
		parts, args = append(parts, "client IN ?"), append(args, named)
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

// pageRuns reads a page of the runs that match the query, newest first, and how many match in all, leaving out the runs of the projects the server does
// not show. The modes and the visibility are properties of the projects, so they are decided for the few projects the matching runs belong to and the
// runs are then asked for those projects.
func (h *historyStore) pageRuns(q runQuery) ([]Run, int64, error) {
	base := h.db.Model(&Run{})
	if q.Project != "" {
		base = base.Where("project = ?", q.Project)
	}
	if len(q.Clients) > 0 {
		cond, args := clientCondition(q.Clients)
		base = base.Where(cond, args...)
	}
	if len(q.Modes) > 0 || h.visible != nil {
		var projects []string
		if err := base.Session(&gorm.Session{}).Distinct().Pluck("project", &projects).Error; err != nil {
			return nil, 0, err
		}
		keep := []string{}
		for _, id := range projects {
			if h.visible != nil && !h.visible(id) {
				continue
			}
			if len(q.Modes) > 0 && !h.inModes(id, q.Modes) {
				continue
			}
			keep = append(keep, id)
		}
		if len(keep) == 0 {
			return []Run{}, 0, nil
		}
		base = base.Where("project IN ?", keep)
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	order := "created_at DESC, id DESC"
	if q.Asc {
		order = "created_at ASC, id ASC"
	}
	page := base.Order(order)
	if q.Limit > 0 {
		page = page.Limit(q.Limit)
	}
	if q.Offset > 0 {
		page = page.Offset(q.Offset)
	}
	runs := []Run{}
	if err := page.Find(&runs).Error; err != nil {
		return nil, 0, err
	}
	return runs, total, nil
}

// inModes says whether a project is of one of the modes (animation for the music-motion pieces), as onlyModes decides it.
func (h *historyStore) inModes(project string, modes []string) bool {
	kind := ""
	if IsAnimationProject(project) {
		kind = string(ModeAnimation)
	} else if h.modeOf != nil {
		kind = h.modeOf(project)
	}
	for _, m := range modes {
		if kind == m {
			return true
		}
	}
	return false
}

// onlyVisible leaves out the runs of the projects the server does not show.
func (h *historyStore) onlyVisible(runs []Run) []Run {
	seen := map[string]bool{}
	out := runs[:0:0]
	for _, r := range runs {
		v, ok := seen[r.Project]
		if !ok {
			v = h.visible(r.Project)
			seen[r.Project] = v
		}
		if v {
			out = append(out, r)
		}
	}
	return out
}

// listEvents returns a run's stored event lines in emission order.
func (h *historyStore) listEvents(runID string) ([]string, error) {
	var evs []RunEvent
	if err := h.db.Where("run_id = ?", runID).Order("seq ASC").Find(&evs).Error; err != nil {
		return nil, err
	}
	lines := make([]string, len(evs))
	for i, e := range evs {
		lines[i] = e.Line
	}
	return lines, nil
}

// runDeleteFilter selects terminal runs to delete; zero values mean "any".
type runDeleteFilter struct {
	Project string
	States  []RunState // terminal states only; empty means every terminal state
	Before  *time.Time
}

// deleteChunk keeps each IN list well under SQLite's variable limit.
const deleteChunk = 500

// runStates returns the state of each existing run among ids (unknown ids are
// simply absent).
func (h *historyStore) runStates(ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	for i := 0; i < len(ids); i += deleteChunk {
		end := min(i+deleteChunk, len(ids))
		var rows []Run
		if err := h.db.Select("id", "state").Where("id IN ?", ids[i:end]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.ID] = string(r.State)
		}
	}
	return out, nil
}

// terminalRunIDs returns the ids of the terminal runs a filter selects.
func (h *historyStore) terminalRunIDs(f runDeleteFilter) ([]string, error) {
	states := f.States
	if len(states) == 0 {
		states = terminalStates
	}
	q := h.db.Model(&Run{}).Where("state IN ?", states)
	if f.Project != "" {
		q = q.Where("project = ?", f.Project)
	}
	if f.Before != nil {
		q = q.Where("created_at < ?", f.Before.UTC())
	}
	var ids []string
	if err := q.Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// deleteRuns removes the runs and all their events in one transaction: either
// everything goes or nothing does. It never looks at a run's state; callers
// pass only runs they have checked are finished.
func (h *historyStore) deleteRuns(ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	deleted := 0
	err := h.db.Transaction(func(tx *gorm.DB) error {
		for i := 0; i < len(ids); i += deleteChunk {
			end := min(i+deleteChunk, len(ids))
			if err := tx.Where("run_id IN ?", ids[i:end]).Delete(&RunEvent{}).Error; err != nil {
				return err
			}
		}
		for i := 0; i < len(ids); i += deleteChunk {
			end := min(i+deleteChunk, len(ids))
			if err := tx.Where("run_id IN ?", ids[i:end]).Delete(&RunSample{}).Error; err != nil {
				return err
			}
		}
		if h.afterEventsDeleted != nil {
			if err := h.afterEventsDeleted(); err != nil {
				return err
			}
		}
		for i := 0; i < len(ids); i += deleteChunk {
			end := min(i+deleteChunk, len(ids))
			res := tx.Where("id IN ?", ids[i:end]).Delete(&Run{})
			if res.Error != nil {
				return res.Error
			}
			deleted += int(res.RowsAffected)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}
