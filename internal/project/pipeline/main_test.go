package pipeline

import (
	"os"
	"testing"

	"veritmo/internal/platform/agegate/gatetest"
)

// The tests of this package follow the exact sequence of programs a run calls: the recipe a run writes in its files (recipe.go) would add its own calls to
// every one. They run with it off; recipe_test.go turns it on for the tests of the recipe.
func TestMain(m *testing.M) {
	stampRecipes = false
	defer gatetest.Install()() // the runs here use fake programs and files; age_test.go is about the check
	os.Exit(m.Run())
}
