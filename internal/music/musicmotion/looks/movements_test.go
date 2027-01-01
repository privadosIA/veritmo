package looks

import (
	"strings"
	"testing"
)

func TestMovementsThatAreThere(t *testing.T) {
	for _, c := range []struct{ say, there, things string }{
		{"que salude", "wave", ""},
		{"se sienta en la silla", "sit-down", "silla"},
		{"toca la guitarra", "guitar-standing", "guitarra"},
		{"toca una guitarra imaginaria", "guitar-standing", "guitarra"},
		{"juega con una puerta", "open-door", "puerta"},
		{"anda cojeando", "walk", ""},
		{"se encoge de hombros", "", ""},
		{"que no baile", "", ""},
		{"he waves and dances", "wave dance-1", ""},
	} {
		there, things := Movements(c.say)
		var names []string
		for _, m := range there {
			names = append(names, m.Name)
		}
		if strings.Join(names, " ") != c.there || strings.Join(things, " ") != c.things {
			t.Errorf("%q: there %v, things %v", c.say, names, things)
		}
	}
}

func TestThingsOfAModel(t *testing.T) {
	for _, c := range []struct {
		say   string
		named []string
		keep  string
	}{
		{"arrastra los pies", []string{"pies"}, ""},
		{"camina hacia atrás asustado", []string{"asustado"}, ""},
		{"lucha contra el viento", []string{"viento", "el suelo"}, ""},
		{"toca una guitarra imaginaria", []string{"guitarra imaginaria"}, "guitarra imaginaria"},
		{"barre con una escoba", []string{"una escoba", "a broom"}, "una escoba"},
		{"anda cojeando", []string{"the right leg", "bastón"}, ""},
	} {
		if got := strings.Join(ThingsOf(c.say, c.named), ","); got != c.keep {
			t.Errorf("%q %v: %q", c.say, c.named, got)
		}
	}
}

func TestAMovementNamedByItsTitle(t *testing.T) {
	if !SaysTitle("que haga Mi Baile raro", "mi baile raro") || SaysTitle("que baile", "mi baile raro") || SaysTitle("x", "") {
		t.Error("the title is not found as said")
	}
	s := Suggestion{Scene: PlanScene{Objects: []string{"note", Figure, "clock"}, Does: "dance-1", Acts: map[string]string{"clock": "stops"}}, LeftOut: []string{"mi baile raro", "un dragón"}, Guessed: true}
	got := s.WithMovement("mine:0123456789ab", "mi baile raro")
	if got.Scene.Objects[0] != Figure || got.Scene.Does != "mine:0123456789ab" || got.Guessed || strings.Join(got.LeftOut, ",") != "un dragón" {
		t.Errorf("%+v %v", got.Scene, got.LeftOut)
	}
}
