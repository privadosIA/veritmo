package director

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// minPromptWords is the fewest words a prompt may have to be taken for one.
const minPromptWords = 4

// Pieces writes the prompts of the pieces, in batches of BatchSize, each given the treatment and the last two pieces written (before are the ones that
// precede the first brief, if any). A batch with faults is asked again once with them listed; a batch the model cannot write at all is asked piece by
// piece; a piece that still repeats another picture, or that the model cannot write, comes from the fallback, marked.
func Pieces(ctx context.Context, c Chatter, t Treatment, s Song, briefs []Brief, before []Prompts) []Prompts {
	provider, model := whoIs(c)
	out := make([]Prompts, 0, len(briefs))
	hist := append([]Prompts{}, before...)
	var seen []picture
	for _, p := range before {
		if comparable(p) {
			seen = append(seen, pictureOf(p, t, 0))
		}
	}
	progress := func(done int) {
		if p, ok := c.(Progresser); ok {
			p.Progress(done, len(briefs))
		}
	}
	progress(0)
	for lo := 0; lo < len(briefs); lo += BatchSize {
		hi := lo + BatchSize
		if hi > len(briefs) {
			hi = len(briefs)
		}
		batch := briefs[lo:hi]
		got := writeBatch(ctx, c, t, s, batch, hist, seen, hi == len(briefs), provider, model)
		out = append(out, got...)
		progress(len(out))
		hist = append(hist, got...)
		for i, p := range got {
			if comparable(p) {
				seen = append(seen, pictureOf(p, t, batch[i].N))
			}
		}
	}
	return out
}

// comparable says whether a piece is one another is compared with: the model's own and not marked for review. A fallback piece says nothing about
// what the model repeats, and a piece with faults is not a picture to avoid.
func comparable(p Prompts) bool { return p.By != ByFallback && len(p.Review) == 0 }

// writeBatch writes one batch: asks, checks, asks again once with the faults, falls back where it must and puts the style on.
func writeBatch(ctx context.Context, c Chatter, t Treatment, s Song, batch []Brief, hist []Prompts, seen []picture, last bool, provider, model string) []Prompts {
	got, why := askBatch(ctx, c, t, s, batch, hist, nil, "")
	if got == nil && len(batch) > 1 && ctx.Err() == nil {
		// a long answer is the one a small model gets wrong: the pieces of the batch are asked one by one before any is given up
		got = make([]Prompts, 0, len(batch))
		pri := hist
		for _, b := range batch {
			one, owhy := askBatch(ctx, c, t, s, []Brief{b}, pri, nil, "")
			if one == nil {
				f := FallbackPrompts(t, s, b)
				f.Note = "no model wrote this piece (" + owhy + "): it is made from the look of the treatment, the section and the lines"
				one = []Prompts{f}
			}
			got = append(got, one[0])
			pri = append(append([]Prompts{}, pri...), one[0])
		}
	}
	if got == nil {
		got = make([]Prompts, len(batch))
		for i, b := range batch {
			got[i] = FallbackPrompts(t, s, b)
			got[i].Note = "no model wrote this piece (" + why + "): it is made from the look of the treatment, the section and the lines"
		}
	}
	faults := checkBatch(t, s, batch, got, hist, seen, last)
	if len(faults) > 0 && ctx.Err() == nil && allFromModel(got) {
		if again, _ := askBatch(ctx, c, t, s, batch, hist, nil, listFaults(faults)); again != nil {
			got, faults = again, checkBatch(t, s, batch, again, hist, seen, last)
		}
	}
	// a picture the model repeats a second time is kept, marked for review: the model's own prompt is better than the fallback's, and the person decides
	return finish(t, batch, got, faults, provider, model)
}

func allFromModel(ps []Prompts) bool {
	for _, p := range ps {
		if p.By == ByFallback {
			return false
		}
	}
	return true
}

// refersBack finds a continuity note that points at a piece before the piece.
var refersBack = regexp.MustCompile(`(?i)\b(previous|before|earlier|prior|last piece|same as the)\b`)

