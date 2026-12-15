package director

// check.go: what is checked of what the model wrote, so the prompts of a song are not the same picture fourteen times. A check finds faults; the caller asks
// the model again once with them listed, and what still fails is kept and marked for review (or, for a repeated picture, written by the fallback).

import (
	"fmt"
	"regexp"
	"strings"
)

// commonTailWords is how many words at the end of two image prompts must be the same for them to count as sharing a tail.
const commonTailWords = 8

// minSets and maxSets are how many sets a treatment lists.
const (
	minSets = 3
	maxSets = 8
)

// maxSetShare is the largest share of the pieces of a song that may be in one set, checked from minPiecesForSets pieces on.
const (
	maxSetShare      = 0.4
	minPiecesForSets = 8
)

// fault is something found wrong in a batch. Pieces are the numbers of the pieces it concerns (none: the batch as a whole, put on its last piece).
type fault struct {
	Pieces []int
	Text   string
	// Repeat says the fault is a picture the model wrote for two pieces; Taken lists the pictures it is like, to tell the model which are used.
	Repeat bool
	Taken  []picture
}

// cameraRound finds a video prompt in which the camera orbits, circles or turns around a person (an orbit, a circling or rotating move, "around her").
var cameraRound = regexp.MustCompile(`(?i)\borbit\w*|\bcircl(?:e|es|ing|ed)\s+(?:around|round|the|her|him|them)\b|\brotat\w*\s+(?:around|round)\b|\b(?:around|round)\s+(?:her|him|them|the\s+(?:singer|woman|man|girl|boy|dancer|figure|subject|person|performer))\b|\b360\b`)

// personTurns finds a video prompt in which the person turns, spins or looks away: the animation model shows a face it has not seen, and does it badly when the
// face is small (a medium shot keeps it large enough to be kept; measured 2026-12-15).
var personTurns = regexp.MustCompile(`(?i)(?:\b(?:the|a|an|its|their|sharp|tight|sudden|every|each)\s+)?\b(?:turn|turns|turning|turned|spin|spins|spinning|twirl\w*|pivot\w*|(?:look|looks|looking|face|faces|facing|glance|glances|glancing)\s+(?:away|back|over))\b`)

// personTurn is the words in a video prompt in which the person turns ("" when none): "turns", "spins", "looks away"; not the noun in "the turns of the road".
func personTurn(video string) string {
	for _, m := range personTurns.FindAllString(video, -1) {
		first := strings.ToLower(strings.Fields(m)[0])
		switch first {
		case "the", "a", "an", "its", "their", "sharp", "tight", "sudden", "every", "each":
			continue
		}
		return m
	}
	return ""
}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}']+`)

func words(s string) []string { return wordRe.FindAllString(strings.ToLower(s), -1) }

// sameKey is what two image prompts are compared by: the same words in any case and spacing are the same picture.
func sameKey(s string) string { return strings.Join(words(s), " ") }

// sectionWords are the names of the parts of a song the arc of a treatment may refer to.
var sectionWords = map[string]bool{"intro": true, "verse": true, "chorus": true, "bridge": true, "outro": true, "instrumental": true, "solo": true,
	"refrain": true, "interlude": true, "breakdown": true, "drop": true, "estribillo": true, "puente": true, "estrofa": true, "coro": true}

// checkTreatment finds what is wrong with a treatment: an arc that names a section the song does not have, a singer where the song has no voice and
// none where it has one, a singer that does not fit the voice.
func checkTreatment(t Treatment, s Song) []string {
	var out []string
	if len(s.Sections) > 0 {
		have := map[string]bool{}
		for _, sec := range s.Sections {
			for _, w := range words(sec) {
				have[w] = true
			}
		}
		named := map[string]bool{}
		for _, w := range words(t.Arc) {
			if sectionWords[w] && !have[w] && !named[w] {
				named[w] = true
				out = append(out, fmt.Sprintf("the arc names a %s and the song has none (its sections are %s)", w, strings.Join(s.Sections, ", ")))
			}
		}
	}
	if n := len(t.Sets); n < minSets || n > maxSets {
		out = append(out, fmt.Sprintf("list %d to %d sets (a place and a situation each, from the lyrics and the idea): there are %d", minSets, maxSets, n))
	}
	for _, set := range t.Sets {
		if !IsPlace(set) {
			out = append(out, fmt.Sprintf("the set %q is not a place: a set is where the action happens (a street, a rooftop, a room, the sea) and its situation, never an object, a person, a crowd or an action", set))
		}
	}
	singer, has := t.Singer()
	voice := strings.TrimSpace(s.Lyrics) != ""
	switch {
	case voice && !has:
		out = append(out, "the song has a voice: one member of the cast must be the singer")
	case !voice && has:
		out = append(out, "the song has no voice: nobody in the cast is the singer")
	case has:
		if v, d := voiceGender(s.Style), genderOf(singer.Description+" "+singer.Name); v != "" && d != "" && v != d {
			out = append(out, fmt.Sprintf("the singer is described as a %s and the voice of the song is %s", d, v))
		}
	}
	return out
}

