package looks

// A sentence the rule knows nothing of, "more romantic" (add-written-gestures D0): the model chooses a scene among what the look has and the
// rules of the plan put right what it answered. The answer says it is a guess.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type guessAnswer struct {
	Set      string            `json:"set"`
	Light    string            `json:"light"`
	Does     string            `json:"does"`
	Pair     bool              `json:"pair"`
	Objects  []string          `json:"objects"`
	Acts     map[string]string `json:"acts"`
	Shot     string            `json:"shot"`
	Metaphor string            `json:"metaphor"`
	LeftOut  json.RawMessage   `json:"left_out"`
}

// guess is the scene the model proposes for the sentence. A proposal that leaves the place, the light and what the figure does as they were is
// not one: the model is then asked the one thing small models answer well, what the figure does, and failing that the light is changed. Only when
// the model says it cannot show what the sentence names, and changes nothing, is the scene left as it was.
func (a asking) guess(ctx context.Context, plan Plan, n int, say string, ask Asker) (Suggestion, error) {
	reply, err := askScene[guessAnswer](ctx, ask, guessSystem(plan.Look), guessQuestion(plan, n, say))
	if err != nil {
		return Suggestion{}, err
	}
	s := guessed(plan, n, reply)
	if felt(s, a.old) {
		return a.proposed(say, s, reply), nil
	}
	if sameScene(s, a.old) && slices.ContainsFunc(told(reply.LeftOut), func(x string) bool { return slices.ContainsFunc(readSentence(x).plain, aThing) }) {
		return Suggestion{Scene: a.old, LeftOut: a.leftOut(say, reply.LeftOut)}, nil
	}
	moved, err := a.moved(ctx, say, &s, ask)
	if err != nil {
		return Suggestion{}, err
	}
	if !moved && !relit(plan, a.old, &s) {
		return Suggestion{Scene: a.old, LeftOut: a.leftOut(say, nil)}, nil
	}
	return a.proposed(say, s, reply), nil
}

// moved asks what the figure of the scene does so that it feels as the sentence says, among what it can do there with nothing else.
func (a asking) moved(ctx context.Context, say string, s *PlanScene, ask Asker) (bool, error) {
	if !slices.Contains(s.Objects, Figure) {
		return false, nil
	}
	var can []string
	var names []string
	for _, g := range tables.Gestures {
		if g.Name != s.Does && g.Name != "hug" && len(g.Uses) == 0 && canDo(s.Set, g.Name) {
			can = append(can, g.Name+" ("+strings.ToLower(g.EN)+")")
			names = append(names, g.Name)
		}
	}
	system := "A person asked in their own words for a scene of a music video to be some way. A wooden mannequin is in it: choose what it does so that the " +
		"scene feels that way. Answer with one JSON object and nothing else: {\"does\": \"...\"}, one of these names: " + strings.Join(can, "; ") + "."
	reply, err := askScene[struct {
		Does string `json:"does"`
	}](ctx, ask, system, fmt.Sprintf("The person says: %q\nIn the scene now the mannequin does %q, which is not it.", say, s.Does))
	if err != nil {
		return false, err
	}
	does := strings.ToLower(strings.TrimSpace(reply.Does))
	if !slices.Contains(names, does) {
		return false, nil
	}
	s.Does, s.Join = does, "window"
	s.Metaphor = telling(*s)
	return true, nil
}

// proposed is a guess that changed the scene: what the model says it cannot show is kept to the person's words, and the sentence is not left out
// whole, something was done.
func (a asking) proposed(say string, s PlanScene, reply guessAnswer) Suggestion {
	a.nothing = false
	return Suggestion{Scene: s, LeftOut: a.leftOut(say, reply.LeftOut), Guessed: true}
}

// felt says whether a proposal changes the place, the light or what the figure does.
func felt(s, old PlanScene) bool {
	return s.Set != old.Set || s.Light != old.Light || s.Does != old.Does
}

// relit gives the scene another light in which its words are still read; rain is that it rains, and nobody asked for that.
func relit(plan Plan, old PlanScene, s *PlanScene) bool {
	for _, light := range []string{"dawn", "night", "day"} {
		if light == old.Light {
			continue
		}
		next := *s
		next.Light = light
		keepLegible(plan, old, &next)
		if next.Light == light {
			if *s = next; s.Metaphor == old.Metaphor || s.Metaphor == "" {
				s.Metaphor = telling(*s)
			}
			return true
		}
	}
	return false
}

// sameScene says whether two scenes look the same.
func sameScene(x, y PlanScene) bool {
	return x.Set == y.Set && x.Light == y.Light && x.Does == y.Does && x.Pair == y.Pair && x.Shot == y.Shot && maps.Equal(x.Acts, y.Acts) &&
		slices.Equal(slices.Sorted(slices.Values(x.Objects)), slices.Sorted(slices.Values(y.Objects)))
}

