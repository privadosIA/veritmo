package chatbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"veritmo/internal/platform/media"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/speech/tts"
)

// The reference clip a voice is cloned from: what Chatbox accepts (docs/voices.md of Chatbox) and the sample rate it is converted to.
const (
	MinClipSeconds = 3.0
	MaxClipSeconds = 30.0
	clipRate       = 24000
)

// ClipError is a clip the person gave that cannot be a reference (it says why, and the length when that is the reason).
type ClipError struct {
	Msg     string
	Seconds float64
}

func (e *ClipError) Error() string { return e.Msg }

// Meta is what this program keeps of a voice that the service does not: the seed it is spoken with (so a run is repeatable), the revision of the clip
// (for the cache) and when the person declared that the voice is theirs or its owner agreed.
type Meta struct {
	Seed      uint64 `json:"seed"`
	Rev       string `json:"rev"`
	ConsentAt string `json:"consent_at"`
}

// Library is the folder of reference voices the service reads and what this program keeps beside it (<Dir>.json).
type Library struct {
	// Dir is the voices folder of the service.
	Dir    string
	Runner runner.CommandRunner
	// Now and NewSeed are seams for the tests.
	Now     func() time.Time
	NewSeed func() uint64
	mu      sync.Mutex
}

// metaPath is beside the folder of the voices, also when that folder is a link (the media directory): the index travels with them.
func (l *Library) metaPath() string { return media.Real(l.Dir) + ".json" }

func (l *Library) load() map[string]Meta {
	m := map[string]Meta{}
	if data, err := os.ReadFile(l.metaPath()); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

func (l *Library) save(m map[string]Meta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.metaPath()), 0o755); err != nil {
		return err
	}
	tmp := l.metaPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, l.metaPath())
}

// Meta returns what is kept of a voice.
func (l *Library) Meta(id string) (Meta, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	m, ok := l.load()[id]
	return m, ok
}

// Record keeps the meta of a voice just uploaded: a new seed (the same one when the voice is replaced, so its lines do not change) and the revision of
// the clip. It declares the consent the person gave.
func (l *Library) Record(id string, wav []byte) (Meta, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	all := l.load()
	m := all[id]
	if m.Seed == 0 {
		if l.NewSeed != nil {
			m.Seed = l.NewSeed()
		} else {
			m.Seed = randomSeed()
		}
	}
	sum := sha256.Sum256(wav)
	m.Rev = hex.EncodeToString(sum[:6]) + "." + strconv.FormatUint(m.Seed, 10)
	now := time.Now
	if l.Now != nil {
		now = l.Now
	}
	m.ConsentAt = now().UTC().Format(time.RFC3339)
	all[id] = m
	return m, l.save(all)
}

// Forget drops what is kept of a voice (it is deleted).
func (l *Library) Forget(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	all := l.load()
	if _, ok := all[id]; !ok {
		return nil
	}
	delete(all, id)
	return l.save(all)
}

// Revision is what the cache key of a voice carries (tts.Revision): the clip and the seed, "" for a voice that is not known.
func (l *Library) Revision(voice string) string {
	ref, err := tts.ParseChatbox(voice)
	if err != nil {
		return ""
	}
	m, _ := l.Meta(ref.ID)
	return m.Rev
}

// SeedOf is the seed a voice is spoken with.
func (l *Library) SeedOf(id string) uint64 {
	m, _ := l.Meta(id)
	return m.Seed
}

func randomSeed() uint64 {
	n, err := strconv.ParseUint(hex.EncodeToString(sha256Of(time.Now().String())[:6]), 16, 64)
	if err != nil || n == 0 {
		return 1
	}
	return n
}

