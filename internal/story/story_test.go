package story

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"veritmo/internal/music/director"
)

// fake answers each call with the next reply (the last one repeats); an error reply is returned as an error.
type fake struct {
	replies []string
	calls   []string
}

func (f *fake) Chat(_ context.Context, _, user string, _ int) (string, error) {
	f.calls = append(f.calls, user)
	i := len(f.calls) - 1
	if i >= len(f.replies) {
		i = len(f.replies) - 1
	}
	if strings.HasPrefix(f.replies[i], "ERR:") {
		return "", errors.New(strings.TrimPrefix(f.replies[i], "ERR:"))
	}
	return f.replies[i], nil
}

const treatmentReply = "```json\n" + `{"logline": "Two siblings find a letter.", "look": {"palette": "warm greys", "lens": "35 mm", "era": "today", "grain": "film grain"},
 "arc": "From doubt to relief.", "cast": [{"name": "Luna", "description": "a girl of ten with a yellow raincoat"}, {"name": "Teo", "description": "her older brother, tall, in a grey hoodie"}],
 "places": ["a hallway at night", "the pier in the rain", "a kitchen at dawn"],
 "costumes": [{"member": "Luna", "place": "the pier in the rain", "look": "a yellow raincoat"}]}` + "\n```"

func input(mode string, secs float64) Input {
	return Input{Text: "Luna finds a letter under the door and goes to the pier with Teo.", Mode: mode, Seconds: secs, Language: "es"}
}

func TestTreatReadsTheTreatment(t *testing.T) {
	tr := Treat(context.Background(), &fake{replies: []string{treatmentReply}}, input(ModeNarrative, 0))
	if tr.By != director.ByDirector || len(tr.Cast) != 2 || len(tr.Places()) != 3 || len(tr.Costumes) != 1 || tr.Costumes[0].Member != "Luna" {
		t.Fatalf("treatment: %+v", tr)
	}
	if tr.Approved || tr.Look.Palette != "warm greys" {
		t.Errorf("a treatment is not approved when written: %+v", tr)
	}
}

func TestTreatAsksAgainOnceAndFallsBack(t *testing.T) {
	f := &fake{replies: []string{"I cannot do that", "still not JSON"}}
	tr := Treat(context.Background(), f, input(ModeNarrative, 0))
	if len(f.calls) != 2 || tr.By != director.ByFallback || tr.Note == "" {
		t.Errorf("calls %d, treatment %+v", len(f.calls), tr)
	}
	if !strings.Contains(f.calls[1], "previous answer was not what was asked") {
		t.Errorf("the second ask says what was wrong: %q", f.calls[1])
	}
	// a costume for someone who is not in the cast is a fault that is asked again, and kept (marked) when it stays
	bad := strings.Replace(treatmentReply, `"member": "Luna"`, `"member": "Nobody"`, 1)
	f = &fake{replies: []string{bad}}
	tr = Treat(context.Background(), f, input(ModeNarrative, 0))
	if len(f.calls) != 2 || !strings.Contains(tr.Note, "not in the cast") {
		t.Errorf("calls %d, note %q", len(f.calls), tr.Note)
	}
}

func approved(t *testing.T) Treatment {
	tr := Treat(context.Background(), &fake{replies: []string{treatmentReply}}, input(ModeNarrative, 0))
	tr.Approved = true
	return tr
}

func beatsReply(lines ...string) string {
	return `{"beats": [` + strings.Join(lines, ",") + `]}`
}

const (
	beatTalk = `{"place": 0, "who": ["Luna", "Teo"], "action": "Luna finds the letter.", "lines": [{"who": "Luna", "text": "¿Quién ha dejado esto aquí en la puerta?"}, {"who": "Teo", "text": "No lo sé, ábrelo."}]}`
	beatPier = `{"place": 1, "who": ["Luna"], "action": "Luna on the pier.", "seconds": 6}`
)

