package director

// similar.go: when two pieces have the same picture. The comparison is on what is specific to a piece: the style the treatment adds, the words that describe
// the cast (they are in every piece) and the common words of English are left out, so "Luz stands at the lighthouse" is not different from "Luz stands at
// the lighthouse door" because of a door, and two pieces are not alike only because they share the singer.

import "strings"

// similarJaccard is how much of their content words two image prompts share to be the same picture whatever else they say.
const similarJaccard = 0.7

var stopWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the and or but of in on at to from by with without for into onto over under through toward towards as is are was were be been being it its
		their her his she he they them this that these those while where when as if so than then there here up down out off around behind beside near against across along
		one two some each every all both very more most just still only also not no`) {
		m[w] = true
	}
	return m
}()

// picture is what a piece shows, as the comparison sees it.
type picture struct {
	N      int
	Words  map[string]bool
	Set    string
	Shot   string
	Action string
	// Motion are the content words of its video prompt.
	Motion map[string]bool
	// Brief is the first words of the prompt, to tell the model what is taken.
	Brief string
}

// pictureOf is the picture of a piece's prompts: n is its number (0 when it is not one of this song's pieces).
func pictureOf(p Prompts, t Treatment, n int) picture {
	skip := map[string]bool{}
	for _, c := range t.Cast {
		for _, w := range words(c.Name + " " + c.Description) {
			skip[w] = true
		}
	}
	specific := StripStyle(p.ImagePrompt, t)
	pic := picture{N: n, Words: map[string]bool{}, Motion: motionWords(p.VideoPrompt, t), Set: strings.ToLower(strings.TrimSpace(p.Set)), Shot: strings.ToLower(p.ShotSize)}
	var ordered []string
	for _, w := range words(specific) {
		if stopWords[w] || skip[w] || len(w) < 3 {
			continue
		}
		if !pic.Words[w] {
			ordered = append(ordered, w)
		}
		pic.Words[w] = true
	}
	// the action: what the subject does is the first content word after the subject, which is the verb in the way a prompt is written
	if len(ordered) > 0 {
		pic.Action = ordered[0]
	}
	if f := strings.Fields(specific); len(f) > 12 {
		pic.Brief = strings.Join(f[:12], " ") + "…"
	} else {
		pic.Brief = specific
	}
	return pic
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	both := 0
	for w := range a {
		if b[w] {
			both++
		}
	}
	return float64(both) / float64(len(a)+len(b)-both)
}

// similarPictures says whether two pieces show the same picture.
func similarPictures(a, b picture) bool {
	j := jaccard(a.Words, b.Words)
	if j >= similarJaccard {
		return true
	}
	// the same thing done in the same set is the same picture, framed or not in another size: "stands at the lighthouse" six times
	return a.Set != "" && a.Set == b.Set && a.Action != "" && a.Action == b.Action
}

// takenText tells the model which pictures are already used, so it writes another: its set, its shot size and how it begins.
func takenText(pics []picture) string {
	var b strings.Builder
	for _, p := range pics {
		b.WriteString("  - ")
		if p.N > 0 {
			b.WriteString("piece " + itoa(p.N) + ": ")
		}
		var parts []string
		if p.Set != "" {
			parts = append(parts, "set “"+p.Set+"”")
		}
		if p.Shot != "" {
			parts = append(parts, p.Shot+" shot")
		}
		parts = append(parts, "“"+p.Brief+"”")
		b.WriteString(strings.Join(parts, ", ") + "\n")
	}
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

// setCounts is how many of the pieces are in each set of the treatment, in the order of the treatment's sets.
func setCounts(t Treatment, all []Prompts) (names []string, counts []int) {
	idx := map[string]int{}
	for i, s := range t.Sets {
		names = append(names, s)
		idx[strings.ToLower(s)] = i
	}
	counts = make([]int, len(names))
	for _, p := range all {
		if i, ok := idx[strings.ToLower(strings.TrimSpace(p.Set))]; ok {
			counts[i]++
		}
	}
	return names, counts
}

// matchSet is the set of the treatment a name stands for, "" when none: the same name in any case, or one that contains the other.
func matchSet(t Treatment, name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return ""
	}
	for _, s := range t.Sets {
		if strings.ToLower(s) == name {
			return s
		}
	}
	var found string
	for _, s := range t.Sets {
		l := strings.ToLower(s)
		if strings.Contains(l, name) || strings.Contains(name, l) {
			if found != "" {
				return ""
			}
			found = s
		}
	}
	return found
}
