// Package kit keeps kits of one-shots: the short sounds (a kick, a snare, a hat) a step pattern plays. A sound comes from a prompt, from the drums of a
// song or from an upload, and is cut to a single hit, trimmed, faded and evened. The cutting is pure Go on mono samples (spec song-patterns, D2).
package kit

import (
	"errors"
	"fmt"
	"regexp"
	"sort"

	"veritmo/internal/platform/licence"
)

// Rate is the sample rate of every sound of a kit.
const Rate = 44100

// Kind is what a sound is for. A pattern row plays a sound of any kind; the kind only helps to choose and to class.
type Kind string

// The kinds of a kit.
const (
	Kick  Kind = "kick"
	Snare Kind = "snare"
	Clap  Kind = "clap"
	Hat   Kind = "hat"
	Tom   Kind = "tom"
	Perc  Kind = "perc"
	Other Kind = "other"
)

// Kinds lists them in the order a kit shows them.
var Kinds = []Kind{Kick, Snare, Clap, Hat, Tom, Perc, Other}

// ParseKind reads a kind; an empty one is Other.
func ParseKind(s string) (Kind, error) {
	if s == "" {
		return Other, nil
	}
	for _, k := range Kinds {
		if string(k) == s {
			return k, nil
		}
	}
	return "", fmt.Errorf("kind: %q is not one of kick, snare, clap, hat, tom, perc, other", s)
}

// Where a sound came from.
const (
	OriginGenerated = "generated" // made from a prompt by a model (Model says which)
	OriginSong      = "song"      // cut from the drums of a song (Song says which)
	OriginUploaded  = "uploaded"  // a file the person gave
)

// Sound is one one-shot of a kit; its audio is a mono WAV of Rate samples a second kept beside the kit's manifest.
type Sound struct {
	Name    string  `json:"name"`
	Kind    Kind    `json:"kind"`
	Origin  string  `json:"origin"`
	Model   string  `json:"model,omitempty"`  // the model that made it (generated)
	Prompt  string  `json:"prompt,omitempty"` // what it was asked for (generated)
	Song    string  `json:"song,omitempty"`   // the song it was cut from, as "<project>/<track>" (song)
	Seconds float64 `json:"seconds"`
	Peak    float64 `json:"peak_db"`
	// Licence is what the source of the sound allows. The server adds it to what it answers; it is not kept in the kit.
	Licence *licence.Terms `json:"licence,omitempty"`
}

// Kit is a named set of one-shots.
type Kit struct {
	Name   string  `json:"name"`
	Sounds []Sound `json:"sounds"`
}

// Limits of a kit.
const (
	MaxSounds       = 64
	MaxUploadSecond = 5.0
	// MinHitSeconds is the shortest sound that can be a hit; below it a file is a click.
	MinHitSeconds = 0.02
)

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// ErrName is returned for a name that cannot be a kit or a sound.
var ErrName = errors.New("the name must be 1 to 40 characters: lower-case letters, digits and hyphens, starting with a letter or a digit")

// CheckName says whether a kit or a sound can have the name.
func CheckName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("%w (got %q)", ErrName, name)
	}
	return nil
}

// Sound finds a sound by name.
func (k Kit) Sound(name string) (Sound, bool) {
	for _, s := range k.Sounds {
		if s.Name == name {
			return s, true
		}
	}
	return Sound{}, false
}

// Sorted returns the sounds by kind (the order of Kinds) and then by name.
func (k Kit) Sorted() []Sound {
	out := append([]Sound(nil), k.Sounds...)
	rank := map[Kind]int{}
	for i, kd := range Kinds {
		rank[kd] = i
	}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Kind] != rank[out[j].Kind] {
			return rank[out[i].Kind] < rank[out[j].Kind]
		}
		return out[i].Name < out[j].Name
	})
	return out
}