func TestWriteBeatsTimedWithinFifteenPercent(t *testing.T) {
	tr := approved(t)
	// beatTalk: (9+4 words)/2.6 ≈ 5.0 + 0.4 + 0.6 ≈ 6 s, plus 6 s of the pier: about 12 s
	good := &fake{replies: []string{beatsReply(beatTalk, beatPier)}}
	in := input(ModeTimed, 12)
	p := WriteBeats(context.Background(), good, tr, in)
	if len(good.calls) != 1 || len(p.Beats) != 2 || p.By != director.ByDirector {
		t.Fatalf("a good plan is asked once: %d calls, %+v", len(good.calls), p)
	}
	if got := Planned(p.Beats); got < 12*0.85 || got > 12*1.15 {
		t.Errorf("planned %.1f s", got)
	}
	// a plan that is too long is asked again once with the faults, and the second one is kept
	f := &fake{replies: []string{beatsReply(beatTalk, beatPier, beatPier, beatPier), beatsReply(beatTalk, beatPier)}}
	p = WriteBeats(context.Background(), f, tr, in)
	if len(f.calls) != 2 || len(p.Beats) != 2 || !strings.Contains(f.calls[1], "add up to") {
		t.Errorf("rewritten once: %d calls, %d beats", len(f.calls), len(p.Beats))
	}
	// when the second is no better, it is kept and the fault is said
	f = &fake{replies: []string{beatsReply(beatTalk, beatPier, beatPier, beatPier)}}
	p = WriteBeats(context.Background(), f, tr, in)
	if len(f.calls) != 2 || !strings.Contains(p.Note, "add up to") {
		t.Errorf("kept with its fault: %d calls, note %q", len(f.calls), p.Note)
	}
}

func TestWriteBeatsFindsALineWithNoSpeakerAndTooManyPeople(t *testing.T) {
	tr := approved(t)
	noSpeaker := `{"place": 0, "who": ["Luna"], "action": "x", "lines": [{"who": "Teo", "text": "Hola."}, {"who": "", "text": "Adiós."}]}`
	f := &fake{replies: []string{beatsReply(noSpeaker)}}
	p := WriteBeats(context.Background(), f, tr, input(ModeNarrative, 0))
	if len(f.calls) != 2 {
		t.Fatalf("a fault is asked again once: %d calls", len(f.calls))
	}
	review := strings.Join(p.Beats[0].Review, "; ")
	if !strings.Contains(review, `spoken by "Teo", who is not in the scene`) || !strings.Contains(review, "no speaker") {
		t.Errorf("the faults are marked in the review of the beat: %q", review)
	}
	crowd := `{"place": 0, "who": ["Luna","Teo","Ana","Bo","Cy"], "action": "x"}`
	fs := FaultsOf(tr, input(ModeNarrative, 0), []Beat{mustBeat(t, crowd)})
	if len(fs) < 1 || !strings.Contains(strings.Join(fs, ";"), "5 people") {
		t.Errorf("too many people: %v", fs)
	}
	long := mustBeat(t, fmt.Sprintf(`{"place": 0, "who": ["Luna"], "action": "x", "lines": [{"who": "Luna", "text": %q}]}`, strings.Repeat("a", 221)))
	if fs := FaultsOf(tr, input(ModeNarrative, 0), []Beat{long}); !strings.Contains(strings.Join(fs, ";"), "at most 220") {
		t.Errorf("a long line: %v", fs)
	}
}

func mustBeat(t *testing.T, raw string) Beat {
	t.Helper()
	b, err := parseBeats(`{"beats": [` + raw + `]}`)
	if err != nil {
		t.Fatal(err)
	}
	return b[0]
}

func TestWriteBeatsWithNoModelIsAFallbackNote(t *testing.T) {
	p := WriteBeats(context.Background(), &fake{replies: []string{"ERR:no model"}}, approved(t), input(ModeNarrative, 0))
	if p.By != director.ByFallback || len(p.Beats) != 0 || p.Note == "" {
		t.Errorf("%+v", p)
	}
}

func TestInputValidation(t *testing.T) {
	for name, in := range map[string]Input{
		"empty":     {Mode: ModeNarrative, Language: "es"},
		"mode":      {Text: "x", Mode: "long", Language: "es"},
		"too short": {Text: "x", Mode: ModeTimed, Seconds: 3, Language: "es"},
		"language":  {Text: "x", Mode: ModeNarrative},
	} {
		if in.Valid() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := input(ModeTimed, 60).Valid(); err != nil {
		t.Error(err)
	}
}

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	tr := approved(t)
	st := State{Input: input(ModeNarrative, 0), Treatment: &tr, Plan: &Plan{Beats: []Beat{mustBeat(t, beatTalk)}}}
	if err := st.Save(dir); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || got.Treatment == nil || got.Treatment.Costumes[0].Member != "Luna" || len(got.Plan.Beats) != 1 || got.Treatment.Cast[1].Name != "Teo" {
		t.Errorf("%+v %v", got, err)
	}
	if empty, err := Load(t.TempDir()); err != nil || empty.Treatment != nil {
		t.Errorf("a project with no story: %+v %v", empty, err)
	}
}

