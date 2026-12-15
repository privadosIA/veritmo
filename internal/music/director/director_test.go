package director

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"veritmo/internal/music/chop"
)

// fake is a model that answers from a script, one reply per call, and remembers what it was asked.
type fake struct {
	replies []string
	errs    []error
	asked   []string
	systems []string
}

func (f *fake) Chat(_ context.Context, system, user string, _ int) (string, error) {
	i := len(f.asked)
	f.asked, f.systems = append(f.asked, user), append(f.systems, system)
	if i < len(f.errs) && f.errs[i] != nil {
		return "", f.errs[i]
	}
	if i < len(f.replies) {
		return f.replies[i], nil
	}
	return "", errors.New("no more replies")
}

func (f *fake) Who() (string, string) { return "gemini", "flash-test" }

var song = Song{Title: "Night Bus", Style: "indie folk with warm synths, female vocals", Lyrics: "[Verse 1]\nthe bus crosses the city\n[Chorus]\nlight me home",
	Sections: []string{"Verse 1", "Chorus"}, Idea: "a driver who never gets off"}

const goodTreatment = "```json\n" + `{"logline": "A night bus crosses a city asleep.", "look": {"palette": "deep blue and sodium orange", "lens": "35 mm anamorphic", "era": "the 1990s", "grain": "heavy film grain"}, "arc": "Quiet windows in the verses, the whole city lights up in the choruses.", "cast": [{"name": "Driver", "description": "a young woman in a green cap who drives the night bus", "singer": true}, {"name": "Child", "description": "a boy asleep on the back seat"}], "sets": ["the night bus at the terminus", "an empty street under the rain", "the depot at dawn", "a crowded bar window"]}` + "\n```"

// treatment is the approved one the pieces are written from.
func treatment() Treatment {
	t, err := parseTreatment(goodTreatment)
	if err != nil {
		panic(err)
	}
	t.By, t.Approved = ByDirector, true
	return t
}

func section(n int) string {
	if n%3 == 0 {
		return "Chorus"
	}
	return "Verse 1"
}

func briefs(from, to int) []Brief {
	var out []Brief
	for n := from; n <= to; n++ {
		out = append(out, Brief{N: n, Section: section(n), Lines: []string{fmt.Sprintf("line number %d of the song, sung whole", n)}, Start: float64(n) * 5, Seconds: 5})
	}
	return out
}

var sizes = []string{"wide", "medium", "close", "detail"}

// acts are what the young woman does in piece n (index n): every piece is a different picture.
var acts = []string{"", "kneels over a spilled thermos of coffee", "laughs at a drunk passenger's joke", "waits beside a rusted vending machine", "sleeps against a fogged window",
	"reads a crumpled map by torchlight", "dances alone on the empty platform", "sings into a cracked rear-view mirror", "climbs onto the roof of the parked bus",
	"leans over a steaming manhole cover", "shouts across a flooded crossing", "paints a name on a wet wall", "winds an old pocket watch slowly", "feeds pigeons from a paper bag",
	"counts coins under a street lamp", "ties the laces of worn boots"}

var sets = []string{"the night bus at the terminus", "an empty street under the rain", "the depot at dawn", "a crowded bar window"}

// moves are the movement of piece n (index n): every video prompt is different too.
var moves = []string{"", "The bus rolls slowly past lit windows while the camera tracks alongside", "Rain streaks across the glass as the lens racks focus to the mirror",
	"Steam rises from the vents while the camera cranes up over the roof", "Passengers sway with the turns and the camera drifts down the aisle",
	"Headlights sweep the ceiling while the camera holds on her hands", "The driver turns the wheel hard and the horizon tilts behind her",
	"Neon signs smear past as a slow dolly pulls back from the dashboard", "The doors open and cold air blows the curtains inward",
	"A coin spins on the dashboard and the camera follows its fall", "Fog lifts from the road as the camera glides forward at walking pace",
	"Lightning flashes twice and the camera pushes in on her eyes", "The bus brakes and everything inside leans toward the windscreen",
	"Dawn spreads over the roofs while the camera floats up and away", "Wipers beat slowly and the reflection of the city slides across her face",
	"The radio dial glows and the camera racks from it to the road", "She exhales and the breath fogs the glass in front of her"}

// scene is the image prompt a good model writes for piece n.
func scene(n int) string {
	return fmt.Sprintf("The young woman in the green cap %s, stop number %d", acts[n], n)
}

// piece is what a good model writes for piece n; over changes fields.
func piece(n int, over map[string]any) map[string]any {
	energy := "low"
	if section(n) == "Chorus" {
		energy = "high"
	}
	size := sizes[n%4]
	if size == "wide" {
		size = "medium" // the fake cast is in every picture, and a person in a wide shot is a fault
	}
	p := map[string]any{"n": n, "image_prompt": scene(n), "set": sets[n%4],
		"video_prompt": moves[n], "camera": fmt.Sprintf("camera move %d", n),
		"shot_size": size, "energy": energy, "cast": []string{"Driver", "Child"}, "singer_on_camera": section(n) == "Chorus", "continuity_note": fmt.Sprintf("same bus as piece %d, one stop later", n-1)}
	for k, v := range over {
		p[k] = v
	}
	return p
}

func piecesReply(from, to int, over map[int]map[string]any) string {
	var ps []map[string]any
	for n := from; n <= to; n++ {
		ps = append(ps, piece(n, over[n]))
	}
	raw, _ := json.Marshal(map[string]any{"pieces": ps})
	return string(raw)
}