var (
	femaleVoice = regexp.MustCompile(`(?i)\b(female|woman|women|girl|mujer|femenin\w*|soprano|alto)\b`)
	maleVoice   = regexp.MustCompile(`(?i)\b(male|man|men|boy|hombre|masculin\w*|baritone|tenor|bass)\b`)
	femaleDesc  = regexp.MustCompile(`(?i)\b(woman|female|girl|lady|she|her|mujer|chica|señora)\b`)
	maleDesc    = regexp.MustCompile(`(?i)\b(man|male|boy|guy|he|his|hombre|chico|señor)\b`)
)

// voiceGender is "female" or "male" when the style of the song says which voice sings, and "" when it does not.
func voiceGender(style string) string {
	switch {
	case femaleVoice.MatchString(style):
		return "female"
	case maleVoice.MatchString(style):
		return "male"
	}
	return ""
}

// genderOf is what a description of a person says they are, "" when it says nothing.
func genderOf(desc string) string {
	switch {
	case femaleDesc.MatchString(desc):
		return "female"
	case maleDesc.MatchString(desc):
		return "male"
	}
	return ""
}

// NaturalSkin is what Veritmo adds to the style of every image prompt: the models push the reds of a lit face (measured: the skin of the clips that came out
// oversaturated had 1.2-1.6 times the colour of the cast's reference), and saying it keeps the skin as the reference has it.
const NaturalSkin = "natural skin tones"

// StyleSuffix is the look of the treatment as it is put at the end of every image prompt, by Veritmo and once.
func StyleSuffix(t Treatment) string { return styleSuffix(t, true) }

// legacyStyleSuffix is the suffix before NaturalSkin was added: the prompts that were written with it still carry it, and it is taken off like the new one.
func legacyStyleSuffix(t Treatment) string { return styleSuffix(t, false) }

func styleSuffix(t Treatment, natural bool) string {
	var parts []string
	for _, p := range []string{t.Look.Palette, t.Look.Era, t.Look.Grain, t.Look.Lens} {
		if p = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(p), ".")); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	if natural {
		parts = append(parts, NaturalSkin)
	}
	return "Style: " + strings.Join(parts, "; ") + "."
}

// WithStyle is the image prompt a piece is made with: what is specific to it and the style of the treatment at the end, once.
func WithStyle(specific string, t Treatment) string {
	specific = strings.TrimSpace(StripStyle(specific, t))
	if suffix := StyleSuffix(t); suffix != "" {
		return specific + " " + suffix
	}
	return specific
}

// StripStyle takes the style suffix off an image prompt (every time the model or an earlier writing left it, with or without NaturalSkin), for what is compared
// or shown to the model.
func StripStyle(prompt string, t Treatment) string {
	suffixes := []string{StyleSuffix(t), legacyStyleSuffix(t)}
	if suffixes[0] == "" {
		return strings.TrimSpace(prompt)
	}
	for stripped := true; stripped; {
		stripped = false
		for _, suffix := range suffixes {
			if strings.HasSuffix(strings.TrimSpace(prompt), suffix) {
				prompt = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(prompt), suffix))
				stripped = true
			}
		}
	}
	return strings.TrimSpace(prompt)
}

// lastWords are the last n words of a text as the same words compare them.
func lastWords(s string, n int) []string {
	w := words(s)
	if len(w) < n {
		return nil
	}
	return w[len(w)-n:]
}