func TestCostumeFor(t *testing.T) {
	tr := approved(t)
	if c, ok := tr.CostumeFor("luna", "The pier in the rain", 2); !ok || c.Look != "a yellow raincoat" {
		t.Errorf("costume on the pier: %+v %v", c, ok)
	}
	if _, ok := tr.CostumeFor("Luna", "a kitchen at dawn", 3); ok {
		t.Error("a member without a costume there wears what the cast says")
	}
	tr.Costumes = append(tr.Costumes, Costume{Member: "Teo", FromBeat: 2, ToBeat: 3, Look: "a suit"})
	if _, ok := tr.CostumeFor("Teo", "anywhere", 3); !ok {
		t.Error("a stretch of beats covers its end")
	}
	if _, ok := tr.CostumeFor("Teo", "anywhere", 4); ok {
		t.Error("a stretch of beats stops")
	}
}

func TestFoldGendersTellsTheModelWhoToDrawAndIsIdempotent(t *testing.T) {
	tr := Treatment{Genders: map[string]string{"Teo": GenderMale, "Luna": GenderFemale, "Ana": GenderFemale, "Max": ""}}
	tr.Cast = []director.CastMember{
		{Name: "Teo", Description: "rugged, short dark hair, a wool sweater"},
		{Name: "Luna", Description: "a girl of ten with a yellow raincoat"}, // already says it
		{Name: "Ana", Description: "tall, grey hair"},
		{Name: "Max", Description: "a figure in a coat"}, // the story does not say
	}
	tr.FoldGenders()
	tr.FoldGenders()
	got := []string{tr.Cast[0].Description, tr.Cast[1].Description, tr.Cast[2].Description, tr.Cast[3].Description}
	want := []string{"a man, rugged, short dark hair, a wool sweater", "a girl of ten with a yellow raincoat", "a woman, tall, grey hair", "a figure in a coat"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %q want %q", i, got[i], want[i])
		}
	}
}

func TestTreatmentNeedsEveryCharacterToHaveAName(t *testing.T) {
	tr := approved(t)
	tr.Cast[1].Name = "  "
	if err := tr.Valid(); err == nil || !strings.Contains(err.Error(), "has no name") {
		t.Errorf("a character with no name: %v", err)
	}
}

func TestThePromptsOfAShotAskForOneCalmActionOnce(t *testing.T) {
	tr := approved(t)
	shot := Shot{Beat: 0, Who: []string{tr.Cast[0].Name}, Action: "she waits"}
	parts := map[int]int{}
	ask := func(video string) map[string][]string {
		got := map[string]director.Prompts{shot.ID(0): {ImagePrompt: "a woman at a window", VideoPrompt: video, ShotSize: "medium", Cast: shot.Who}}
		return checkPrompts(tr, []Shot{shot}, parts, got)
	}
	if f := ask("She lifts her cup and looks out of the window."); len(f) != 0 {
		t.Errorf("one action is fine: %v", f)
	}
	for _, bad := range []string{"She nods again and again.", "He keeps tapping the table", "she waves back and forth", "he nods several times"} {
		if f := ask(bad); len(f) == 0 || !strings.Contains(strings.Join(f[shot.ID(0)], " "), "repeats") {
			t.Errorf("%q repeats an action and must be a fault: %v", bad, f)
		}
	}
	long := strings.Repeat("she walks ", 16)
	if f := ask(long); len(f) == 0 || !strings.Contains(strings.Join(f[shot.ID(0)], " "), "words") {
		t.Errorf("a long movement asks for more than one action: %v", f)
	}
}

func TestTheDirectorIsToldWhereThePeopleLookAndNotToRepeat(t *testing.T) {
	for _, want := range []string{"ONE action", "never a loop", "faces stay calm", "where they look", "never into the lens"} {
		if !strings.Contains(promptsSystem, want) {
			t.Errorf("the system prompt of the director must say %q", want)
		}
	}
	if f := repeatedAction.FindString(FallbackPrompts(approved(t), Shot{Who: []string{"x"}}).VideoPrompt); f != "" {
		t.Errorf("the fallback movement must not repeat: %q", f)
	}
}
