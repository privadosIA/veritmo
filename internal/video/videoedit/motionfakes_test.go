package videoedit

import (
	"context"
)

// fakeGate stands in for the judge of the age.
type fakeGate struct {
	cut      string
	err      error
	notReady error
	// asked counts the checks; frames is how many frames of the video the last one was given.
	asked, frames int
}

func (g *fakeGate) Ready(context.Context) error { return g.notReady }

func (g *fakeGate) Check(_ context.Context, _ []byte, frames [][]byte) (string, error) {
	g.asked++
	g.frames = len(frames)
	return g.cut, g.err
}

// cardsOf are cards of the given total memory, all of it free, numbered from 1.
func cardsOf(totals ...int) func() ([]Card, error) {
	var cards []Card
	for i, mb := range totals {
		cards = append(cards, Card{Index: string(rune('1' + i)), Name: "a card", TotalMB: mb, FreeMB: mb - 300})
	}
	return func() ([]Card, error) { return cards, nil }
}

// motionCatalog is a catalog whose judge says yes and whose only card takes the small model.
func motionCatalog() *Catalog {
	c := NewCatalog()
	c.Age, c.Cards, c.Settle = &fakeGate{}, cardsOf(8192), 0
	c.LookPath = func(name string) (string, error) { return "/bin/" + name, nil }
	return c
}
