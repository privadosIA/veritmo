package looks

// The tables of the kit (tables.json): what each set admits and has, the things the figure does with the piece each takes, the shots, joins,
// sets and lights, with their names. The plan keeps to them, the pages of a film carry the ones their script needs, and the catalog tells them
// to the screen that edits a scene.

import (
	_ "embed"
	"encoding/json"
	"slices"
)

type named struct {
	Name string `json:"name"`
	ES   string `json:"es"`
	EN   string `json:"en"`
}

type pieceTable struct {
	named
	// Acts are the movements of its own; Also the names a look draws it with besides its own.
	Acts []string `json:"acts,omitempty"`
	Also []string `json:"also,omitempty"`
}

type actTable struct {
	named
	All bool `json:"all,omitempty"` // every piece but the figure can do it
}

type setTable struct {
	named
	// Has are the pieces of the set itself the figure can use; Admits what a scene in it may bring; Props what it gets when it brings nothing
	// that fits; Does what the figure does there when nothing says.
	Has    []string `json:"has"`
	Admits []string `json:"admits"`
	Does   []string `json:"does"`
}

type gestureTable struct {
	named
	Uses []string `json:"uses,omitempty"`
	// In are the only sets where it can be done: what it is done against is there (a window, a post). Empty: any set that admits what it uses.
	In []string `json:"in,omitempty"`
}

type joinTable struct {
	named
	Needs string `json:"needs,omitempty"`
	// OffSet is a join the kits only do with no set: a stored plan may name it, and in a set it does nothing.
	OffSet bool `json:"off_set,omitempty"`
}

//go:embed tables.json
var tablesJSON []byte

var tables = func() (t struct {
	Pieces   []pieceTable   `json:"pieces"`
	Acts     []actTable     `json:"acts"`
	Sets     []setTable     `json:"sets"`
	Lights   []named        `json:"lights"`
	Shots    []named        `json:"shots"`
	Joins    []joinTable    `json:"joins"`
	Gestures []gestureTable `json:"gestures"`
	Symbols  []string       `json:"symbols"`
}) {
	if err := json.Unmarshal(tablesJSON, &t); err != nil {
		panic(err)
	}
	return t
}()

func namesOf[T any](list []T, name func(T) string) []string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = name(x)
	}
	return out
}

func setOf(name string) setTable {
	for _, s := range tables.Sets {
		if s.Name == name {
			return s
		}
	}
	return tables.Sets[len(tables.Sets)-1] // the bare table
}

func gestureOf(name string) gestureTable {
	for _, g := range tables.Gestures {
		if g.Name == name {
			return g
		}
	}
	return gestureTable{}
}

// canDo says whether the figure can do something in a set without bringing what does not belong there.
func canDo(set, does string) bool {
	g := gestureOf(does)
	if g.Name == "" || len(g.In) > 0 && !slices.Contains(g.In, set) {
		return false
	}
	admits := setOf(set).Admits
	return !slices.ContainsFunc(g.Uses, func(u string) bool { return !slices.Contains(admits, u) })
}

// Choice is a thing of a look as the screen that edits a scene offers it.
type Choice struct {
	Name  string `json:"name"`
	Title Text   `json:"title"`
	// Sets are the sets that admit a piece, or the only ones where a movement can be done; Uses the pieces a movement of the figure takes; Needs the piece a join takes.
	Sets  []string `json:"sets,omitempty"`
	Uses  []string `json:"uses,omitempty"`
	Needs string   `json:"needs,omitempty"`
	Acts  []Choice `json:"acts,omitempty"` // what a piece can do
	// NotInVertical is a choice of the letter that a vertical film does not have: it is not offered for one.
	NotInVertical bool `json:"not_in_vertical,omitempty"`
}

// Detail is a look with everything a scene of it can be made of.
type Detail struct {
	Info
	Pieces   []Choice `json:"pieces"`
	Gestures []Choice `json:"gestures"`
	Shots    []Choice `json:"shots"`
	Joins    []Choice `json:"joins"`
	Sets     []Choice `json:"sets"`
	Lights   []Choice `json:"lights"`
	// Lettering is what the letter of a film in this look can be.
	Lettering Letters `json:"lettering"`
}

func choice(n named) Choice { return Choice{Name: n.Name, Title: Text{ES: n.ES, EN: n.EN}} }

// DetailOf is the look of that name with what its scenes are made of, out of the tables of the kit.
func DetailOf(name string) (Detail, bool) {
	info, ok := InfoOf(name)
	if !ok {
		return Detail{}, false
	}
	d := Detail{Info: info, Pieces: []Choice{}, Lettering: LettersOf(name)}
	for _, p := range tables.Pieces {
		if resolve(name, p.Name) != p.Name {
			continue // this look does not draw it
		}
		c := choice(p.named)
		for _, a := range ActsOf(p.Name) {
			i := slices.IndexFunc(tables.Acts, func(x actTable) bool { return x.Name == a })
			c.Acts = append(c.Acts, choice(tables.Acts[i].named))
		}
		for _, s := range tables.Sets {
			if slices.Contains(s.Admits, p.Name) {
				c.Sets = append(c.Sets, s.Name)
			}
		}
		if len(c.Sets) > 0 {
			d.Pieces = append(d.Pieces, c)
		}
	}
	for _, g := range tables.Gestures {
		c := choice(g.named)
		c.Uses, c.Sets = g.Uses, g.In
		d.Gestures = append(d.Gestures, c)
	}
	for _, s := range tables.Shots {
		d.Shots = append(d.Shots, choice(s))
	}
	for _, j := range tables.Joins {
		if j.OffSet {
			continue // every scene of a film stands in a set
		}
		c := choice(j.named)
		c.Needs = j.Needs
		d.Joins = append(d.Joins, c)
	}
	for _, s := range tables.Sets {
		d.Sets = append(d.Sets, choice(s.named))
	}
	for _, l := range tables.Lights {
		d.Lights = append(d.Lights, choice(l))
	}
	return d, true
}
