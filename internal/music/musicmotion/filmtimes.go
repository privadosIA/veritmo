package musicmotion

// filmtimes.go: how long the whole film of a song takes in a look (hearing its words, planning it and drawing it), and what
// this machine has really taken, which corrects it.

import (
	"math"
	"time"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/store"

	"gorm.io/gorm"
)

// The steps of a film whose time is forecast and measured.
const (
	FilmHear  = "listening"
	FilmThink = "planning"
	FilmDraw  = "drawing"
)

// filmSecondsPerSecond is the work of each step for each second of song, measured on 2026-12-25 with two songs of 120 and 136 s (RTX 4070 and
// RTX 5060 Ti, qwen3.8:27b). Drawing is the look's own SecondsPerSecond.
var filmSecondsPerSecond = map[string]float64{FilmHear: 1.2, FilmThink: 0.85}

// verticalCost is what a vertical film of 1080x1920 takes beyond what its area says (2.25 times 1280x720), measured on 2026-12-28 with a street
// and a room of each look (add-vertical-films, notes.md): comic took 2.5 and 5.5 times a wide one, diagram as long, miniature 1.65 times. No other
// vertical size was measured: it goes by its area.
var verticalCost = map[string]float64{looks.Comic: 1.8, looks.Diagram: 0.46, looks.Miniature: 0.73}

// FilmStepSeconds is the forecast of one step for a song of that length, uncorrected: drawing depends on the look and on the size of the picture.
func FilmStepSeconds(look, step string, song float64, width, height, fps int) float64 {
	if step != FilmDraw {
		return song * filmSecondsPerSecond[step]
	}
	info, ok := looks.InfoOf(look)
	if !ok {
		return 0
	}
	area := float64(width*height) / float64(1280*720)
	if area <= 0 {
		area = 1
	}
	if fps > 0 {
		area *= float64(fps) / 30
	}
	if width == 1080 && height == 1920 {
		area *= verticalCost[look]
	}
	return song * info.SecondsPerSecond * area
}

// FilmDrawSeconds is the forecast of drawing the film of a plan, uncorrected: each scene at what its set costs in the look. With no plan it is
// that of a song of which nothing is known (FilmStepSeconds).
func FilmDrawSeconds(look string, plan looks.Plan, song float64, width, height, fps int) float64 {
	info, ok := looks.InfoOf(look)
	if !ok || len(plan.Scenes) == 0 {
		return FilmStepSeconds(look, FilmDraw, song, width, height, fps)
	}
	cost, long := 0.0, 0.0
	for _, s := range plan.Scenes {
		cost += (s.End - s.Start) * info.SecondsIn(s.Set)
		long += s.End - s.Start
	}
	if long <= 0 {
		return FilmStepSeconds(look, FilmDraw, song, width, height, fps)
	}
	// the last scene is drawn to the end of the song
	return FilmStepSeconds(look, FilmDraw, song, width, height, fps) * cost / long / info.SecondsPerSecond
}

// filmKey is under what a step is measured: drawing is one for each look (a fast look says nothing of a slow one), the model's steps are one.
func filmKey(look, step string) string {
	if step == FilmDraw {
		return step + ":" + look
	}
	return step
}

// FilmFactor is what this machine has taken of a step against its forecast (1 when it has measured none).
func FilmFactor(st *store.Store, look, step string) float64 {
	return medianOrOne(DBFilmHistory(st, filmKey(look, step)).Ratios())
}

// RecordFilmStep keeps how long a step took against its uncorrected forecast. A time far from it is not this machine's speed (a step that
// found its work done, a stalled one) and is left out.
func RecordFilmStep(st *store.Store, look, step string, forecast, took float64) error {
	if forecast <= 0 || took <= 0 {
		return nil
	}
	ratio := took / forecast
	if ratio < minRatio || ratio > maxRatio {
		return nil
	}
	return DBFilmHistory(st, filmKey(look, step)).Add(ratio)
}

