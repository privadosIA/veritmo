package gestures

// A movement as one file, to take it elsewhere. An imported file is data and never code: each field is checked, one it does not know refuses it, and
// the take is made again from the motion instead of being read.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// What a file of a movement says it is.
const (
	fileKind    = "veritmo-movement"
	fileVersion = 1
	// MaxFile is the largest file read: a motion of 10 s is about 200 KB.
	MaxFile = 1 << 20
	// madeWith says what made the motion.
	madeWith = "kimodo.cpp with Kimodo SOMA RP v1.1 (NVIDIA Open Model License); text read with Meta Llama 3"
)

// File is a movement as it is exported.
type File struct {
	Kind    string  `json:"kind"`
	Version int     `json:"version"`
	Title   string  `json:"title"`
	Say     string  `json:"say"`
	EN      string  `json:"en"`
	You     string  `json:"you"`
	Seed    uint64  `json:"seed"`
	Seconds float64 `json:"seconds"`
	From    string  `json:"from"`
	// Joints and FPS say the shape of Motion: of each moment the hips (3 floats) and then, after all of them, the turns (4 floats a joint).
	Joints int    `json:"joints"`
	FPS    int    `json:"fps"`
	Motion string `json:"motion"`
}

// Export writes a movement as its file.
func Export(m Movement) ([]byte, error) {
	from := m.From
	if from == "" {
		from = madeWith
	}
	return json.MarshalIndent(File{Kind: fileKind, Version: fileVersion, Title: m.Title, Say: m.Say, EN: m.EN, You: m.You, Seed: m.Seed, Seconds: m.Seconds,
		From: from, Joints: skeleton.Joints, FPS: MotionFPS, Motion: m.Motion.Base64()}, "", " ")
}

// Import reads the file of a movement. What it gives is not kept yet: Store.Keep does that.
func Import(raw []byte) (Movement, error) {
	refuse := func(format string, args ...any) (Movement, error) {
		return Movement{}, fmt.Errorf("%w: "+format, append([]any{ErrNotKept}, args...)...)
	}
	if len(raw) > MaxFile {
		return refuse("the file is larger than %d bytes", MaxFile)
	}
	var f File
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&f); err != nil {
		return refuse("it is not the file of a movement: %v", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return refuse("there is something after the movement")
	}
	switch {
	case f.Kind != fileKind:
		return refuse("it is not the file of a movement")
	case f.Version != fileVersion:
		return refuse("it is version %d and this program reads %d", f.Version, fileVersion)
	case f.Joints != skeleton.Joints:
		return refuse("it has %d joints and the figure takes %d", f.Joints, skeleton.Joints)
	case f.FPS != MotionFPS:
		return refuse("it has %d moments a second and takes %d", f.FPS, MotionFPS)
	}
	title, err := cleanTitle(f.Title)
	if err != nil {
		return Movement{}, err
	}
	for name, s := range map[string]string{"say": f.Say, "en": f.EN, "you": f.You, "from": f.From} {
		if !utf8.ValidString(s) || utf8.RuneCountInString(s) > mostText || strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) {
			return refuse("%s is not a text of up to %d characters", name, mostText)
		}
	}
	motion, err := motionOf(f.Motion)
	if err != nil {
		return refuse("%v", err)
	}
	return Movement{Title: title, Say: f.Say, EN: f.EN, You: f.You, Seed: f.Seed, From: f.From, Motion: motion}, nil
}

// motionOf reads what Motion.Base64 writes and checks it.
func motionOf(text string) (Motion, error) {
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return Motion{}, fmt.Errorf("the motion is not base64: %w", err)
	}
	const moment = 3 + 4*skeleton.Joints // floats
	if len(raw) == 0 || len(raw)%(moment*4) != 0 {
		return Motion{}, fmt.Errorf("the motion has %d bytes, not a whole number of moments of %d joints", len(raw), skeleton.Joints)
	}
	all := Floats(raw)
	n := len(all) / moment
	m := Motion{Root: all[: 3*n : 3*n], Turns: all[3*n:]}
	return m, m.Check()
}
