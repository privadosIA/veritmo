package story

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/music/director"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

var testVoices = map[string]Voice{"Luna": {Voice: "voices/luna.onnx"}, "Teo": {Voice: "voices/teo.onnx"}}

func measured(luna, teo float64, lunaText, teoText string) Durations {
	return Durations{DurationKey(testVoices["Luna"], lunaText): luna, DurationKey(testVoices["Teo"], teoText): teo}
}

func TestShotsTwoSpeakersInOneShot(t *testing.T) {
	// Luna 2.1 s and Teo 1.4 s: the shot lasts 2.1 + 0.4 + 1.4 + 0.6
	b := []Beat{{Place: 0, Who: []string{"Luna", "Teo"}, Action: "x", Lines: []Line{{"Luna", "Who is it?"}, {"Teo", "Open it."}}}}
	shots := Shots(b, testVoices, measured(2.1, 1.4, "Who is it?", "Open it."))
	if len(shots) != 1 || !near(shots[0].Seconds, 4.5) || len(shots[0].Lines) != 2 {
		t.Fatalf("%+v", shots)
	}
	cues := Cues(shots, testVoices, measured(2.1, 1.4, "Who is it?", "Open it."))
	if len(cues) != 2 || !near(cues[0].Start, 0) || !near(cues[1].Start, 2.5) || !near(cues[1].End, 3.9) || cues[1].Who != "Teo" {
		t.Errorf("cues %+v", cues)
	}
}

func TestShotsALongSpeechIsSplitAtALineBoundary(t *testing.T) {
	// 14 s of speech in three lines (5 + 5 + 4): the first two do not fit in 10 s with their pause, so the beat is two shots with the same place and people
	b := []Beat{{Place: 2, Who: []string{"Luna", "Teo"}, Action: "they argue", Lines: []Line{{"Luna", "one"}, {"Teo", "two"}, {"Luna", "three"}}}}
	m := Durations{DurationKey(testVoices["Luna"], "one"): 5, DurationKey(testVoices["Teo"], "two"): 5, DurationKey(testVoices["Luna"], "three"): 4}
	shots := Shots(b, testVoices, m)
	if len(shots) != 2 {
		t.Fatalf("%d shots: %+v", len(shots), shots)
	}
	if len(shots[0].Lines) != 1 || len(shots[1].Lines) != 2 {
		// 5 + 0.4 + 5 = 10.4 > 10: the second line goes to the next shot, with the third (5 + 0.4 + 4 = 9.4)
		t.Errorf("lines by shot: %d and %d", len(shots[0].Lines), len(shots[1].Lines))
	}
	for _, s := range shots {
		if s.Place != 2 || len(s.Who) != 2 || s.Action != "they argue" || s.Beat != 0 {
			t.Errorf("a part shares the beat's place, people and action: %+v", s)
		}
	}
	parts := PartsOf(shots)
	if shots[0].ID(parts[0]) != "b01a" || shots[1].ID(parts[0]) != "b01b" {
		t.Errorf("ids %q %q", shots[0].ID(parts[0]), shots[1].ID(parts[0]))
	}
	if !near(shots[0].Seconds, 5.6) || !near(shots[1].Seconds, 5+0.4+4+0.6) {
		t.Errorf("seconds %v %v", shots[0].Seconds, shots[1].Seconds)
	}
}

func TestShotsALongLineIsSplitAtItsLastPause(t *testing.T) {
	text := "I walked all the way to the pier, in the rain, and nobody was there; then the letter fell out of my coat, and I knew."
	b := []Beat{{Place: 0, Who: []string{"Luna"}, Action: "x", Lines: []Line{{"Luna", text}}}}
	shots := Shots(b, testVoices, Durations{DurationKey(testVoices["Luna"], text): 14})
	if len(shots) < 2 {
		t.Fatalf("a line of 14 s is more than a shot: %d", len(shots))
	}
	var joined []string
	for _, s := range shots {
		if len(s.Lines) != 1 || s.Lines[0].Who != "Luna" {
			t.Errorf("each part is Luna's: %+v", s)
		}
		joined = append(joined, s.Lines[0].Text)
		if speech := s.Seconds - 0.6; speech > MaxSpeechSeconds+1e-9 {
			t.Errorf("a part has %.1f s of speech", speech)
		}
	}
	if strings.Join(joined, " ") != text {
		t.Errorf("the parts say what the line says: %q", joined)
	}
	if !strings.HasSuffix(shots[0].Lines[0].Text, ",") && !strings.HasSuffix(shots[0].Lines[0].Text, ";") {
		t.Errorf("it is cut at a pause: %q", shots[0].Lines[0].Text)
	}
}