func TestTreatReadsTheModelsAnswerAndRecordsWhoWroteIt(t *testing.T) {
	f := &fake{replies: []string{goodTreatment}}
	got := Treat(context.Background(), f, song)
	if got.By != ByDirector || got.Approved || got.Look.Palette != "deep blue and sodium orange" || len(got.Cast) != 2 || !got.Cast[0].Singer || got.Idea != song.Idea || got.Provider != "gemini" || got.Model != "flash-test" {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{"Night Bus", "female vocals", "a driver who never gets off", "the bus crosses the city", "Verse 1, Chorus"} {
		if !strings.Contains(f.asked[0], want) {
			t.Errorf("the model was not told %q:\n%s", want, f.asked[0])
		}
	}
	// a cast written as plain descriptions (how earlier treatments kept them) is still read
	var c CastMember
	if err := json.Unmarshal([]byte(`"A solitary figure in a faded coat"`), &c); err != nil || c.Name != "A solitary figure" || c.Description == "" {
		t.Errorf("%+v %v", c, err)
	}
}

func TestTreatAsksAgainOnceThenFallsBack(t *testing.T) {
	f := &fake{replies: []string{"Sure! Here is my idea for the video.", goodTreatment}}
	if got := Treat(context.Background(), f, song); got.By != ByDirector || len(f.asked) != 2 || !strings.Contains(f.asked[1], "previous answer was not what was asked") {
		t.Fatalf("%+v asked %d", got, len(f.asked))
	}
	f = &fake{replies: []string{"I'm sorry, I can't help with that.", `{"logline": ""}`}}
	got := Treat(context.Background(), f, song)
	if got.By != ByFallback || got.Approved || len(f.asked) != 2 || !strings.Contains(got.Note, "no model wrote this treatment") || got.Valid() != nil {
		t.Fatalf("%+v asked %d", got, len(f.asked))
	}
	f = &fake{errs: []error{errors.New("connection refused"), nil}, replies: []string{"", goodTreatment}}
	if got := Treat(context.Background(), f, song); got.By != ByDirector {
		t.Fatalf("after an error: %+v", got)
	}
}

func TestTreatmentChecks(t *testing.T) {
	bridge := strings.Replace(goodTreatment, "in the choruses.", "in the choruses and the bridge.", 1)
	f := &fake{replies: []string{bridge, goodTreatment}}
	got := Treat(context.Background(), f, song)
	if len(f.asked) != 2 || !strings.Contains(f.asked[1], "bridge") || strings.Contains(got.Arc, "bridge") || got.Note != "" {
		t.Fatalf("an arc that names a bridge the song does not have: asked %d, %+v", len(f.asked), got)
	}
	// the model does not put it right: its treatment is kept with the fault said
	f = &fake{replies: []string{bridge, bridge}}
	got = Treat(context.Background(), f, song)
	if got.By != ByDirector || !strings.Contains(got.Note, "bridge") || !strings.Contains(got.Note, "Edit the treatment") {
		t.Fatalf("%+v", got)
	}
	noSinger := strings.Replace(goodTreatment, `"singer": true`, `"singer": false`, 1)
	if fs := checkTreatment(mustTreatment(t, noSinger), song); len(fs) != 1 || !strings.Contains(fs[0], "must be the singer") {
		t.Errorf("a song with a voice and no singer: %v", fs)
	}
	man := strings.Replace(goodTreatment, "a young woman in a green cap", "a tall man in a green cap", 1)
	if fs := checkTreatment(mustTreatment(t, man), song); len(fs) != 1 || !strings.Contains(fs[0], "voice of the song is female") {
		t.Errorf("a man for a female voice: %v", fs)
	}
	instrumental := Song{Title: "Drive", Style: "ambient"}
	if fs := checkTreatment(mustTreatment(t, goodTreatment), instrumental); len(fs) != 1 || !strings.Contains(fs[0], "nobody in the cast is the singer") {
		t.Errorf("a singer in an instrumental song: %v", fs)
	}
	if fs := checkTreatment(mustTreatment(t, goodTreatment), song); len(fs) != 0 {
		t.Errorf("a good treatment: %v", fs)
	}
}

func mustTreatment(t *testing.T, reply string) Treatment {
	t.Helper()
	tr, err := parseTreatment(reply)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestPiecesAreWrittenInBatchesWithTheStyleAppendedOnceByVeritmo(t *testing.T) {
	tr := treatment()
	f := &fake{replies: []string{piecesReply(1, 8, nil), piecesReply(9, 12, nil)}}
	got := Pieces(context.Background(), f, tr, song, briefs(1, 12), nil)
	if len(got) != 12 || len(f.asked) != 2 {
		t.Fatalf("%d pieces in %d calls", len(got), len(f.asked))
	}
	suffix := StyleSuffix(tr)
	for i, p := range got {
		if p.By != ByDirector || p.Provider != "gemini" || p.Model != "flash-test" || len(p.Review) != 0 {
			t.Errorf("piece %d: %+v", i+1, p)
		}
		if strings.Count(p.ImagePrompt, suffix) != 1 || !strings.HasSuffix(p.ImagePrompt, suffix) || !strings.Contains(p.ImagePrompt, fmt.Sprintf("stop number %d", i+1)) {
			t.Errorf("piece %d image prompt: %s", i+1, p.ImagePrompt)
		}
	}
	// the model is told the style is not its job, and the music prompt is for knowing the music only
	if !strings.Contains(f.systems[0], "Do NOT repeat the palette") || !strings.Contains(f.asked[0], "never write it into a picture") {
		t.Errorf("instructions:\n%s\n%s", f.systems[0], f.asked[0])
	}
	// the second batch sees the last two of the first (7 and 8) without their style, and not the ones before
	second := f.asked[1]
	if !strings.Contains(second, "stop number 7") || !strings.Contains(second, "stop number 8") || strings.Contains(second, "stop number 6") || strings.Contains(second, suffix) {
		t.Errorf("second batch:\n%s", second)
	}
}

func TestATailTheModelRepeatsIsAskedAgainThenStripped(t *testing.T) {
	tail := " with the amber glow of the sodium lamps washing over everything in sight"
	over := map[int]map[string]any{}
	for n := 1; n <= 8; n++ {
		over[n] = map[string]any{"image_prompt": scene(n) + tail}
	}
	f := &fake{replies: []string{piecesReply(1, 8, over), piecesReply(1, 8, over)}}
	got := Pieces(context.Background(), f, treatment(), song, briefs(1, 8), nil)
	if len(f.asked) != 2 || !strings.Contains(f.asked[1], "end with the same") {
		t.Fatalf("asked %d:\n%s", len(f.asked), f.asked[len(f.asked)-1])
	}
	for i, p := range got {
		if strings.Contains(p.ImagePrompt, "sodium lamps") || len(p.Review) != 0 || !strings.Contains(p.ImagePrompt, fmt.Sprintf("stop number %d", i+1)) {
			t.Errorf("piece %d keeps the repeated tail or is flagged: %+v", i+1, p)
		}
	}
	// a model that fixes it the second time: no stripping needed
	f = &fake{replies: []string{piecesReply(1, 8, over), piecesReply(1, 8, nil)}}
	if got = Pieces(context.Background(), f, treatment(), song, briefs(1, 8), nil); len(f.asked) != 2 || !strings.Contains(got[0].ImagePrompt, "stop number 1") || strings.Contains(got[0].ImagePrompt, "sodium lamps") {
		t.Errorf("asked %d, %s", len(f.asked), got[0].ImagePrompt)
	}
}

func TestFaultsTheModelDoesNotPutRightAreKeptAndMarkedForReview(t *testing.T) {
	bad := map[int]map[string]any{
		2: {"camera": "static wide", "shot_size": "wide"}, 3: {"camera": "static wide", "shot_size": "wide"}, 4: {"camera": "static wide", "shot_size": "wide"},
		6: {"continuity_note": "same bus as piece 4, one stop later"},
		7: {"singer_on_camera": true, "cast": []string{"Child"}},
	}
	bad[1] = map[string]any{"shot_size": "wide"}
	f := &fake{replies: []string{piecesReply(1, 8, bad), piecesReply(1, 8, bad)}}
	got := Pieces(context.Background(), f, treatment(), song, briefs(1, 8), nil)
	if len(f.asked) != 2 {
		t.Fatalf("asked %d times, want 2 (once again, no more)", len(f.asked))
	}
	for _, want := range []string{"same camera", "wide shot like the two pieces before", "same continuity note", "singer is on camera"} {
		if !strings.Contains(f.asked[1], strings.Split(want, " ")[0]) && !strings.Contains(f.asked[1], want) {
			t.Errorf("the faults were not listed (%q):\n%s", want, f.asked[1])
		}
	}
	review := func(n int) string { return strings.Join(got[n-1].Review, " | ") }
	if !strings.Contains(review(4), "same camera") || !strings.Contains(review(4), "wide shot") || !strings.Contains(review(6), "continuity") || !strings.Contains(review(7), "singer") {
		t.Errorf("review: 4=%q 6=%q 7=%q", review(4), review(6), review(7))
	}
	if got[6].SingerOnCamera {
		t.Error("a singer on camera with no singer in the piece was kept")
	}
	if len(got[4].Review) != 0 || got[4].By != ByDirector {
		t.Errorf("a good piece is flagged: %+v", got[4])
	}
}

func TestACastMemberNeverUsedAndChorusesLikeVersesAreFoundAtTheEnd(t *testing.T) {
	over := map[int]map[string]any{}
	for n := 1; n <= 4; n++ {
		over[n] = map[string]any{"cast": []string{"Driver"}, "energy": "mid"}
	}
	f := &fake{replies: []string{piecesReply(1, 4, over), piecesReply(1, 4, over)}}
	got := Pieces(context.Background(), f, treatment(), song, briefs(1, 4), nil)
	last := strings.Join(got[3].Review, " | ")
	if !strings.Contains(last, "Child, of the cast, is in no piece") || !strings.Contains(last, "same energy") {
		t.Errorf("review of the last piece: %q", last)
	}
	// the lens that names sizes needs them
	tr := treatment()
	tr.Look.Lens = "wide-angle shots, close-ups of hands and eyes, macro details"
	got = Pieces(context.Background(), &fake{replies: []string{piecesReply(1, 4, map[int]map[string]any{1: {"shot_size": "medium"}, 2: {"shot_size": "medium"}, 4: {"shot_size": "medium"}, 3: {"shot_size": "wide"}})}}, tr, song, briefs(1, 4), nil)
	if r := strings.Join(got[3].Review, " | "); !strings.Contains(r, "names close shots") {
		t.Errorf("review: %q", r)
	}
}

func TestAPictureThatRepeatsAnotherPieceIsAskedAgainListingWhatIsTakenThenKeptForReview(t *testing.T) {
	same := map[int]map[string]any{4: {"image_prompt": scene(3)}}
	// asked again once, and the model puts it right
	f := &fake{replies: []string{piecesReply(1, 4, same), piecesReply(1, 4, nil)}}
	got := Pieces(context.Background(), f, treatment(), song, briefs(1, 4), nil)
	if len(f.asked) != 2 || !strings.Contains(f.asked[1], "piece 4 has the same picture as piece 3") || !strings.Contains(f.asked[1], "Pictures already used") ||
		!strings.Contains(f.asked[1], "dances alone") && !strings.Contains(f.asked[1], "waits beside") || got[3].By != ByDirector || !strings.Contains(got[3].ImagePrompt, "stop number 4") {
		t.Fatalf("asked %d:\n%s\n%+v", len(f.asked), f.asked[len(f.asked)-1], got[3])
	}
	// it repeats again: its own prompt is kept and marked for review, never swapped for the fallback's
	f = &fake{replies: []string{piecesReply(1, 4, same), piecesReply(1, 4, same)}}
	got = Pieces(context.Background(), f, treatment(), song, briefs(1, 4), nil)
	kept := got[3]
	if kept.By != ByDirector || kept.Provider != "gemini" || !strings.Contains(kept.ImagePrompt, "stop number 3") || len(kept.Review) != 1 || !strings.Contains(kept.Review[0], "same picture as piece 3") {
		t.Fatalf("%+v", kept)
	}
	// a piece marked for review, and the pieces the fallback writes, are never what another piece is compared with
	next := Pieces(context.Background(), &fake{replies: []string{piecesReply(5, 5, map[int]map[string]any{5: {"image_prompt": scene(4)}})}}, treatment(), song, briefs(5, 5), got)
	if len(next[0].Review) != 0 {
		t.Errorf("a piece was compared with one marked for review: %+v", next[0])
	}
	fb := got[0]
	fb.By = ByFallback
	next = Pieces(context.Background(), &fake{replies: []string{piecesReply(5, 5, map[int]map[string]any{5: {"image_prompt": fb.ImagePrompt}})}}, treatment(), song, briefs(5, 5), []Prompts{fb})
	if len(next[0].Review) != 0 {
		t.Errorf("a piece was compared with a fallback piece: %+v", next[0])
	}
}

// The prompts of the second test, "El faro" with qwen3:8b: the pieces of the lighthouse are the same picture; the box and the shore are not.
func TestSimilarPicturesAreMeasuredOnWhatIsSpecificToThePiece(t *testing.T) {
	tr := Treatment{Look: Look{Palette: "soft blues, warm golds, pale grays", Lens: "35 mm prime, soft focus", Era: "coastal village", Grain: "film grain"},
		Cast: []CastMember{{Name: "Luz", Description: "A young woman in a faded sweater, standing alone at a lighthouse, her silhouette against the sea", Singer: true}},
		Sets: []string{"the lighthouse at dusk", "the harbour, boats coming back", "her room, the drawer"}}
	pic := func(n int, set, shot, prompt string) picture {
		return pictureOf(Prompts{ImagePrompt: WithStyle(prompt, tr), Set: set, ShotSize: shot}, tr, n)
	}
	lighthouse := []picture{
		pic(10, "the lighthouse at dusk", "medium", "Luz stands at the edge of the lighthouse, her back to the sea, clutching the box tightly as waves crash nearby."),
		pic(11, "the lighthouse at dusk", "close", "Luz stands in the glow of the lighthouse, her face illuminated as she looks out to sea, her silhouette framed by golden light."),
		pic(13, "the lighthouse at dusk", "medium", "Luz stands at the lighthouse, her hands outstretched toward the light, her face illuminated by the glow."),
		pic(14, "the lighthouse at dusk", "wide", "Luz stands at the lighthouse, the light shining brightly behind her, her silhouette against the sky as the sun rises."),
	}
	for i := 0; i < len(lighthouse); i++ {
		for j := i + 1; j < len(lighthouse); j++ {
			if !similarPictures(lighthouse[i], lighthouse[j]) {
				t.Errorf("pieces %d and %d (%q / %q) are the same picture", lighthouse[i].N, lighthouse[j].N, lighthouse[i].Brief, lighthouse[j].Brief)
			}
		}
	}
	box := pic(9, "her room, the drawer", "detail", "Luz opens a wooden box filled with letters, her hands trembling as she clings to memories of a loved one.")
	shore := pic(12, "the harbour, boats coming back", "wide", "Luz walks along the shore, the waves crashing behind her, her silhouette fading into the sea as the light fades.")
	for _, l := range lighthouse {
		if similarPictures(box, l) || similarPictures(shore, l) {
			t.Errorf("the box or the shore is the lighthouse (%q)", l.Brief)
		}
	}
	if similarPictures(box, shore) {
		t.Error("the box is the shore")
	}
	// the same words are the same picture without a set, whatever the style or the order
	a := pic(1, "", "", "A woman opens a wooden box filled with old letters, hands trembling")
	b := pic(2, "", "", "hands trembling, a woman opens a wooden box filled with old letters")
	if !similarPictures(a, b) {
		t.Error("the same words in another order are another picture")
	}
}

func TestSetsAreChecked(t *testing.T) {
	// the treatment lists 3 to 8 sets
	noSets := strings.Replace(goodTreatment, `, "sets": ["the night bus at the terminus", "an empty street under the rain", "the depot at dawn", "a crowded bar window"]`, "", 1)
	if fs := checkTreatment(mustTreatment(t, noSets), song); len(fs) != 1 || !strings.Contains(fs[0], "sets") {
		t.Errorf("a treatment with no sets: %v", fs)
	}
	// a piece's set is one of the treatment's: a name that contains one is that one, another place is a fault
	if got := matchSet(treatment(), "The depot at dawn, grey"); got != "the depot at dawn" {
		t.Errorf("%q", got)
	}
	if got := matchSet(treatment(), "a castle"); got != "" {
		t.Errorf("%q", got)
	}
	// one set holds more than 40% of 10 pieces and another is never used
	tr := treatment()
	over := map[int]map[string]any{}
	for n := 1; n <= 10; n++ {
		over[n] = map[string]any{"set": sets[0]}
	}
	over[10] = map[string]any{"set": sets[1]}
	f := &fake{replies: []string{piecesReply(1, 8, over), piecesReply(1, 8, over), piecesReply(9, 10, over), piecesReply(9, 10, over)}}
	got := Pieces(context.Background(), f, tr, song, briefs(1, 10), nil)
	last := strings.Join(got[9].Review, " | ")
	if !strings.Contains(last, "no set may hold more than 40%") || !strings.Contains(last, "is in no piece: use it") {
		t.Errorf("review of the last piece: %q", last)
	}
	if !strings.Contains(f.asked[2], "Pieces per set so far") || !strings.Contains(f.asked[2], sets[0]+" ×8") {
		t.Errorf("the second batch was not told how the sets are used:\n%s", f.asked[2])
	}
	// with few pieces the share is not asked of the song
	got = Pieces(context.Background(), &fake{replies: []string{piecesReply(1, 3, map[int]map[string]any{1: {"set": sets[0]}, 2: {"set": sets[0]}, 3: {"set": sets[1]}})}}, tr, song, briefs(1, 3), nil)
	for _, p := range got {
		if len(p.Review) != 0 {
			t.Errorf("a short song is flagged: %+v", p)
		}
	}
}

func TestTheFirstPieceOpensTheVideo(t *testing.T) {
	got := Pieces(context.Background(), &fake{replies: []string{piecesReply(1, 3, map[int]map[string]any{1: {"continuity_note": "same bus as the previous piece"}})}}, treatment(), song, briefs(1, 3), nil)
	if got[0].ContinuityNote != "Opens the video." || got[1].ContinuityNote == "Opens the video." {
		t.Errorf("%q / %q", got[0].ContinuityNote, got[1].ContinuityNote)
	}
}

func TestTheFallbackIsMadeFromTheTreatmentAndNeverQuotesTheLyrics(t *testing.T) {
	tr := treatment()
	tr.Arc = "Verse 1: the driver sits alone behind the wheel, windows fogged. Chorus: the whole city lights up and the passengers dance."
	chorus := FallbackPrompts(tr, song, Brief{N: 3, Section: "Chorus", Lines: []string{"luz y no me sueltes", "hasta que amanezca el día"}})
	for _, want := range []string{"Driver, a young woman in a green cap who drives the night bus", "the depot at dawn", "close shot", "the whole city lights up and the passengers dance"} {
		if !strings.Contains(chorus.ImagePrompt, want) {
			t.Errorf("the fallback of a chorus lacks %q: %s", want, chorus.ImagePrompt)
		}
	}
	if strings.Contains(chorus.ImagePrompt, "sueltes") || strings.Contains(chorus.ImagePrompt, "amanezca") || strings.Contains(strings.ToLower(chorus.ImagePrompt), "indie") {
		t.Errorf("the fallback quotes the lyrics or the music prompt: %s", chorus.ImagePrompt)
	}
	if chorus.Set != "the depot at dawn" || chorus.ShotSize != "close" || !chorus.SingerOnCamera || len(chorus.Cast) != 1 || chorus.Cast[0] != "Driver" {
		t.Errorf("%+v", chorus)
	}
	// an instrumental piece shows another member of the cast, and the piece before it is another set and another shot
	inst := FallbackPrompts(tr, song, Brief{N: 4, Section: "Verse 1"})
	if inst.Cast[0] != "Child" || inst.SingerOnCamera || inst.Set == chorus.Set || inst.ShotSize == chorus.ShotSize || !strings.Contains(inst.ImagePrompt, "sits alone behind the wheel") {
		t.Errorf("%+v", inst)
	}
	if first := FallbackPrompts(tr, song, Brief{N: 1, Section: "Verse 1"}); first.ContinuityNote != "Opens the video." {
		t.Errorf("%q", first.ContinuityNote)
	}
	// no sets, no cast, no arc for the section: still a picture, with no lines in it
	bare := FallbackPrompts(Treatment{}, song, Brief{N: 2, Section: "Bridge", Lines: []string{"hola"}})
	if strings.Contains(bare.ImagePrompt, "hola") || bare.ImagePrompt == "" || bare.ShotSize != "medium" {
		t.Errorf("%+v", bare)
	}
}

func TestABatchTheModelCannotWriteIsAskedOneByOneThenFallsBackMarked(t *testing.T) {
	// batch 1 is wrong twice (wrong count, wrong numbers); then piece by piece: pieces 1 to 3 are good, piece 4 is wrong twice
	replies := []string{piecesReply(1, 2, nil), piecesReply(2, 5, nil), piecesReply(1, 1, nil), piecesReply(2, 2, nil), piecesReply(3, 3, nil), "not json", "not json"}
	f := &fake{replies: replies}
	got := Pieces(context.Background(), f, treatment(), song, briefs(1, 4), nil)
	if len(got) != 4 || len(f.asked) != len(replies) {
		t.Fatalf("%d pieces, %d calls of %d", len(got), len(f.asked), len(replies))
	}
	for i, p := range got {
		want := ByDirector
		if i == 3 {
			want = ByFallback
		}
		if p.By != want || p.ImagePrompt == "" || p.VideoPrompt == "" {
			t.Errorf("piece %d: %+v", i+1, p)
		}
	}
	if !strings.Contains(got[3].Note, "no model wrote this piece") {
		t.Errorf("%+v", got[3])
	}
	// no model at all: every piece from the fallback
	all := Pieces(context.Background(), &fake{errs: []error{errors.New("no model"), errors.New("no model")}}, treatment(), song, briefs(1, 2), nil)
	for _, p := range all {
		if p.By != ByFallback || !strings.Contains(p.Note, "no model") || p.Provider != "" {
			t.Errorf("%+v", p)
		}
	}
	chorus := FallbackPrompts(treatment(), song, Brief{N: 3, Section: "Chorus"})
	verse := FallbackPrompts(treatment(), song, Brief{N: 1, Section: "Verse 1"})
	if chorus.Camera == verse.Camera || chorus.Energy == verse.Energy {
		t.Errorf("chorus %+v verse %+v", chorus, verse)
	}
}

func TestRewriteOnePieceSeesItsNeighboursAndKeepsTheOldOnesOnFailure(t *testing.T) {
	tr := treatment()
	before := &Prompts{ImagePrompt: WithStyle("the picture BEFORE the piece, a lamp", tr), Camera: "dolly", ContinuityNote: "x", ShotSize: "wide"}
	after := &Prompts{ImagePrompt: WithStyle("the picture AFTER the piece, a bridge", tr), Camera: "crane"}
	f := &fake{replies: []string{piecesReply(7, 7, nil)}}
	got, err := Rewrite(context.Background(), f, tr, song, Brief{N: 7, Section: "Chorus", Lines: []string{"hello"}, Seconds: 5}, before, after, "make it rain")
	if err != nil || got.By != ByDirector || got.Provider != "gemini" || !strings.Contains(got.ImagePrompt, "stop number 7") || !strings.HasSuffix(got.ImagePrompt, StyleSuffix(tr)) {
		t.Fatalf("%v %+v", err, got)
	}
	for _, want := range []string{"BEFORE the piece", "AFTER the piece", "make it rain", "7. section"} {
		if !strings.Contains(f.asked[0], want) {
			t.Errorf("the model was not told %q:\n%s", want, f.asked[0])
		}
	}
	if strings.Contains(f.asked[0], StyleSuffix(tr)) {
		t.Error("the neighbours were shown to the model with the style appended")
	}
	f = &fake{replies: []string{"nope", "nope"}}
	if _, err := Rewrite(context.Background(), f, tr, song, Brief{N: 7}, nil, nil, ""); err == nil || len(f.asked) != 2 {
		t.Errorf("%v asked %d", err, len(f.asked))
	}
}

func TestTreatmentNeedsALoglineAPaletteAndAnArcAndOneSinger(t *testing.T) {
	good := Treatment{Logline: "a", Arc: "b", Look: Look{Palette: "c"}}
	if good.Valid() != nil {
		t.Error("a good treatment is not valid")
	}
	for name, mod := range map[string]func(*Treatment){"logline": func(t *Treatment) { t.Logline = " " }, "arc": func(t *Treatment) { t.Arc = "" }, "palette": func(t *Treatment) { t.Look.Palette = "" },
		"two singers": func(t *Treatment) { t.Cast = []CastMember{{Name: "a", Singer: true}, {Name: "b", Singer: true}} }} {
		bad := good
		mod(&bad)
		if bad.Valid() == nil {
			t.Errorf("with %s wrong it is valid", name)
		}
	}
}

func TestStyleIsStrippedAndPutOnlyOnce(t *testing.T) {
	tr := treatment()
	once := WithStyle("a woman at a window", tr)
	twice := WithStyle(once+" "+StyleSuffix(tr), tr)
	if once != twice || strings.Count(once, "Style:") != 1 {
		t.Errorf("%q / %q", once, twice)
	}
	if StripStyle(once, tr) != "a woman at a window" {
		t.Errorf("%q", StripStyle(once, tr))
	}
}

// The video prompts of the third test ("El faro" with qwen3.8:27b).
func TestAPieceIsOneShotWithNoCutsAndNoContradictions(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"rapid cuts out", "Fast handheld tracking, rapid cuts, dynamic camera shake, high-speed movement, chaotic energy, quick pans, intense pace.",
			"Fast handheld tracking, dynamic camera shake, high-speed movement, chaotic energy, quick pans, intense pace."},
		{"quick cuts out", "Whip pan following Marina, fast camera movement, dynamic angle shifts, high-speed tracking, intense energy, quick cuts, chaotic pace.",
			"Whip pan following Marina, fast camera movement, dynamic angle shifts, high-speed tracking, intense energy, chaotic pace."},
		{"handheld drift against no shake", "Slow push-in toward Marina, subtle handheld drift, minimal movement, static figures, gentle breathing motion, no camera shake, steady pace.",
			"Slow push-in toward Marina, subtle handheld drift, minimal movement, static figures, gentle breathing motion, steady pace."},
		{"a zoom against a static frame", "Slow zoom into the hands, subtle hand tremor, gentle light flicker, no camera movement, static frame, soft focus transition.",
			"Slow zoom into the hands, subtle hand tremor, gentle light flicker, soft focus transition."},
		{"a still camera that is still stays", "Hand moves slowly to open drawer, camera static, focus shifts from hand to letter inside.", "Hand moves slowly to open drawer, camera static, focus shifts from hand to letter inside."},
		{"a clean one is untouched", "Rain falls steadily, boats drift closer, camera pans slowly left to right, following the movement of the water and the returning vessels.",
			"Rain falls steadily, boats drift closer, camera pans slowly left to right, following the movement of the water and the returning vessels."},
		{"a jump cut and a montage, in two sentences", "Jump cut to the door. The camera pushes in slowly, montage of faces.", "The camera pushes in slowly."},
		{"never left empty", "Rapid cuts.", "Rapid cuts."},
	} {
		if got := OneShot(tc.in); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
	// the pieces come out of Pieces already corrected
	f := &fake{replies: []string{piecesReply(1, 2, map[int]map[string]any{1: {"video_prompt": "Fast handheld tracking, rapid cuts, dynamic camera shake, quick pans"}})}}
	got := Pieces(context.Background(), f, treatment(), song, briefs(1, 2), nil)
	if strings.Contains(got[0].VideoPrompt, "cuts") || !strings.Contains(got[0].VideoPrompt, "dynamic camera shake") {
		t.Errorf("%q", got[0].VideoPrompt)
	}
	if !strings.Contains(f.systems[0], "ONE continuous shot") {
		t.Error("the model was not told a piece is one shot")
	}
}

func TestAVideoPromptThatIsAnothersWithAnotherSubjectIsAskedAgainThenKeptForReview(t *testing.T) {
	three := "Slow zoom into the hands, subtle hand tremor, gentle light flicker, no camera movement, static frame, soft focus transition."
	eight := "Slow zoom into Marina’s face, subtle hand tremor, gentle light flicker, no camera movement, static frame, soft focus transition."
	if a, b := pictureOf(Prompts{VideoPrompt: three}, Treatment{Cast: []CastMember{{Name: "Marina"}}}, 3), pictureOf(Prompts{VideoPrompt: eight}, Treatment{Cast: []CastMember{{Name: "Marina"}}}, 8); !similarMotion(a, b) {
		t.Error("piece 8's video prompt is piece 3's")
	}
	four := "Fast handheld tracking, rapid cuts, dynamic camera shake, high-speed movement, chaotic energy, quick pans, intense pace."
	five := "Whip pan following Marina, fast camera movement, dynamic angle shifts, high-speed tracking, intense energy, quick cuts, chaotic pace."
	if a, b := pictureOf(Prompts{VideoPrompt: four}, Treatment{}, 4), pictureOf(Prompts{VideoPrompt: five}, Treatment{}, 5); similarMotion(a, b) {
		t.Error("pieces 4 and 5 move in different ways")
	}
	same := map[int]map[string]any{4: {"video_prompt": moves[3] + ", slowly"}}
	f := &fake{replies: []string{piecesReply(1, 4, same), piecesReply(1, 4, same)}}
	got := Pieces(context.Background(), f, treatment(), song, briefs(1, 4), nil)
	if len(f.asked) != 2 || !strings.Contains(f.asked[1], "piece 4 has almost the same video prompt as piece 3") {
		t.Fatalf("asked %d:\n%s", len(f.asked), f.asked[len(f.asked)-1])
	}
	if r := strings.Join(got[3].Review, " | "); !strings.Contains(r, "same video prompt as piece 3") || got[3].By != ByDirector {
		t.Errorf("%+v", got[3])
	}
}

func TestEveryChorusHasAPieceWhereTheSingerSings(t *testing.T) {
	// pieces 4 to 6 are a chorus with nobody singing, 7 and 8 a verse
	sections := func(n int) string {
		if n >= 4 && n <= 6 {
			return "Chorus"
		}
		return "Verse 1"
	}
	bs := briefs(1, 8)
	for i := range bs {
		bs[i].Section = sections(bs[i].N)
	}
	none := map[int]map[string]any{}
	for n := 1; n <= 8; n++ {
		none[n] = map[string]any{"singer_on_camera": false}
	}
	f := &fake{replies: []string{piecesReply(1, 8, none), piecesReply(1, 8, none)}}
	got := Pieces(context.Background(), f, treatment(), song, bs, nil)
	if len(f.asked) != 2 || !strings.Contains(f.asked[1], "chorus of pieces 4 to 6 has 0 with Driver singing on camera and needs 1") {
		t.Fatalf("asked %d:\n%s", len(f.asked), f.asked[len(f.asked)-1])
	}
	for _, n := range []int{4, 5, 6} {
		if r := strings.Join(got[n-1].Review, " | "); !strings.Contains(r, "singing on camera") {
			t.Errorf("piece %d: %q", n, r)
		}
	}
	if len(got[6].Review) != 0 {
		t.Errorf("a verse is flagged: %+v", got[6].Review)
	}
	// one piece of the chorus sings: done; the person can ask for more
	one := map[int]map[string]any{}
	for n := 1; n <= 8; n++ {
		one[n] = map[string]any{"singer_on_camera": n == 5}
	}
	f = &fake{replies: []string{piecesReply(1, 8, one)}}
	if got = Pieces(context.Background(), f, treatment(), song, bs, nil); len(f.asked) != 1 || len(got[4].Review) != 0 {
		t.Errorf("asked %d: %+v", len(f.asked), got[4].Review)
	}
	more := song
	more.SingerShare = 2
	f = &fake{replies: []string{piecesReply(1, 8, one), piecesReply(1, 8, one)}}
	got = Pieces(context.Background(), f, treatment(), more, bs, nil)
	if r := strings.Join(got[4].Review, " | "); !strings.Contains(r, "has 1 with Driver singing on camera and needs 2") {
		t.Errorf("with singer_share 2: %q", r)
	}
	// a song with no voice has no singer to show
	f = &fake{replies: []string{piecesReply(1, 8, none)}}
	if got = Pieces(context.Background(), f, treatment(), Song{Title: "Drive"}, bs, nil); len(f.asked) != 1 {
		t.Errorf("an instrumental song asked %d times", len(f.asked))
	}
}

func TestPromptsMdShowsTheSetOfEachPiece(t *testing.T) {
	tr := treatment()
	d := Direction{Version: 1, Treatment: &tr}
	d.Set(0, 100, Prompts{ImagePrompt: "a picture of the depot", VideoPrompt: "the camera pushes in", Camera: "dolly", Set: "the depot at dawn", By: ByDirector})
	md := Markdown(chop.Manifest{Pieces: []chop.Piece{{N: 1, File: "001.mp4", FromSample: 0, ToSample: 100, End: 4, Seconds: 4}}}, d)
	if !strings.Contains(md, "**Set:** the depot at dawn") || !strings.Contains(md, "- Set: an empty street under the rain") {
		t.Errorf("%s", md)
	}
}

// a chatter that hears how far the director is
type progressChat struct {
	progress [][2]int
}

func (c *progressChat) Chat(context.Context, string, string, int) (string, error) {
	return "", errors.New("no model")
}
func (c *progressChat) Progress(done, of int) { c.progress = append(c.progress, [2]int{done, of}) }

func TestPiecesTellsHowManyAreWrittenAfterEachBatch(t *testing.T) {
	var briefs []Brief
	for n := 1; n <= BatchSize+2; n++ {
		briefs = append(briefs, Brief{N: n, Section: "Verse 1", Lines: []string{"a line"}})
	}
	c := &progressChat{}
	Pieces(context.Background(), c, Treatment{}, Song{Title: "t"}, briefs, nil)
	want := [][2]int{{0, len(briefs)}, {BatchSize, len(briefs)}, {len(briefs), len(briefs)}}
	if len(c.progress) != len(want) {
		t.Fatalf("%v, want %v", c.progress, want)
	}
	for i := range want {
		if c.progress[i] != want[i] {
			t.Errorf("%v, want %v", c.progress, want)
			break
		}
	}
}

// The style Veritmo puts at the end of every image prompt names the skin, and a prompt written before that is taken clean all the same (the style is never
// doubled when a piece is written again).
func TestStyleSuffix_NamesNaturalSkinAndTheOlderSuffixIsStillStripped(t *testing.T) {
	tr := Treatment{Look: Look{Palette: "indigo and amber", Era: "timeless", Grain: "fine grain", Lens: "35 mm"}}
	if got := StyleSuffix(tr); got != "Style: indigo and amber; timeless; fine grain; 35 mm; natural skin tones." {
		t.Errorf("suffix = %q", got)
	}
	old := "Marina on the pier. Style: indigo and amber; timeless; fine grain; 35 mm."
	if got := StripStyle(old, tr); got != "Marina on the pier." {
		t.Errorf("the suffix of before is taken off: %q", got)
	}
	if got := WithStyle(old, tr); strings.Count(got, "Style:") != 1 || !strings.HasSuffix(got, StyleSuffix(tr)) {
		t.Errorf("a prompt written with the older suffix gets the new one once: %q", got)
	}
	if got := StripStyle("Marina. "+StyleSuffix(tr)+" "+StyleSuffix(tr), tr); got != "Marina." {
		t.Errorf("the new suffix, repeated, is taken off: %q", got)
	}
	if StyleSuffix(Treatment{}) != "" {
		t.Error("a treatment without a look adds nothing")
	}
}

// A video prompt in which the camera goes round a person of the cast is a fault (the animation model only knows their front and invents a face when the
// view turns); the same words with nobody of the cast in the picture, or a camera that pushes in, are not.
func TestACameraThatGoesRoundACastMemberIsAFault(t *testing.T) {
	tr := Treatment{Cast: []CastMember{{Name: "Luna", Description: "a woman in a linen tunic", Singer: true}}}
	cases := []struct {
		video string
		cast  []string
		fault bool
	}{
		{"A slow rotation around Luna as she holds a photo.", []string{"Luna"}, true},
		{"Dynamic camera movement circling the singer rapidly.", []string{"Luna"}, true},
		{"Circular orbiting motion around Luna, capturing the floating elements.", []string{"Luna"}, true},
		{"The camera moves in a full 360 degrees.", []string{"Luna"}, true},
		{"A slow push-in while she sings; petals drift past.", []string{"Luna"}, false},
		{"A slow orbit around the empty bridge.", nil, false}, // nobody of the cast
	}
	for _, c := range cases {
		got := []Prompts{{ImagePrompt: "a wide shot of a bridge", VideoPrompt: c.video, Cast: c.cast, By: ByDirector}}
		fs := checkBatch(tr, song, []Brief{{N: 4}}, got, nil, nil, false)
		found := false
		for _, f := range fs {
			if strings.Contains(f.Text, "go round them") {
				found = true
			}
		}
		if found != c.fault {
			t.Errorf("%q: fault %v, want %v (%v)", c.video, found, c.fault, fs)
		}
	}
	if !strings.Contains(piecesSystem, "never goes round them") {
		t.Error("the model is not told the rule")
	}
}

// A piece that shows a cast member in a wide shot is a fault (the face is too small to keep), stronger when the person turns; a medium shot, a wide shot with
// nobody of the cast, and a fallback piece are not.
func TestACastMemberInAWideShotIsAFault(t *testing.T) {
	tr := Treatment{Cast: []CastMember{{Name: "Luna", Description: "a woman in a linen tunic", Singer: true}}}
	cases := []struct {
		name  string
		size  string
		video string
		cast  []string
		by    string
		want  string // a word the fault has, "" for none
	}{
		{"wide", "wide", "A slow push-in while she sings.", []string{"Luna"}, ByDirector, "wide shot: their face"},
		{"wide with a turn", "wide", "She turns away from the camera and back, singing.", []string{"Luna"}, ByDirector, "has them turn"},
		{"wide looking away", "wide", "She looks away at the window as the camera drifts.", []string{"Luna"}, ByDirector, "has them turn"},
		{"wide, turns as a noun", "wide", "The bus sways with the turns of the road while she sings.", []string{"Luna"}, ByDirector, "wide shot: their face"},
		{"medium with a turn", "medium", "She turns her head slowly.", []string{"Luna"}, ByDirector, ""},
		{"close", "close", "A slow push-in on her face.", []string{"Luna"}, ByDirector, ""},
		{"wide, nobody of the cast", "wide", "A slow pan across the empty street; a sign turns in the wind.", nil, ByDirector, ""},
		{"wide, fallback", "wide", "She turns around.", []string{"Luna"}, ByFallback, ""},
	}
	for _, c := range cases {
		got := []Prompts{{ImagePrompt: "a woman in a bright studio", VideoPrompt: c.video, ShotSize: c.size, Cast: c.cast, By: c.by}}
		fs := checkBatch(tr, song, []Brief{{N: 4}}, got, nil, nil, false)
		found := ""
		for _, f := range fs {
			if strings.Contains(f.Text, "wide shot") && strings.Contains(f.Text, "Luna") {
				found = f.Text
			}
		}
		if (c.want == "") != (found == "") || (c.want != "" && !strings.Contains(found, c.want)) {
			t.Errorf("%s: fault %q, want one with %q (%v)", c.name, found, c.want, fs)
		}
	}
}