// TotalSecondsPerSecond is how long the whole film takes for each second of song in a look, on this machine: the three steps together, at the
// size a piece has when none is asked for.
func TotalSecondsPerSecond(st *store.Store, look string) float64 {
	return totalPerSecond(st, look, 1280, 720)
}

// DrawSecondsPerSecond is how long the drawing alone takes for each second of song in a look, on this machine, when its plan is not known yet: the
// look's measured SecondsPerSecond, corrected as the total is.
func DrawSecondsPerSecond(st *store.Store, look string) float64 {
	return drawPerSecond(st, look, 1280, 720)
}

// VerticalSecondsPerSecond is DrawSecondsPerSecond for a vertical film of 1080x1920.
func VerticalSecondsPerSecond(st *store.Store, look string) float64 {
	return drawPerSecond(st, look, 1080, 1920)
}

func drawPerSecond(st *store.Store, look string, width, height int) float64 {
	return math.Round(FilmStepSeconds(look, FilmDraw, 1, width, height, 30)*FilmFactor(st, look, FilmDraw)*10) / 10
}

// VerticalTotalSecondsPerSecond is TotalSecondsPerSecond for a vertical film of 1080x1920.
func VerticalTotalSecondsPerSecond(st *store.Store, look string) float64 {
	return totalPerSecond(st, look, 1080, 1920)
}

func totalPerSecond(st *store.Store, look string, width, height int) float64 {
	total := 0.0
	for _, step := range []string{FilmHear, FilmThink, FilmDraw} {
		total += FilmStepSeconds(look, step, 1, width, height, 30) * FilmFactor(st, look, step)
	}
	return math.Round(total*10) / 10
}

// filmRatioRow is one measured ratio of a step of a film.
type filmRatioRow struct {
	ID        uint   `gorm:"primaryKey;autoIncrement"`
	Step      string `gorm:"size:48;index"`
	Ratio     float64
	CreatedAt time.Time
}

// TableName is the table of the ratios of the films.
func (filmRatioRow) TableName() string { return "mm_film_ratios" }

func filmHistoryMigration() *store.Migration {
	return &store.Migration{
		ID: "202612251500_mm_film_ratios",
		Migrate: func(tx *gorm.DB) error {
			type filmRatioRow struct {
				ID        uint   `gorm:"primaryKey;autoIncrement"`
				Step      string `gorm:"size:48;index"`
				Ratio     float64
				CreatedAt time.Time
			}
			if tx.Migrator().HasTable("mm_film_ratios") {
				return nil
			}
			return tx.Table("mm_film_ratios").Migrator().CreateTable(&filmRatioRow{})
		},
		Rollback: func(tx *gorm.DB) error { return tx.Migrator().DropTable("mm_film_ratios") },
	}
}

// DBFilmHistory is the history of one step of the films, kept in the database.
func DBFilmHistory(st *store.Store, step string) HistoryStore { return filmHistory{st: st, step: step} }

type filmHistory struct {
	st   *store.Store
	step string
}

func (d filmHistory) Ratios() []float64 {
	var rows []filmRatioRow
	if err := d.st.DB.Where("step = ?", d.step).Order("id DESC").Limit(historyKeep).Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]float64, len(rows))
	for i, r := range rows {
		out[len(rows)-1-i] = r.Ratio // the oldest first
	}
	return out
}

func (d filmHistory) Add(ratio float64) error {
	return d.st.Tx(func(tx *store.Store) error {
		if err := tx.DB.Create(&filmRatioRow{Step: d.step, Ratio: ratio, CreatedAt: time.Now().UTC()}).Error; err != nil {
			return err
		}
		var keep []uint
		if err := tx.DB.Model(&filmRatioRow{}).Where("step = ?", d.step).Order("id DESC").Limit(historyKeep).Pluck("id", &keep).Error; err != nil {
			return err
		}
		return tx.DB.Where("step = ? AND id NOT IN ?", d.step, keep).Delete(&filmRatioRow{}).Error
	})
}
