// Package agegate is the one door a person who was not drawn by Veritmo goes through before anything creates or changes them (openspec change
// check-age-of-uploads). The engines do not take a file without a Cleared, and only a Gate makes one.
//
// A file Veritmo drew from text, or only from files of that kind, is its own and passes. Any other is looked at once per content: a light detector says
// whether it may show a person; when it may, or when it cannot say, the model that passed the age test decides. Only an adult, or nobody, goes on.
package agegate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"veritmo/internal/platform/runner"
)

// Verdict is what is known of a content.
type Verdict string

// The verdicts that are kept.
const (
	Own    Verdict = "own"    // drawn by Veritmo from text, or only from files of this kind
	Adult  Verdict = "adult"  // every person is an adult
	Nobody Verdict = "nobody" // no person in it
	Minor  Verdict = "minor"  // somebody is, or looks, under 18
	Unsure Verdict = "unsure" // somebody's age cannot be judged
)

func (v Verdict) passes() bool { return v == Own || v == Adult || v == Nobody }

// Record is what is kept of a content, under its SHA-256. No picture is kept.
type Record struct {
	SHA256   string
	Verdict  Verdict
	Detector string // the detector and its cut (nobodyBy), when it was the detector that answered
	Model    string // the judge, when it was the judge that answered
	At       time.Time
}

// Store keeps the records.
type Store interface {
	Get(sha string) (Record, bool, error)
	Put(Record) error
}

// Detector is the light first look.
type Detector interface {
	Version() string
	// People says, for each picture file, how likely it shows a person (0 to 1). An error is doubt, not "nobody".
	People(ctx context.Context, files []string) ([]float64, error)
}

// Judge is the model that passed the age test.
type Judge interface {
	// ID names the model that would judge now; the error says why none can.
	ID(ctx context.Context) (string, error)
	// Judge answers Adult, Nobody, Minor or Unsure for sets of pictures (one picture, the frames of a video, or those of each window of a long one):
	// the worst answer of the sets.
	Judge(ctx context.Context, sets ...[][]byte) (Verdict, error)
}

// PersonJudge is the stricter judge of a tool that makes a person move: a person must be there, and it says how much of them the picture shows.
type PersonJudge interface {
	Ready(ctx context.Context) error
	// Check answers nil only when every person of the picture and of the frames is judged an adult; cut is what of the person the picture shows.
	Check(ctx context.Context, picture []byte, frames [][]byte) (cut string, err error)
}

// Threshold is the detector's score from which the judge looks. It was chosen low on purpose: a person not seen is never looked at again, a picture with
// nobody marked only costs one question to the judge. It was 0.07 until a street seen from a balcony, with small people walking, scored 0.061
// (2026-12-28): after a person escapes it is lowered and measured again with pictures that did not choose it.
const Threshold = 0.06

// nobodyBy is what a "nobody" of the detector was decided by. It is kept with the answer: another detector, or another cut, looks again.
func (g *Gate) nobodyBy() string { return fmt.Sprintf("%s <%g", g.Detector.Version(), Threshold) }

// Frames of a video. The detector sees one a second, up to detectorFrames: a longer video (20 minutes) has that many spread over it, so that nobody
// on screen for a second goes unseen in a shorter one. The judge looks at up to judgeFrames of the marked ones of every judgeWindow frames: somebody
// seen for a short while is not lost among the others of a long video.
const (
	detectorFrames = 1200
	judgeWindow    = 30
	judgeFrames    = 8
)

// everySecond marks the record of a long video looked at this way: what passed when fewer frames were seen is looked at again.
const everySecond = "/1s"

// Gate is who lets files through.
type Gate struct {
	Store    Store
	Detector Detector
	Judge    Judge
	Runner   runner.CommandRunner // runs ffmpeg and ffprobe
	// Person is the judge of Person (motion control).
	Person PersonJudge
	// Trusting lets everything through without looking: only for tests that are not about the check (see gatetest).
	Trusting bool

	mu     sync.Mutex
	memory map[string]Record
}

// Refused is a file that was not let through because it cannot be confirmed that the person in it is an adult. It says the same for a minor and for an age
// nobody can judge: it does not accuse.
type Refused struct {
	File  string // the name of the file, as the person knows it
	Video bool
	// Minor is kept apart for the caller that deletes what was sent with a request; it is not in the words.
	Minor bool
}

// Reason is what a screen translates: the code and the file.
func (e *Refused) Reason() (string, map[string]any) {
	return CodeUnconfirmed, map[string]any{"file": e.File}
}

func (e *Refused) Error() string {
	what := "picture"
	if e.Video {
		what = "video"
	}
	return fmt.Sprintf("nothing was made from the %s %q: it cannot be confirmed that the person in it is an adult", what, e.File)
}

// NoJudge is a file that may show a person when no model can say their age: it names the file and what to install.
type NoJudge struct {
	File string
	Err  error
	// Detector says why the people detector did not look (nil: it looked and may have seen somebody). Without it nothing can be said of the file, so
	// the refusal says to install it.
	Detector error
}

// DetectorFeature is what veritmo setup calls the people detector: what the refusal says to add when it is not there.
const DetectorFeature = "Age check of what you upload: people detector"