// finish strips the tail the model repeated, corrects what can be corrected, records the faults that remain on the pieces they are about, puts the style of
// the treatment at the end of each image prompt and says who wrote it.
func finish(t Treatment, batch []Brief, got []Prompts, faults []fault, provider, model string) []Prompts {
	specifics := make([]string, len(got))
	for i, p := range got {
		specifics[i] = p.ImagePrompt
	}
	if members, n := sharedTail(specifics); members != nil {
		for _, i := range members {
			if got[i].By != ByFallback {
				got[i].ImagePrompt = stripTail(got[i].ImagePrompt, n)
			}
		}
	}
	singer, hasSinger := t.Singer()
	for i := range got {
		p := &got[i]
		if p.By == ByFallback {
			p.ImagePrompt = WithStyle(p.ImagePrompt, t)
			continue
		}
		if p.SingerOnCamera && (!hasSinger || !contains(p.Cast, singer.Name)) {
			p.SingerOnCamera = false // the rule is Veritmo's: the fault stays on the piece for the person to see
		}
		p.ImagePrompt = WithStyle(p.ImagePrompt, t)
		p.VideoPrompt = OneShot(p.VideoPrompt)
		p.By, p.Provider, p.Model = ByDirector, provider, model
		if batch[i].N == 1 && (strings.TrimSpace(p.ContinuityNote) == "" || refersBack.MatchString(p.ContinuityNote)) {
			p.ContinuityNote = "Opens the video."
		}
	}
	for _, f := range faults {
		if strings.Contains(f.Text, "end with the same") { // the tail was stripped: nothing is left to review
			continue
		}
		targets := f.Pieces
		if len(targets) == 0 {
			// a fault of the batch as a whole goes on its last piece the model wrote
			for i := len(batch) - 1; i >= 0; i-- {
				if got[i].By != ByFallback {
					targets = []int{batch[i].N}
					break
				}
			}
		}
		for _, n := range targets {
			for i, b := range batch {
				if b.N == n && got[i].By != ByFallback {
					got[i].Review = append(got[i].Review, f.Text)
				}
			}
		}
	}
	return got
}

// Rewrite writes the prompts of one piece again, with the treatment and the pieces next to it in view. before and after are the prompts of the pieces
// around it (nil where there are none). A model that cannot do it gives an error, and the piece keeps what it had; faults that remain after asking again
// are kept on the piece for review.
func Rewrite(ctx context.Context, c Chatter, t Treatment, s Song, b Brief, before, after *Prompts, instruction string) (Prompts, error) {
	provider, model := whoIs(c)
	var prior, hist []Prompts
	var seen []picture
	if before != nil {
		prior, hist = []Prompts{*before}, []Prompts{*before}
		if comparable(*before) {
			seen = append(seen, pictureOf(*before, t, 0))
		}
	}
	if after != nil && comparable(*after) {
		seen = append(seen, pictureOf(*after, t, 0))
	}
	rw := &rewriteContext{After: after, Instruction: instruction}
	got, why := askBatch(ctx, c, t, s, []Brief{b}, prior, rw, "")
	if got == nil {
		return Prompts{}, fmt.Errorf("the model could not write piece %d: %s", b.N, why)
	}
	faults := checkBatch(t, s, []Brief{b}, got, hist, seen, false)
	if len(faults) > 0 && ctx.Err() == nil {
		if again, _ := askBatch(ctx, c, t, s, []Brief{b}, prior, rw, listFaults(faults)); again != nil {
			got, faults = again, checkBatch(t, s, []Brief{b}, again, hist, seen, false)
		}
	}
	return finish(t, []Brief{b}, got, faults, provider, model)[0], nil
}

type rewriteContext struct {
	After       *Prompts
	Instruction string
}

// askBatch asks for the prompts of a batch (what is specific to each piece, with no style yet), twice at most when the answer is not what was asked.
// feedback, when given, lists faults of an earlier answer. It gives nil and the reason when neither answer could be read.
func askBatch(ctx context.Context, c Chatter, t Treatment, s Song, batch []Brief, prior []Prompts, rw *rewriteContext, feedback string) ([]Prompts, string) {
	user := piecesBlock(t, s, batch, prior, rw)
	if feedback != "" {
		user += "\nYour earlier answer for these pieces had these faults; write them again and put them right:\n" + feedback
	}
	var why string
	for try := 0; try < 2; try++ {
		prompt := user
		if try > 0 {
			prompt += "\nYour previous answer was not what was asked (" + why + "). Reply with the JSON object only."
		}
		reply, err := c.Chat(ctx, piecesSystem, prompt, 400+480*len(batch))
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err().Error()
			}
			why = err.Error()
			continue
		}
		got, err := parsePieces(reply, batch, t)
		if err != nil {
			why = err.Error()
			continue
		}
		return got, ""
	}
	return nil, why
}

