package describe

import "testing"

func TestCalmTakesOutTheWordsOfStrongLight(t *testing.T) {
	got := calm("A woman in a bright yellow dress on a brightly-lit street, vivid colours, Brighton pier behind.")
	if want := "A woman in a yellow dress on a lit street, colours, Brighton pier behind."; got != want {
		t.Errorf("%q", got)
	}
}