func TestShotsASilentBeatLastsItsSeconds(t *testing.T) {
	shots := Shots([]Beat{{Action: "the rain", Seconds: 6}, {Action: "a door"}}, nil, nil)
	if len(shots) != 2 || shots[0].Seconds != 6 || shots[1].Seconds != SilentSeconds || shots[0].Lines != nil {
		t.Errorf("%+v", shots)
	}
	cues := Cues(shots, nil, nil)
	if len(cues) != 0 {
		t.Errorf("a silent shot has no cues: %+v", cues)
	}
}

func TestSceneLinesNeedAVoiceForEachSpeaker(t *testing.T) {
	s := Shot{Lines: []Line{{"Luna", "hi"}, {"Teo", "hello"}}}
	lines, err := s.SceneLines(map[string]Voice{"Luna": {Voice: "voices/a.onnx"}, "Teo": {Voice: "voices/b.onnx", Speaker: 1}})
	if err != nil || len(lines) != 2 || lines[0].Voice != "voices/a.onnx" || lines[0].Speaker != nil || *lines[1].Speaker != 1 || lines[1].Who != "Teo" {
		t.Errorf("%+v %v", lines, err)
	}
	if _, err := s.SceneLines(map[string]Voice{"Luna": {Voice: "voices/a.onnx"}}); err == nil || !strings.Contains(err.Error(), "Teo has no voice") {
		t.Errorf("a missing voice is said by name: %v", err)
	}
}

func TestSubtitlesShowEachLineWhileItIsSpoken(t *testing.T) {
	ass := Subtitles([]Cue{{Who: "Luna", Text: "Who is it?", Start: 0, End: 2.1}, {Who: "Teo", Text: "Open it.", Start: 2.5, End: 3.9}}, 1280, 720)
	if strings.Count(ass, "Dialogue:") != 2 || !strings.Contains(ass, "Who is it?") || !strings.Contains(ass, "0:00:02.50") {
		t.Errorf("%s", ass)
	}
}

func TestAssignVoicesByTheGenderTheStorySays(t *testing.T) {
	infos := []VoiceInfo{
		{File: "voices/es_ES-sharvard-medium.onnx", Language: "es_ES", Speakers: []SpeakerInfo{{ID: 0, Name: "M", Gender: GenderMale}, {ID: 1, Name: "F", Gender: GenderFemale}}},
		{File: "voices/es_AR-daniela-high.onnx", Language: "es_AR", Gender: GenderFemale},
		{File: "voices/es_ES-davefx-medium.onnx", Language: "es_ES"},
		{File: "voices/en_US-amy-medium.onnx", Language: "en_US", Gender: GenderFemale},
	}
	tr := Treatment{Treatment: director.Treatment{Cast: []director.CastMember{{Name: "Luna"}, {Name: "Teo"}, {Name: "Ana"}}}, Genders: map[string]string{"Luna": GenderFemale, "Teo": GenderMale}}
	a := Assign(tr, infos, "es")
	if len(a.Missing) != 0 {
		t.Fatalf("%+v", a)
	}
	luna, teo := a.Voices["Luna"], a.Voices["Teo"]
	if luna.Voice == "" || teo.Voice == "" || luna == teo {
		t.Errorf("each has a voice of their own: %+v", a.Voices)
	}
	cands := Candidates(infos, "es")
	genderOf := func(v Voice) string {
		for _, c := range cands {
			if c.Voice == v.Voice && c.Speaker == v.Speaker {
				return c.Gender
			}
		}
		return "?"
	}
	if genderOf(luna) != GenderFemale || genderOf(teo) != GenderMale {
		t.Errorf("Luna %+v (%s) and Teo %+v (%s)", luna, genderOf(luna), teo, genderOf(teo))
	}
	for name, v := range a.Voices {
		if strings.HasPrefix(v.Voice, "voices/en_") {
			t.Errorf("%s has a voice of another language", name)
		}
	}
	// the name says nothing: with no gender in the story, any voice does
	if a.Voices["Ana"].Voice == "" {
		t.Error("a character the story says nothing of still has a voice")
	}
}

