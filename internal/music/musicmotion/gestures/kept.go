package gestures

// The movements a person keeps (design D5): one table with the sentence, how it was understood, the motion as the engine gave it and the take made
// from it.

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/store"
)

// Movement is a movement of the person.
type Movement struct {
	ID    string `json:"id"` // "mine:<ID>" is what a scene says
	Title string `json:"title"`
	Say   string `json:"say"`
	// EN is what the model was asked and You the same as the person read it.
	EN      string  `json:"en"`
	You     string  `json:"you"`
	Seed    uint64  `json:"seed"`
	Seconds float64 `json:"seconds"`
	// From is where it came from when it was not made here: what the imported file said.
	From      string    `json:"from,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Motion Motion `json:"-"`
	Take   Take   `json:"-"`
}

// Does is what a scene says to have the figure do the movement.
func (m Movement) Does() string { return looks.MinePrefix + m.ID }

// Move is the copy a film keeps of it.
func (m Movement) Move() looks.Move {
	return looks.Move{Title: m.Title, Yaw: m.Take.Yaw, Swing: m.Take.Swing, Data: m.Take.Data}
}

// The longest title and sentences kept, in letters.
const (
	mostTitle = 100
	mostText  = 500
)

// ErrNotKept is a movement that cannot be kept or read: its message says why.
var ErrNotKept = errors.New("the movement is not valid")

var reID = regexp.MustCompile(`^[0-9a-f]{12}$`)

// NewID is the id of a movement.
func NewID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b) // never fails
	return hex.EncodeToString(b)
}

// cleanTitle is a title on one line, or an error.
func cleanTitle(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" || utf8.RuneCountInString(s) > mostTitle || strings.ContainsFunc(s, unicode.IsControl) {
		return "", fmt.Errorf("%w: a title takes from 1 to %d characters", ErrNotKept, mostTitle)
	}
	return s, nil
}

// keptRow is a movement as the database keeps it: the motion and the take as text.
type keptRow struct {
	ID        string `gorm:"primaryKey;size:16"`
	Title     string `gorm:"size:400"`
	Say       store.Text
	EN        store.Text
	You       store.Text
	Seed      string `gorm:"size:24"`
	Seconds   float64
	Source    string `gorm:"size:400"`
	Motion    store.Text
	Take      store.Text
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TableName is the table of the movements.
func (keptRow) TableName() string { return "mm_gestures" }

func keptMigration() *store.Migration {
	return &store.Migration{
		ID: "202612261400_mm_gestures",
		Migrate: func(tx *gorm.DB) error {
			type keptRow struct {
				ID        string `gorm:"primaryKey;size:16"`
				Title     string `gorm:"size:400"`
				Say       store.Text
				EN        store.Text
				You       store.Text
				Seed      string `gorm:"size:24"`
				Seconds   float64
				Source    string `gorm:"size:400"`
				Motion    store.Text
				Take      store.Text
				CreatedAt time.Time
				UpdatedAt time.Time
			}
			if tx.Migrator().HasTable("mm_gestures") {
				return nil
			}
			return tx.Table("mm_gestures").Migrator().CreateTable(&keptRow{})
		},
		Rollback: func(tx *gorm.DB) error { return tx.Migrator().DropTable("mm_gestures") },
	}
}

// RegisterStore tells a registry what the movements of the person own in the database.
func RegisterStore(r *store.Registry) {
	r.AddModels(&keptRow{})
	r.AddMigration(keptMigration())
}

// Store keeps the movements of the person.
type Store struct{ st *store.Store }

// NewStore is the store in the database.
func NewStore(st *store.Store) Store { return Store{st: st} }

// Keep saves a new movement, giving it its id and its dates.
func (s Store) Keep(m Movement) (Movement, error) {
	title, err := cleanTitle(m.Title)
	if err != nil {
		return Movement{}, err
	}
	if err := m.Motion.Check(); err != nil {
		return Movement{}, fmt.Errorf("%w: %w", ErrNotKept, err)
	}
	if m.Take.Data == "" {
		if m.Take, _, err = Fit(m.Motion); err != nil {
			return Movement{}, fmt.Errorf("%w: %w", ErrNotKept, err)
		}
	}
	now := time.Now().UTC()
	m.ID, m.Title, m.CreatedAt, m.UpdatedAt = NewID(), title, now, now
	m.Seconds = math.Round(float64(m.Motion.Frames())/MotionFPS*100) / 100
	take, err := json.Marshal(m.Take)
	if err != nil {
		return Movement{}, err
	}
	row := keptRow{ID: m.ID, Title: m.Title, Say: store.Text(m.Say), EN: store.Text(m.EN), You: store.Text(m.You), Seed: fmt.Sprint(m.Seed), Seconds: m.Seconds,
		Source: m.From, Motion: store.Text(m.Motion.Base64()), Take: store.Text(take), CreatedAt: now, UpdatedAt: now}
	return m, s.st.DB.Create(&row).Error
}

func (r keptRow) movement() Movement {
	m := Movement{ID: r.ID, Title: r.Title, Say: string(r.Say), EN: string(r.EN), You: string(r.You), Seconds: r.Seconds, From: r.Source,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
	_, _ = fmt.Sscan(r.Seed, &m.Seed)
	_ = json.Unmarshal([]byte(r.Take), &m.Take)
	m.Motion, _ = motionOf(string(r.Motion))
	return m
}

// List is every movement kept, the newest first.
func (s Store) List() ([]Movement, error) {
	var rows []keptRow
	if err := s.st.DB.Order("created_at DESC, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Movement, len(rows))
	for i, r := range rows {
		out[i] = r.movement()
	}
	return out, nil
}

// Get is a movement by its id, or by what a scene says ("mine:<id>").
func (s Store) Get(id string) (Movement, bool) {
	id = strings.TrimPrefix(id, looks.MinePrefix)
	var r keptRow
	if !reID.MatchString(id) || s.st.DB.Where("id = ?", id).Take(&r).Error != nil {
		return Movement{}, false
	}
	return r.movement(), true
}

// Find gives a plan the movement a scene says.
func (s Store) Find(does string) (looks.Move, bool) {
	m, ok := s.Get(does)
	return m.Move(), ok
}

// Rename changes the title of a movement; false when there is none.
func (s Store) Rename(id, title string) (Movement, bool, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return Movement{}, false, err
	}
	res := s.st.DB.Model(&keptRow{}).Where("id = ?", id).Updates(map[string]any{"title": title, "updated_at": time.Now().UTC()})
	if res.Error != nil || res.RowsAffected == 0 {
		return Movement{}, false, res.Error
	}
	m, ok := s.Get(id)
	return m, ok, nil
}

// Delete removes a movement; false when there was none. The films that use it keep their copy.
func (s Store) Delete(id string) (bool, error) {
	res := s.st.DB.Where("id = ?", id).Delete(&keptRow{})
	return res.RowsAffected > 0, res.Error
}

// Base64 is the motion as it is kept and exported: the places and then the turns, little-endian floats.
func (m Motion) Base64() string {
	raw := make([]byte, 0, 4*(len(m.Root)+len(m.Turns)))
	for _, list := range [][]float32{m.Root, m.Turns} {
		for _, v := range list {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
		}
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// Said is the movement a sentence names by its title; of two, the one with the longer title.
func (s Store) Said(say string) (Movement, bool) {
	all, err := s.List()
	var out Movement
	for _, m := range all {
		if looks.SaysTitle(say, m.Title) && len(m.Title) > len(out.Title) {
			out = m
		}
	}
	return out, err == nil && out.ID != ""
}
