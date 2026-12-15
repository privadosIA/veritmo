package director

// places.go: a set of a treatment is a PLACE where the action happens (a street, a rooftop, a room, the sea), possibly with its situation ("a city street under
// neon rain"), never an object ("a glowing radio screen"), a person or a crowd ("a man running", "a crowd of dancers") or a reflection. The treatment
// asks for places, the check says which sets are not, and the fallback prompts use only the sets that are.

import (
	"regexp"
	"strings"
)

// placeWords are the nouns that make a set a place.
var placeWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`street road alley avenue boulevard highway freeway motorway crossroads intersection sidewalk city town village district
		neighborhood neighbourhood downtown skyline plaza square courtyard yard playground park garden forest woods wood jungle field meadow farm orchard
		desert mountain hill valley cliff cave canyon island beach shore coast sea ocean lake river canal waterfront harbor harbour port dock pier bridge tunnel
		rooftop roof terrace balcony room bedroom bathroom kitchen attic basement cellar hall hallway corridor lobby elevator stairwell staircase house home
		apartment flat cabin hut tent castle palace church temple chapel cathedral lighthouse tower skyscraper building warehouse factory garage junkyard
		club nightclub bar pub cafe café diner restaurant stage studio theatre theater cinema arcade dancefloor ballroom arena stadium gym rink pool library
		school classroom hospital office shop store market mall supermarket airport hotel motel station platform subway metro train bus car taxi boat ship
		ferry yacht spaceship planet moon wasteland ruins cemetery graveyard carnival fairground circus landscape riverbank crossing parking depot terminus terminal quay wharf pavement bunker shelter lounge saloon tavern inn kiosk booth lab laboratory
		workshop gallery museum auditorium campus trail path track railway runway orbit space galaxy sky clearing swamp marsh glacier tundra savanna reef lagoon`) {
		placeWords[w] = true
	}
}

// placeHeadEnd cuts a set where it stops naming a place and starts describing what is in it ("a rooftop with a view", "a radio showing static", "a crowd of
// figures").
var placeHeadEnd = regexp.MustCompile(`(?i)\s(with|showing|of|where|playing|holding|surrounded|reflecting|displaying|featuring|full of|filled|containing)\s|,`)

// IsPlace reports whether a set names a place: a word that is a place comes before the set starts to describe what is in it. "A city street glowing under
// neon lights" and "A rooftop with a view of the city" are places; "A glowing radio screen showing static", "A man running through the rain" and "A crowd of
// glowing figures" are not.
func IsPlace(set string) bool {
	head := set
	if loc := placeHeadEnd.FindStringIndex(set); loc != nil {
		head = set[:loc[0]]
	}
	for _, w := range words(head) {
		if placeWords[w] || (strings.HasSuffix(w, "s") && placeWords[strings.TrimSuffix(w, "s")]) {
			return true
		}
	}
	return false
}

// Places are the sets of a treatment that are places, in their order.
func (t Treatment) Places() []string {
	var out []string
	for _, s := range t.Sets {
		if IsPlace(s) {
			out = append(out, s)
		}
	}
	return out
}