func TestAssignNothingInstalledForTheLanguage(t *testing.T) {
	tr := Treatment{Treatment: director.Treatment{Cast: []director.CastMember{{Name: "Luna"}}}}
	a := Assign(tr, []VoiceInfo{{File: "voices/en_US-amy-medium.onnx", Language: "en_US"}}, "es")
	if len(a.Missing) != 1 || a.Missing[0] != "Luna" || len(a.Voices) != 0 {
		t.Errorf("%+v", a)
	}
	// the right gender is missing: the member gets the other and the note says it
	tr.Genders = map[string]string{"Luna": GenderMale}
	a = Assign(tr, []VoiceInfo{{File: "voices/es_AR-daniela-high.onnx", Language: "es_AR", Gender: GenderFemale}}, "es")
	if a.Voices["Luna"].Voice == "" || len(a.Notes) != 1 || !strings.Contains(a.Notes[0], "no male voice") {
		t.Errorf("%+v", a)
	}
	// more characters than voices: they share and the note says it
	tr = Treatment{Treatment: director.Treatment{Cast: []director.CastMember{{Name: "A"}, {Name: "B"}}}}
	a = Assign(tr, []VoiceInfo{{File: "voices/es_ES-davefx-medium.onnx", Language: "es_ES"}}, "es_ES")
	if len(a.Voices) != 2 || len(a.Notes) != 1 || !strings.Contains(a.Notes[0], "shares the voice") {
		t.Errorf("%+v", a)
	}
}

func TestOfferGroupsByGender(t *testing.T) {
	o := Offer([]VoiceInfo{
		{File: "voices/es_ES-sharvard-medium.onnx", Language: "es_ES", Speakers: []SpeakerInfo{{ID: 0, Gender: GenderMale}, {ID: 1, Gender: GenderFemale}}},
		{File: "voices/es_ES-davefx-medium.onnx", Language: "es_ES"},
	}, "es")
	if len(o.Female) != 1 || len(o.Male) != 1 || len(o.Unspoken) != 1 || o.Female[0].Speaker != 1 {
		t.Errorf("%+v", o)
	}
}

func TestCheckVoices(t *testing.T) {
	tr := Treatment{Treatment: director.Treatment{Cast: []director.CastMember{{Name: "Luna"}, {Name: "Teo"}, {Name: "Mute"}}}}
	plan := Plan{Beats: []Beat{{Lines: []Line{{"Luna", "a"}, {"Teo", "b"}}}}}
	got := CheckVoices(tr, plan, map[string]Voice{"Luna": {Voice: "voices/gone.onnx"}}, []VoiceInfo{{File: "voices/a.onnx"}})
	if len(got) != 2 || !strings.Contains(got[0], "not installed") || !strings.Contains(got[1], "Teo speaks and has no voice") {
		t.Errorf("%v", got)
	}
}

func TestReadVoices(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("es_ES-sharvard-medium.onnx", "x")
	write("es_ES-sharvard-medium.onnx.json", `{"language":{"code":"es_ES"},"num_speakers":2,"speaker_id_map":{"M":0,"F":1}}`)
	write("en_US-amy-medium.onnx", "x")
	write("en_US-amy-medium.onnx.json", `{"num_speakers":1}`)
	write("lonely.onnx", "x") // no config: it does not run
	got := ReadVoices(dir, "voices/", func(f string) string {
		if strings.HasPrefix(f, "en_US-amy") {
			return GenderFemale
		}
		return ""
	})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	amy, sharvard := got[0], got[1]
	if amy.File != "voices/en_US-amy-medium.onnx" || amy.Language != "en_US" || amy.Gender != GenderFemale || len(amy.Speakers) != 0 {
		t.Errorf("amy %+v", amy)
	}
	if sharvard.Language != "es_ES" || len(sharvard.Speakers) != 2 || sharvard.Speakers[0].Gender != GenderMale || sharvard.Speakers[1].Gender != GenderFemale {
		t.Errorf("sharvard %+v", sharvard)
	}
}