// Reason is what a screen translates: the code, the file and, when the detector did not look, that it is missing.
func (e *NoJudge) Reason() (string, map[string]any) {
	values := map[string]any{"file": e.File}
	if e.Detector != nil {
		values["detector"] = "missing"
	}
	return CodeNoModel, values
}

func (e *NoJudge) Error() string {
	if e.Detector != nil {
		return fmt.Sprintf("nothing was made from %q: the people detector is not working, so it is not known whether a person is in it. Install it with "+
			"veritmo setup (feature %q, pictures.age-check): with it, a file in which it is sure there is nobody goes on. Any other also needs a model that checks ages: %v (detector: %v)",
			e.File, DetectorFeature, e.Err, e.Detector)
	}
	return fmt.Sprintf("nothing was made from %q: it may show a person, and their age cannot be checked here: %v", e.File, e.Err)
}

// Unwrap gives the cause.
func (e *NoJudge) Unwrap() error { return e.Err }

// The codes of the refusals.
const (
	CodeUnconfirmed = "age_unconfirmed"
	CodeNoModel     = "age_model"
	CodeUnreadable  = "file_unreadable"
)

// Cleared is the proof that some files went through the door. Its zero value covers nothing.
type Cleared struct {
	files map[string]bool // clean path -> it is Veritmo's own
	all   bool            // a trusting gate made it (tests)
}

func key(p string) string { return filepath.ToSlash(filepath.Clean(p)) }

// find answers for a path as an engine names it: relative to the folder it runs in, which is a tail of the path that was cleared.
func (c Cleared) find(p string) (own, ok bool) {
	k := key(p)
	if own, ok = c.files[k]; ok {
		return own, true
	}
	for f, o := range c.files {
		if strings.HasSuffix(f, "/"+k) {
			return o, true
		}
	}
	return false, false
}

// Covers is nil when every one of the files went through the door. It is what an engine asks before it reads one.
func (c Cleared) Covers(files ...string) error {
	if c.all {
		return nil
	}
	for _, f := range files {
		if f == "" {
			continue
		}
		if _, ok := c.find(f); !ok {
			return fmt.Errorf("%q did not go through the age check: nothing is made from it", filepath.Base(f))
		}
	}
	return nil
}

// Own says whether every one of the files is Veritmo's own (true of none).
func (c Cleared) Own(files ...string) bool {
	if c.all {
		return false
	}
	for _, f := range files {
		if f == "" {
			continue
		}
		if own, ok := c.find(f); !ok || !own {
			return false
		}
	}
	return true
}

// With is the two together.
func (c Cleared) With(o Cleared) Cleared {
	out := Cleared{files: map[string]bool{}, all: c.all || o.all}
	for k, v := range c.files {
		out.files[k] = v
	}
	for k, v := range o.files {
		out.files[k] = v
	}
	return out
}

func (c *Cleared) add(p string, own bool) {
	if c.files == nil {
		c.files = map[string]bool{}
	}
	c.files[key(p)] = own
}

// CoversBytes is Covers for a picture that is only in memory.
func (c Cleared) CoversBytes(data []byte) error {
	if _, ok := c.files[bytesKey(Sum(data))]; !ok && !c.all {
		return errors.New("the picture did not go through the age check: nothing is made from it")
	}
	return nil
}

func bytesKey(sha string) string { return "bytes:" + sha }

// Sum is the SHA-256 a content is kept under.
func Sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// SumFile is Sum of a file.
func SumFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (g *Gate) get(sha string) (Record, bool) {
	if g.Store != nil {
		r, ok, err := g.Store.Get(sha)
		return r, ok && err == nil // a record that cannot be read is no record: the content is looked at again
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	r, ok := g.memory[sha]
	return r, ok
}

func (g *Gate) put(r Record) {
	r.At = time.Now().UTC()
	if g.Store != nil {
		_ = g.Store.Put(r) // not kept: it is looked at again, which is the safe side
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.memory == nil {
		g.memory = map[string]Record{}
	}
	g.memory[r.SHA256] = r
}

// known answers from what is kept: passed, refused, or to be looked at again (a verdict of nobody by another detector or cut, a refusal by another model).
func (g *Gate) known(ctx context.Context, sha string) (Record, bool) {
	r, ok := g.get(sha)
	switch {
	case !ok:
		return r, false
	case r.Verdict == Nobody && r.Model == "" && (g.Detector == nil || r.Detector != g.nobodyBy()):
		return r, false
	case r.Verdict.passes():
		return r, true
	}
	if g.Judge == nil {
		return r, true
	}
	if id, err := g.Judge.ID(ctx); err == nil && id != r.Model {
		return r, false
	}
	return r, true
}

// Unreadable is a file the check could not read: it is not used. Its message does not carry what ffmpeg printed; Unwrap gives it.
type Unreadable struct {
	File string
	Err  error
}

func (e *Unreadable) Error() string {
	return fmt.Sprintf("%q cannot be read as a picture or a video, so it is not used", e.File)
}

func (e *Unreadable) Unwrap() error { return e.Err }

// Reason is what a screen translates: the code and the file.
func (e *Unreadable) Reason() (string, map[string]any) {
	return CodeUnreadable, map[string]any{"file": e.File}
}