// sharedTail finds the tail more than half of the image prompts of a batch share: the pieces that share it and its length in words. It is empty for a
// batch of fewer than four pieces.
func sharedTail(prompts []string) (members []int, length int) {
	if len(prompts) < 4 {
		return nil, 0
	}
	groups := map[string][]int{}
	for i, p := range prompts {
		if tail := lastWords(p, commonTailWords); tail != nil {
			k := strings.Join(tail, " ")
			groups[k] = append(groups[k], i)
		}
	}
	for _, g := range groups {
		if len(g)*2 <= len(prompts) {
			continue
		}
		// the longest tail all of them share
		length = commonTailWords
		for {
			ref := lastWords(prompts[g[0]], length+1)
			if ref == nil {
				break
			}
			same := true
			for _, i := range g[1:] {
				other := lastWords(prompts[i], length+1)
				if other == nil || strings.Join(other, " ") != strings.Join(ref, " ") {
					same = false
					break
				}
			}
			if !same {
				break
			}
			length++
		}
		return g, length
	}
	return nil, 0
}

// stripTail takes the last n words off a text, keeping its own punctuation up to the word before.
func stripTail(s string, n int) string {
	locs := wordRe.FindAllStringIndex(s, -1)
	if n <= 0 || len(locs) <= n {
		return s
	}
	return strings.TrimRight(strings.TrimSpace(s[:locs[len(locs)-n][0]]), ",;: ")
}

var sizeWords = []struct{ name, pattern string }{
	{"wide", `wide|establishing|panoramic|long shot`}, {"medium", `medium`}, {"close", `close-up|close up|closeup`}, {"detail", `detail|macro|insert`},
}

// sizesNamedBy are the shot sizes a text names.
func sizesNamedBy(s string) []string {
	var out []string
	low := strings.ToLower(s)
	for _, z := range sizeWords {
		if regexp.MustCompile(`\b(` + z.pattern + `)`).MatchString(low) {
			out = append(out, z.name)
		}
	}
	return out
}

func normCamera(s string) string { return strings.Join(words(s), " ") }

func isSection(brief Brief, name string) bool {
	return strings.Contains(strings.ToLower(brief.Section), name)
}