func guessSystem(look string) string {
	what := madeOf(look)
	var sets, acts, common, does []string
	for _, s := range tables.Sets {
		sets = append(sets, "  "+s.Name+": "+strings.Join(s.Admits, ", "))
	}
	for _, a := range tables.Acts {
		if a.All {
			common = append(common, a.Name)
		}
	}
	for _, p := range tables.Pieces {
		if len(p.Acts) > 0 && resolve(look, p.Name) == p.Name {
			acts = append(acts, p.Name+": "+strings.Join(p.Acts, ", "))
		}
	}
	for _, g := range tables.Gestures {
		note := g.Name + " (" + strings.ToLower(g.EN)
		if len(g.In) > 0 {
			note += ", only in " + strings.Join(g.In, " or ")
		}
		does = append(does, note+")")
	}
	return "A person asked in their own words for one scene of a music video drawn as " + what + ` to be some way. You do not draw it: you choose among what there is what makes the scene feel that way. Change the light, the place, what the mannequin does and the things as much as it takes. Answer with one JSON object and nothing else:
{"set": "...", "light": "...", "does": "...", "pair": false, "objects": ["figure", "..."], "acts": {}, "shot": "...", "metaphor": "one short sentence in English of what is seen", "left_out": []}

Rules:
- "set": where it happens. What each admits:
` + strings.Join(sets, "\n") + `
- "light": ` + strings.Join(Lights, ", ") + `. rain is that it rains.
- "does": what the mannequin ("figure", the protagonist) does, one of: ` + strings.Join(does, "; ") + `.
- "objects": 1 to 4 names from the sets above, written exactly; "figure" first when the mannequin is in the scene. Only what the set admits.
- "acts": what a thing does, as {"<thing>": "<movement>"}, at most 2. Every thing but the figure can: ` + strings.Join(common, ", ") + `. Some can besides: ` + strings.Join(acts, "; ") + `.
- "pair": true for two mannequins.
- "shot": one of ` + strings.Join(Shots, ", ") + `.
- "left_out": a thing, an animal, a person or a place the sentence names that nothing above can show, copied from the sentence; [] otherwise. A feeling or a way of being is never left out: you show it with what there is.`
}

func guessQuestion(plan Plan, n int, say string) string {
	var b strings.Builder
	told := func(label string, i int) {
		if i < 0 || i >= len(plan.Scenes) {
			return
		}
		s := plan.Scenes[i]
		raw, _ := json.Marshal(map[string]any{"set": s.Set, "light": s.Light, "does": s.Does, "pair": s.Pair, "objects": s.Objects, "acts": s.Acts, "shot": s.Shot})
		line := s.ReadText()
		if line == "" {
			line = "(nothing is read)"
		}
		fmt.Fprintf(&b, "%s (scene %d, %s), line %q: %s\n", label, i+1, s.Section, line, raw)
	}
	told("Before it", n-1)
	told("The scene to change", n)
	told("After it", n+1)
	fmt.Fprintf(&b, "\nThe person says: %q\n", say)
	return b.String()
}

// guessed is the scene there was with what a model proposed, put right. The large word stays: the sentence did not name one.
func guessed(plan Plan, n int, reply guessAnswer) PlanScene {
	look, old := plan.Look, plan.Scenes[n]
	s := old
	if slices.Contains(Sets, reply.Set) {
		s.Set = reply.Set
	}
	if slices.Contains(Lights, reply.Light) {
		s.Light = reply.Light
	}
	does := gestureOf(strings.ToLower(strings.TrimSpace(reply.Does))).Name
	// the protagonist does not leave because of a wish that does not speak of it
	present := slices.Contains(old.Objects, Figure) || does != ""
	var things []string
	for _, o := range reply.Objects {
		p := resolve(look, strings.ToLower(strings.TrimSpace(o)))
		switch {
		case p == Figure:
			present = true
		case p != "" && !slices.Contains(things, p):
			things = append(things, p)
		}
	}
	most := mostBrought
	if present {
		most--
	}
	var objects []string
	for _, p := range things {
		if slices.Contains(setOf(s.Set).Admits, p) && len(objects) < most {
			objects = append(objects, p)
		}
	}
	// when it brought nothing this place admits, the things there were stay
	if len(objects) == 0 {
		objects = slices.DeleteFunc(slices.Clone(old.Objects), func(p string) bool { return p == Figure })
	}
	if !present {
		does = ""
	} else {
		if does == "" {
			does = old.Does
		}
		if does == "" || !canDo(s.Set, does) {
			var before, after string
			if n > 0 {
				before = plan.Scenes[n-1].Does
			}
			if n+1 < len(plan.Scenes) {
				after = plan.Scenes[n+1].Does
			}
			probe := s
			probe.Does = instead[does]
			does = pickDoes(probe, plainWords(s.Text()), around{before: before, after: after}, hasRhythm(s, 0), n)
		}
		objects = append([]string{Figure}, objects...)
	}
	if len(objects) == 0 {
		objects, does = slices.Clone(old.Objects), old.Does
	}
	s.Objects, s.Does = objects, does
	s.Pair = reply.Pair && slices.Contains(objects, Figure)

	s.Acts = nil
	named := map[string]string{}
	for p, act := range reply.Acts {
		named[resolve(look, strings.ToLower(strings.TrimSpace(p)))] = strings.ToLower(strings.TrimSpace(act))
	}
	for _, moved := range []map[string]string{named, old.Acts} {
		for _, p := range slices.Sorted(maps.Keys(moved)) {
			if p != Figure && slices.Contains(objects, p) && slices.Contains(ActsOf(p), moved[p]) && len(s.Acts) < mostActs && s.Acts[p] == "" {
				if s.Acts == nil {
					s.Acts = map[string]string{}
				}
				s.Acts[p] = moved[p]
			}
		}
	}

	// the shot is not that of a neighbour, and every scene here joins through a window
	taken := n > 0 && plan.Scenes[n-1].Shot == reply.Shot || n+1 < len(plan.Scenes) && plan.Scenes[n+1].Shot == reply.Shot
	if slices.Contains(Shots, reply.Shot) && !taken {
		s.Shot = reply.Shot
	}
	s.Join = "window"

	if !sameScene(s, old) {
		if s.Metaphor = strings.TrimSpace(reply.Metaphor); s.Metaphor == "" || len(unbrought(look, s)) > 0 {
			s.Metaphor = telling(s)
		}
	}
	keepLegible(plan, old, &s)
	return s
}