func sha256Of(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

// PrepareClip turns the audio a person gave (any format ffmpeg reads) into the WAV the service takes (mono, 24 kHz, 16 bits) and checks that it is of 3 to
// 30 seconds: a longer clip is refused, not cut, because the person chooses which part of a voice speaks for it.
func PrepareClip(ctx context.Context, r runner.CommandRunner, in []byte) ([]byte, float64, error) {
	dir, err := os.MkdirTemp("", "vt-chatbox-clip-*")
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(dir)
	src, dst := filepath.Join(dir, "in"), filepath.Join(dir, "out.wav")
	if err := os.WriteFile(src, in, 0o600); err != nil {
		return nil, 0, err
	}
	if _, err := r.Run(ctx, "ffmpeg", []string{"-v", "error", "-y", "-i", src, "-vn", "-ac", "1", "-ar", strconv.Itoa(clipRate), "-c:a", "pcm_s16le", dst}); err != nil {
		return nil, 0, &ClipError{Msg: "the file is not an audio ffmpeg can read: " + shortErr(err)}
	}
	d, err := probe.Duration(ctx, r, dst)
	if err != nil {
		return nil, 0, &ClipError{Msg: "the length of the clip cannot be read: " + shortErr(err)}
	}
	sec := d.Seconds()
	switch {
	case sec < MinClipSeconds:
		return nil, sec, &ClipError{Msg: fmt.Sprintf("the clip is %.1f s long: a reference voice needs %.0f to %.0f seconds of one person speaking", sec, MinClipSeconds, MaxClipSeconds), Seconds: sec}
	case sec > MaxClipSeconds:
		return nil, sec, &ClipError{Msg: fmt.Sprintf("the clip is %.1f s long: choose the part of %.0f to %.0f seconds that is the voice (a longer clip is not cut for you)", sec, MinClipSeconds, MaxClipSeconds), Seconds: sec}
	}
	wav, err := os.ReadFile(dst)
	return wav, sec, err
}

func shortErr(err error) string {
	var ce *ClipError
	if errors.As(err, &ce) {
		return ce.Msg
	}
	s := err.Error()
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// Voice is a voice of the library as the person sees it. The clip is never part of it.
type Voice struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Language      string   `json:"language"`
	Engine        string   `json:"engine"`
	HasTranscript bool     `json:"has_transcript"`
	Valid         bool     `json:"valid"`
	Problems      []string `json:"problems,omitempty"`
	// ConsentAt is when the person declared that the voice is theirs or its owner agreed.
	ConsentAt string `json:"consent_at,omitempty"`
}

// List reads the library from the folder (it needs no running service): each folder with a voice.json is a voice, valid when its clip is there.
func (l *Library) List() []Voice {
	entries, _ := os.ReadDir(l.Dir)
	l.mu.Lock()
	meta := l.load()
	l.mu.Unlock()
	out := []Voice{}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(l.Dir, e.Name(), "voice.json"))
		if err != nil {
			continue
		}
		var m struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Language   string `json:"language"`
			Engine     string `json:"engine"`
			Clip       string `json:"clip"`
			Transcript string `json:"transcript"`
		}
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		v := Voice{ID: e.Name(), Name: m.Name, Language: m.Language, Engine: m.Engine, HasTranscript: strings.TrimSpace(m.Transcript) != "", Valid: true, ConsentAt: meta[e.Name()].ConsentAt}
		clip := m.Clip
		if clip == "" {
			clip = "reference.wav"
		}
		if fi, err := os.Stat(filepath.Join(l.Dir, e.Name(), filepath.Base(clip))); err != nil || fi.Size() == 0 {
			v.Valid, v.Problems = false, []string{"the reference clip is missing"}
		}
		if m.ID != "" && m.ID != e.Name() {
			v.Valid, v.Problems = false, append(v.Problems, "the id of voice.json is not the name of its folder")
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Get returns a voice of the library.
func (l *Library) Get(id string) (Voice, bool) {
	for _, v := range l.List() {
		if v.ID == id {
			return v, true
		}
	}
	return Voice{}, false
}

// Delete removes a voice and its clip, and what is kept of it. A voice that is not there is not an error.
func (l *Library) Delete(id string) error {
	if !tts.ValidChatboxID(id) {
		return fmt.Errorf("%q is not the id of a voice", id)
	}
	if err := os.RemoveAll(filepath.Join(l.Dir, id)); err != nil {
		return err
	}
	return l.Forget(id)
}