// checkBatch finds what is wrong with the pieces of a batch (got, specific text only) given the pieces written before it (history, in order), the
// pictures already used (seen: the pictures of the pieces written before by the model and not marked for review, never the fallback's) and whether this is
// the last batch of the song. Pieces written by the fallback are not checked.
func checkBatch(t Treatment, s Song, batch []Brief, got []Prompts, history []Prompts, seen []picture, last bool) []fault {
	var out []fault
	// the same picture as another piece (the model's own, never a fallback or a piece marked for review)
	inBatch := []picture{}
	for i, p := range got {
		if p.By == ByFallback {
			continue
		}
		pic := pictureOf(p, t, batch[i].N)
		var like []picture
		for _, o := range append(append([]picture{}, seen...), inBatch...) {
			if similarPictures(pic, o) {
				like = append(like, o)
			}
		}
		if len(like) > 0 {
			out = append(out, fault{Pieces: []int{batch[i].N}, Text: repeatsText(batch[i].N, like[0].N), Repeat: true, Taken: like})
		}
		inBatch = append(inBatch, pic)
	}
	// a set that is not one of the treatment's
	if len(t.Sets) > 0 {
		for i, p := range got {
			if p.By != ByFallback && matchSet(t, p.Set) == "" {
				out = append(out, fault{Pieces: []int{batch[i].N}, Text: fmt.Sprintf("piece %d is in the set %q, which is not one of the treatment's: choose one of %s", batch[i].N, p.Set, strings.Join(t.Sets, "; "))})
			}
		}
	}
	// the camera goes round a person of the cast: the animation model has never seen them from the side or from behind and invents another face
	for i, p := range got {
		if p.By == ByFallback || len(t.Shows(p)) == 0 {
			continue
		}
		if m := cameraRound.FindString(p.VideoPrompt); m != "" {
			out = append(out, fault{Pieces: []int{batch[i].N}, Text: fmt.Sprintf("piece %d shows %s and its video prompt has the camera go round them (%q): the animation model has only seen their front and invents another face when the view turns; use a push-in, a pull-back, a slow pan or a small sideways drift instead", batch[i].N, t.Shows(p)[0].Name, m)})
		}
	}
	// a person of the cast in a wide shot: the face is 40 to 60 px wide, too small for the editing and the animation models to keep it, so it changes from piece
	// to piece; with a turn it is the case that measured worst. A medium shot or closer keeps it large.
	for i, p := range got {
		if p.By == ByFallback || len(t.Shows(p)) == 0 || p.ShotSize != "wide" {
			continue
		}
		who := t.Shows(p)[0].Name
		if m := personTurn(p.VideoPrompt); m != "" {
			out = append(out, fault{Pieces: []int{batch[i].N}, Text: fmt.Sprintf("piece %d shows %s in a wide shot and its video prompt has them turn (%q): the face is too small to keep and the turn invents another one; make it a medium shot or closer (shot_size medium or close)", batch[i].N, who, m)})
			continue
		}
		out = append(out, fault{Pieces: []int{batch[i].N}, Text: fmt.Sprintf("piece %d shows %s in a wide shot: their face will be too small for the models to keep it the same as in the other pieces; make it a medium shot or closer (shot_size medium or close), keeping them in the picture", batch[i].N, who)})
	}
	// more than half of the pictures end the same
	specifics := make([]string, len(got))
	for i, p := range got {
		specifics[i] = p.ImagePrompt
	}
	if members, n := sharedTail(specifics); members != nil {
		var nums []int
		for _, i := range members {
			nums = append(nums, batch[i].N)
		}
		out = append(out, fault{Pieces: nums, Text: fmt.Sprintf("%d of the %d image prompts end with the same %d words: write only what is specific to each piece; the style is added afterwards", len(members), len(got), n)})
	}
	// the same camera in three pieces in a row, the same shot size in three, the same continuity note twice
	all := append(append([]Prompts{}, history...), got...)
	nums := make([]int, len(all))
	for i := range history {
		nums[i] = 0
	}
	for i := range got {
		nums[len(history)+i] = batch[i].N
	}
	for i := len(history); i < len(all); i++ {
		if i >= 2 && nums[i] != 0 {
			if c := normCamera(all[i].Camera); c != "" && c == normCamera(all[i-1].Camera) && c == normCamera(all[i-2].Camera) {
				out = append(out, fault{Pieces: []int{nums[i]}, Text: fmt.Sprintf("piece %d has the same camera (%s) as the two pieces before it: change it", nums[i], all[i].Camera)})
			}
			if z := strings.ToLower(all[i].ShotSize); z != "" && z == strings.ToLower(all[i-1].ShotSize) && z == strings.ToLower(all[i-2].ShotSize) {
				out = append(out, fault{Pieces: []int{nums[i]}, Text: fmt.Sprintf("piece %d is a %s shot like the two pieces before it: change the shot size", nums[i], z)})
			}
		}
		if i >= 1 && nums[i] != 0 {
			if c := sameKey(all[i].ContinuityNote); c != "" && c == sameKey(all[i-1].ContinuityNote) {
				out = append(out, fault{Pieces: []int{nums[i]}, Text: fmt.Sprintf("piece %d has the same continuity note as the piece before: say what links it to that piece", nums[i])})
			}
		}
	}
	// the same movement asked of two pieces: a video prompt that is another's with the subject changed
	var motions []picture
	for _, o := range seen {
		motions = append(motions, o)
	}
	for i, p := range got {
		if p.By == ByFallback {
			continue
		}
		pic := pictureOf(p, t, batch[i].N)
		for _, o := range motions {
			if similarMotion(pic, o) {
				out = append(out, fault{Pieces: []int{batch[i].N}, Text: motionText(batch[i].N, o.N)})
				break
			}
		}
		motions = append(motions, pic)
	}
	// the singer only where the cast's singer is
	singer, hasSinger := t.Singer()
	for i, p := range got {
		if p.SingerOnCamera && (!hasSinger || !contains(p.Cast, singer.Name)) {
			out = append(out, fault{Pieces: []int{batch[i].N}, Text: fmt.Sprintf("piece %d says the singer is on camera, but %s is not among its cast: singer_on_camera is true only when the cast's singer is in the picture", batch[i].N, orNobody(singer.Name, hasSinger))})
		}
	}
	// the singer sings in every chorus
	if hasSinger && strings.TrimSpace(s.Lyrics) != "" {
		share := s.SingerShare
		if share < 1 {
			share = 1
		}
		for lo := 0; lo < len(batch); {
			if !isChorus(batch[lo]) {
				lo++
				continue
			}
			hi := lo
			for hi < len(batch) && isChorus(batch[hi]) {
				hi++
			}
			// a chorus that goes on into the next batch is checked there only when it is the end of the song
			if hi < len(batch) || last {
				var members []int
				sung := 0
				for i := lo; i < hi; i++ {
					members = append(members, batch[i].N)
					if got[i].SingerOnCamera {
						sung++
					}
				}
				if need := minInt(share, hi-lo); sung < need {
					out = append(out, fault{Pieces: members, Text: fmt.Sprintf("the chorus of pieces %d to %d has %d with %s singing on camera and needs %d: set singer_on_camera in a piece that shows %s singing", members[0], members[len(members)-1], sung, singer.Name, need, singer.Name)})
				}
			}
			lo = hi
		}
	}
	// choruses are not verses
	var energies = map[string]bool{}
	hasChorus, hasVerse := false, false
	for i, p := range got {
		if p.By == ByFallback || p.Energy == "" {
			continue
		}
		switch {
		case isSection(batch[i], "chorus") || isSection(batch[i], "estribillo") || isSection(batch[i], "coro"):
			hasChorus = true
		case isSection(batch[i], "verse") || isSection(batch[i], "estrofa"):
			hasVerse = true
		}
		energies[strings.ToLower(p.Energy)] = true
	}
	if hasChorus && hasVerse && len(energies) == 1 {
		out = append(out, fault{Text: "the choruses and the verses of this batch have the same energy: give the choruses more motion and light than the verses"})
	}
	// at the end: no set has more than its share of the song and none is left out, every cast member and every shot size the lens names has been used
	if last && len(t.Sets) > 0 {
		names, counts := setCounts(t, all)
		for i, n := range counts {
			switch {
			case len(all) >= minPiecesForSets && float64(n) > maxSetShare*float64(len(all)):
				out = append(out, fault{Text: fmt.Sprintf("%d of the %d pieces are in the set %q: no set may hold more than %d%% of the song; move some pieces to the other sets", n, len(all), names[i], int(maxSetShare*100))})
			case n == 0 && len(names) <= len(all):
				out = append(out, fault{Text: fmt.Sprintf("the set %q is in no piece: use it", names[i])})
			}
		}
	}
	if last {
		used := map[string]bool{}
		sizes := map[string]bool{}
		var text strings.Builder
		for _, p := range all {
			for _, c := range p.Cast {
				used[strings.ToLower(c)] = true
			}
			if p.ShotSize != "" {
				sizes[strings.ToLower(p.ShotSize)] = true
			}
			text.WriteString(" " + strings.ToLower(p.ImagePrompt))
		}
		for _, c := range t.Cast {
			if !used[strings.ToLower(c.Name)] && !strings.Contains(text.String(), strings.ToLower(c.Name)) {
				out = append(out, fault{Text: fmt.Sprintf("%s, of the cast, is in no piece: show them in at least one", c.Name)})
			}
		}
		for _, z := range sizesNamedBy(t.Look.Lens) {
			if !sizes[z] {
				out = append(out, fault{Text: fmt.Sprintf("the lens of the treatment names %s shots and no piece is one", z)})
			}
		}
	}
	return out
}

func motionText(n, of int) string {
	return fmt.Sprintf("piece %d has almost the same video prompt as piece %d: describe another movement, not the same one with another subject", n, of)
}

func isChorus(b Brief) bool {
	return isSection(b, "chorus") || isSection(b, "estribillo") || isSection(b, "coro")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func repeatsText(n, of int) string {
	if of == 0 {
		return fmt.Sprintf("piece %d has the same picture as an earlier piece: write another", n)
	}
	return fmt.Sprintf("piece %d has the same picture as piece %d: write another, in another set or doing something else", n, of)
}

func orNobody(name string, has bool) string {
	if !has {
		return "the cast has no singer, so nobody"
	}
	return name
}

func contains(list []string, name string) bool {
	for _, s := range list {
		if strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

// listFaults is how the faults are told to the model.
func listFaults(fs []fault) string {
	var b strings.Builder
	for _, f := range fs {
		b.WriteString("- " + f.Text + "\n")
		if len(f.Taken) > 0 {
			b.WriteString("  Pictures already used:\n" + takenText(f.Taken))
		}
	}
	return b.String()
}