func lastTwo(p []Prompts) []Prompts {
	if len(p) > 2 {
		return p[len(p)-2:]
	}
	return p
}

const piecesSystem = "You are a music video director writing the prompts of each piece of a video. Reply with ONE JSON object and nothing else, in English:\n" +
	`{"pieces": [{"n": <the number of the piece>, "image_prompt": "<25 to 40 words: ONLY what is specific to this piece: the subject, the place, the action, the light of the moment>", ` +
	`"video_prompt": "<15 to 30 words: only the MOTION: what moves, how the camera moves, how fast>", "camera": "<at most 8 words>", ` +
	`"shot_size": "<wide, medium, close or detail>", "set": "<one of the treatment's sets, written exactly as listed>", "energy": "<low, mid or high>", "cast": ["<names of the cast members in the picture>"], ` +
	`"singer_on_camera": <true only if the cast's singer is in the picture and is shown singing>, ` +
	`"continuity_note": "<one sentence: what links this piece to the one before: the same place, the same object, a look carried over, a cut on an action>"}]}` + "\n" +
	"One entry for every piece given, in order, with its number. Rules: " +
	"(1) Do NOT repeat the palette, era, grain or lens of the treatment: they are added to every image prompt afterwards. " +
	"(2) Turn the lines of the piece into a picture (a metaphor or the scene they suggest); never copy them word for word and never ignore them. " +
	"(3) Vary the shot size: never more than two pieces in a row with the same size, and use all of wide, medium, close and detail over the song. " +
	"(4) Vary the camera: never the same camera in three pieces in a row. " +
	"(5) The choruses have more motion and light than the verses (energy high or mid against low) unless the arc says otherwise. " +
	"(6) Use every member of the cast in at least one piece. " +
	"(7) singer_on_camera is true only for a piece whose cast includes the singer; a song with no singer in the cast has it false everywhere. " +
	"(8) Every piece is in one of the treatment's sets (\"set\"): use all of them over the song, none in more than 40% of the pieces, and move to another set when the lines name another place. " +
	"(9) Two pieces never show the same picture: if the subject stands or looks in the same place as another piece, change the place, the action or the object. " +
	"(10) The first piece of the song opens the video: its continuity note says so, it does not refer to a piece before. " +
	"(11) A piece is ONE continuous shot of a few seconds: its video prompt never asks for cuts (no \"rapid cuts\", \"quick cuts\", \"jump cut\", \"montage\") and never contradicts itself " +
	"(not \"handheld drift\" together with \"no camera shake\", not a zoom together with \"static frame\"). " +
	"(12) Every video prompt describes a different movement: do not write one that is another's with another subject. " +
	"(13) With a singer in the cast, every chorus has a piece that shows the singer singing on camera (singer_on_camera true, and the picture shows them singing). " +
	"(14) When a piece shows a member of the cast, the camera never goes round them (no orbit, no circling, no rotation around the person, no 360): the animation only knows their front, so a turn invents another face; use a push-in, a pull-back, a slow pan or a gentle sideways drift." +
	"(15) No text on the picture. No preamble, no code fences."

