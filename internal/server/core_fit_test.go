package server

import (
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/music/diffrhythm2"
	"veritmo/internal/music/heartmula"
	"veritmo/internal/platform/musicsvc"
)

// 4b: on a machine with Docker and the image of a music generator but set to run it as the .NET service (which is not installed), GET /api/environment said
// the engine was not available (no_service) and GET /api/assets/catalog said its model was ready: "some way of running it has its program" was enough. The
// program is the one of the way the engine runs: what the environment says is what the catalog says.
func TestTheProgramOfAServiceIsTheOneOfTheWayItRuns(t *testing.T) {
	docker := musicsvc.BackendInfo{Available: true}
	cases := []struct {
		name string
		a    musicsvc.Availability
		want bool
	}{
		{"docker and its image are there but it is set to the .NET service that is not",
			musicsvc.Availability{Mode: musicsvc.ModeLocal, Reason: musicsvc.ReasonNoService,
				Backends: map[string]musicsvc.BackendInfo{"docker": docker, "dotnet": {Missing: []string{musicsvc.MissingService}, Reason: musicsvc.ReasonNoService}}}, true},
		{"the .NET service is not there and dotnet either", musicsvc.Availability{Mode: musicsvc.ModeLocal, Reason: musicsvc.ReasonNoService}, true},
		{"it runs in docker and docker does not answer", musicsvc.Availability{Mode: musicsvc.ModeLocal, Reason: musicsvc.ReasonNoDocker}, true},
		{"it runs in docker and the image is not built", musicsvc.Availability{Mode: musicsvc.ModeLocal, Reason: musicsvc.ReasonNoImage}, true},
		{"everything is installed", musicsvc.Availability{Available: true, Mode: musicsvc.ModeLocal}, false},
		{"installed but stopped: the program is there", musicsvc.Availability{Mode: musicsvc.ModeLocal, Reason: musicsvc.ReasonNotRunning}, false},
		{"the program is there and the weights are not: that is the entry's own business", musicsvc.Availability{Mode: musicsvc.ModeLocal, Reason: musicsvc.ReasonNoWeights}, false},
		{"it is on another machine", musicsvc.Availability{Mode: musicsvc.ModeExternal, Reason: musicsvc.ReasonUnreachable}, false},
	}
	for _, c := range cases {
		if got := programMissing(c.a); got != c.want {
			t.Errorf("%s: programMissing = %v, want %v", c.name, got, c.want)
		}
	}
}

// The feature that the messages of HeartMuLa and DiffRhythm2 name exists on the installer page, under the title they quote.
func TestTheInstallerFeatureOfTheMusicServicesExists(t *testing.T) {
	tb, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range []musicsvc.Spec{heartmula.Spec(), diffrhythm2.Spec()} {
		var found *capability.Row
		for i := range tb {
			if tb[i].ID == sp.SetupFeature {
				found = &tb[i]
			}
		}
		if found == nil {
			t.Errorf("%s: %q is not a feature of the installer page", sp.Name, sp.SetupFeature)
			continue
		}
		if found.Title.EN != sp.SetupTitle {
			t.Errorf("%s: the message quotes %q, the page calls it %q", sp.Name, sp.SetupTitle, found.Title.EN)
		}
	}
}
