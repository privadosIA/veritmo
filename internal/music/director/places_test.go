package director

import (
	"strings"
	"testing"
)

// The sets the 8B model wrote for "Neon Rain": three are places, three are an object, an action and a reflection.
var neonRainSets = []string{
	"A city street glowing under neon lights during a rainstorm",
	"A man running through the rain with a radio playing in his ear",
	"A rooftop with a view of the city, surrounded by neon lights",
	"A crowd of glowing figures dancing in the rain",
	"A glowing radio screen showing static and a message",
	"A reflection of the man in a puddle of neon light",
}

func TestASetIsAPlaceNeverAnObjectAPersonOrAnAction(t *testing.T) {
	want := []bool{true, false, true, false, false, false}
	for i, s := range neonRainSets {
		if got := IsPlace(s); got != want[i] {
			t.Errorf("IsPlace(%q) = %v, want %v", s, got, want[i])
		}
	}
	for _, place := range []string{"the lighthouse at dusk", "a crowded bar", "the boats coming back to the harbour", "an empty stage", "the sea under the moon"} {
		if !IsPlace(place) {
			t.Errorf("IsPlace(%q) = false, want true", place)
		}
	}
}

func TestATreatmentWithSetsThatAreNotPlacesIsFaulty(t *testing.T) {
	tr := Treatment{Sets: neonRainSets, Cast: []CastMember{{Name: "Evan", Description: "x", Singer: true}}}
	faults := strings.Join(checkTreatment(tr, Song{Lyrics: "la"}), "\n")
	for _, s := range []string{neonRainSets[1], neonRainSets[3], neonRainSets[4], neonRainSets[5]} {
		if !strings.Contains(faults, `the set "`+s+`" is not a place`) {
			t.Errorf("no fault for %q in:\n%s", s, faults)
		}
	}
	if strings.Contains(faults, neonRainSets[0]) || strings.Contains(faults, neonRainSets[2]) {
		t.Errorf("a place was faulted:\n%s", faults)
	}
}

// The fallback of the 4.3 test said "Evan, A tall, in A glowing radio screen showing static and a message, wide shot. The chorus of the song.": the
// description cut at its first comma, an object for a set, the name of the section as a sentence.
func TestTheFallbackNeverCutsTheCastNorSetsAnObjectNorNamesTheSection(t *testing.T) {
	tr := Treatment{
		Cast: []CastMember{{Name: "Evan", Description: "A tall, lean man with slicked-back hair and a confident smirk, wearing a neon jacket", Singer: true}},
		Sets: neonRainSets,
	}
	for n := 1; n <= 8; n++ {
		p := FallbackPrompts(tr, Song{}, Brief{N: n, Section: "chorus", Lines: []string{"x"}})
		if !strings.Contains(p.ImagePrompt, "a tall, lean man with slicked-back hair and a confident smirk, wearing a neon jacket") {
			t.Errorf("piece %d: the description of the cast is cut: %q", n, p.ImagePrompt)
		}
		if p.Set != neonRainSets[0] && p.Set != neonRainSets[2] {
			t.Errorf("piece %d: the set is %q, which is not a place of the treatment", n, p.Set)
		}
		if strings.Contains(strings.ToLower(p.ImagePrompt), "of the song") || strings.Contains(strings.ToLower(p.ImagePrompt), "the chorus") {
			t.Errorf("piece %d names its section: %q", n, p.ImagePrompt)
		}
		if !strings.Contains(p.VideoPrompt, "Evan") {
			t.Errorf("piece %d: the video does not say what its subject does: %q", n, p.VideoPrompt)
		}
	}
	// no place at all in the treatment: the picture names none
	tr.Sets = neonRainSets[3:]
	if p := FallbackPrompts(tr, Song{}, Brief{N: 1}); p.Set != "" || strings.Contains(p.ImagePrompt, ", in ") {
		t.Errorf("with no place the fallback invented one: %q (%q)", p.Set, p.ImagePrompt)
	}
}