func piecesBlock(t Treatment, s Song, batch []Brief, prior []Prompts, rw *rewriteContext) string {
	var b strings.Builder
	if s.Title != "" {
		fmt.Fprintf(&b, "Song: %s\n", s.Title)
	}
	if s.Style != "" {
		fmt.Fprintf(&b, "Music style and voice (to know the music; never write it into a picture): %s\n", s.Style)
	}
	raw, _ := json.Marshal(struct {
		Logline string       `json:"logline"`
		Look    Look         `json:"look"`
		Arc     string       `json:"arc"`
		Cast    []CastMember `json:"cast"`
		Sets    []string     `json:"sets,omitempty"`
	}{t.Logline, t.Look, t.Arc, t.Cast, t.Sets})
	fmt.Fprintf(&b, "Treatment (approved): %s\n", raw)
	if names, counts := setCounts(t, prior); len(names) > 0 && len(prior) > 0 {
		var parts []string
		for i, n := range names {
			parts = append(parts, fmt.Sprintf("%s ×%d", n, counts[i]))
		}
		fmt.Fprintf(&b, "Pieces per set so far (use the sets with fewer pieces first): %s\n", strings.Join(parts, "; "))
	}
	for i, p := range lastTwo(prior) {
		fmt.Fprintf(&b, "Written before (%d of %d back): set: %s | image: %s | camera: %s | size: %s | note: %s\n", len(lastTwo(prior))-i, len(lastTwo(prior)), p.Set, StripStyle(p.ImagePrompt, t), p.Camera, p.ShotSize, p.ContinuityNote)
	}
	if rw != nil && rw.After != nil {
		fmt.Fprintf(&b, "The piece after this one (already written, do not repeat it): image: %s | camera: %s\n", StripStyle(rw.After.ImagePrompt, t), rw.After.Camera)
	}
	if rw != nil && rw.Instruction != "" {
		fmt.Fprintf(&b, "The person asks for this change: %s\n", rw.Instruction)
	}
	b.WriteString("Pieces to write:\n")
	for _, p := range batch {
		fmt.Fprintf(&b, "%d. section %q, %.1f seconds", p.N, p.Section, p.Seconds)
		if len(p.Lines) > 0 {
			fmt.Fprintf(&b, ", lines sung: %s", strings.Join(p.Lines, " / "))
		} else {
			b.WriteString(", nothing is sung (instrumental)")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func parsePieces(reply string, batch []Brief, t Treatment) ([]Prompts, error) {
	raw, err := object(reply)
	if err != nil {
		return nil, err
	}
	var in struct {
		Pieces []struct {
			N              int      `json:"n"`
			ImagePrompt    string   `json:"image_prompt"`
			VideoPrompt    string   `json:"video_prompt"`
			Camera         string   `json:"camera"`
			ShotSize       string   `json:"shot_size"`
			Set            string   `json:"set"`
			Energy         string   `json:"energy"`
			Cast           []string `json:"cast"`
			SingerOnCamera bool     `json:"singer_on_camera"`
			ContinuityNote string   `json:"continuity_note"`
		} `json:"pieces"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return nil, fmt.Errorf("the JSON cannot be read: %v", err)
	}
	if len(in.Pieces) != len(batch) {
		return nil, fmt.Errorf("it has %d pieces and %d were asked", len(in.Pieces), len(batch))
	}
	out := make([]Prompts, len(batch))
	for i, p := range in.Pieces {
		if p.N != batch[i].N {
			return nil, fmt.Errorf("entry %d is piece %d, expected %d", i+1, p.N, batch[i].N)
		}
		if len(strings.Fields(p.ImagePrompt)) < minPromptWords || len(strings.Fields(p.VideoPrompt)) < minPromptWords {
			return nil, fmt.Errorf("piece %d has no image prompt or no video prompt", p.N)
		}
		var cast []string
		for _, c := range p.Cast {
			if c = strings.TrimSpace(c); c != "" {
				cast = append(cast, c)
			}
		}
		out[i] = Prompts{ImagePrompt: strings.TrimSpace(p.ImagePrompt), VideoPrompt: strings.TrimSpace(p.VideoPrompt), Camera: strings.TrimSpace(p.Camera),
			ShotSize: strings.ToLower(strings.TrimSpace(p.ShotSize)), Set: setOr(t, p.Set), Energy: strings.ToLower(strings.TrimSpace(p.Energy)), Cast: cast,
			SingerOnCamera: p.SingerOnCamera, ContinuityNote: strings.TrimSpace(p.ContinuityNote), By: ByDirector}
	}
	return out, nil
}

// shotPlan is the shot size the variety plan expects for piece n of a song: the four sizes in turn, so no three in a row are alike.
var shotPlan = []string{"wide", "medium", "close", "detail"}

// FallbackPrompts are the prompts of a piece when no model could write them. They are made from the treatment: the cast member (the singer when the piece
// is sung and the cast has one), the set and the shot size the variety plan expects for that piece, and, when the arc of the treatment says what the section
// shows, that in English. The lines of the song are never put in the picture's prompt (they may be in another language, and a picture is not a caption); they
// stay in the piece's lines. They never use the music prompt of the song (its genre, its instruments, its voice).
func FallbackPrompts(t Treatment, s Song, b Brief) Prompts {
	n := b.N
	if n < 1 {
		n = 1
	}
	shot := shotPlan[(n-1)%len(shotPlan)]
	// the set is a place of the treatment (never an object it lists by mistake); with no place, the picture names none
	set := ""
	if places := t.Places(); len(places) > 0 {
		set = places[(n-1)%len(places)]
	}
	var who *CastMember
	singer, hasSinger := t.Singer()
	switch {
	case hasSinger && len(b.Lines) > 0:
		who = &singer
	case len(t.Cast) > 0:
		for i := range t.Cast {
			if !t.Cast[i].Singer {
				who = &t.Cast[i]
				break
			}
		}
		if who == nil {
			who = &t.Cast[0]
		}
	}
	// the whole description of the cast member, never cut: it is what keeps the person the same in every piece
	var img strings.Builder
	switch {
	case who != nil:
		fmt.Fprintf(&img, "%s, %s", who.Name, lowerArticle(strings.TrimRight(strings.TrimSpace(who.Description), ".,")))
	default:
		img.WriteString("A cinematic still")
	}
	if set != "" {
		img.WriteString(", in " + lowerArticle(strings.TrimRight(set, ".")))
	}
	fmt.Fprintf(&img, ", %s shot.", shot)
	if arc := arcFor(t.Arc, b.Section); arc != "" {
		// what the treatment says the section shows; without it the picture says nothing about the section (never "the chorus of the song")
		img.WriteString(" " + arc)
		if !strings.HasSuffix(arc, ".") {
			img.WriteString(".")
		}
	}
	// the video says what the subject of the piece does, and how the camera moves
	subject := "the subject"
	if who != nil {
		subject = who.Name
	}
	sings := hasSinger && who != nil && who.Name == singer.Name && len(b.Lines) > 0
	camera, motion, energy := "slow push-in", subject+" barely moves while the camera pushes in slowly", "low"
	if sings {
		motion = subject + " sings to the camera, barely moving, while it pushes in slowly"
	}
	switch sec := strings.ToLower(b.Section); {
	case strings.Contains(sec, "chorus") || strings.Contains(sec, "estribillo") || strings.Contains(sec, "coro"):
		camera, motion, energy = "handheld, following the beat", subject+" moves with the beat while the handheld camera follows and circles", "high"
		if sings {
			motion = subject + " sings with the beat, moving, while the handheld camera follows and circles"
		}
	case strings.Contains(sec, "bridge") || strings.Contains(sec, "puente"):
		camera, motion, energy = "slow orbit", "the camera orbits slowly around "+subject+", who stays still", "mid"
	case strings.Contains(sec, "instrumental") || strings.Contains(sec, "intro") || strings.Contains(sec, "outro"):
		camera, motion = "slow pan", "the camera pans slowly across the scene while "+subject+" stands almost still"
	}
	if who != nil && shot == "wide" {
		shot = "medium" // a person in a wide shot has a face too small to keep (see checkBatch)
	}
	p := Prompts{ImagePrompt: img.String(), VideoPrompt: motion, Camera: camera, ShotSize: shot, Set: set, Energy: energy, By: ByFallback}
	if who != nil {
		p.Cast = []string{who.Name}
		p.SingerOnCamera = hasSinger && who.Name == singer.Name && len(b.Lines) > 0
	}
	if n == 1 {
		p.ContinuityNote = "Opens the video."
	}
	return p
}

// lowerArticle writes "A tall man" as "a tall man" so that it follows a comma in a sentence; any other first word is left as it is.
func lowerArticle(s string) string {
	for _, a := range []string{"A ", "An ", "The "} {
		if strings.HasPrefix(s, a) {
			return strings.ToLower(a) + s[len(a):]
		}
	}
	return s
}

var arcLabel = regexp.MustCompile(`(?i)\b(intro|verse|chorus|pre-chorus|bridge|outro|interlude|instrumental|solo|refrain|estribillo|puente|estrofa|coro)\s*\d*\s*:`)

// arcFor is what the arc of a treatment says about a section ("Verse 1: ... Chorus: ..."), or "" when it names no such section. The arc is in English.
func arcFor(arc, section string) string {
	sec := strings.ToLower(strings.TrimSpace(section))
	if sec == "" {
		return ""
	}
	locs := arcLabel.FindAllStringSubmatchIndex(arc, -1)
	for i, l := range locs {
		label := strings.ToLower(strings.Join(strings.Fields(arc[l[0]:l[1]-1]), " "))
		name := strings.TrimSpace(strings.TrimRightFunc(label, func(r rune) bool { return r >= '0' && r <= '9' || r == ' ' }))
		if !(label == sec || strings.HasPrefix(sec, name) || strings.HasPrefix(label, sec)) {
			continue
		}
		end := len(arc)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(arc[l[1]:end]), ";"))
	}
	return ""
}

// setOr is the treatment's set a name stands for, or the name as it was written when it is none of them (the check says so).
func setOr(t Treatment, name string) string {
	if m := matchSet(t, name); m != "" {
		return m
	}
	return strings.TrimSpace(name)
}
