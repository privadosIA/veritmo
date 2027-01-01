package server

// core_catalog.go: the model catalog the server embeds (catalog.json and what the build adds to it;
// see core_catalog_private.go). The families read it through modelcat.Entry and their Host.

import (
	_ "embed"
	"encoding/json"
	"strings"

	"veritmo/internal/project/recipe"
	"veritmo/internal/server/modelcat"
)

//go:embed catalog.json
var catalogJSON []byte

// The entries of the catalog are described in package modelcat; the server uses them by these names.
type (
	catalogEntry = modelcat.Entry
)

var catalog = func() []catalogEntry {
	var c []catalogEntry
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		panic("server: invalid embedded catalog.json: " + err.Error())
	}
	if len(privateCatalogJSON) > 0 {
		var extra []catalogEntry
		if err := json.Unmarshal(privateCatalogJSON, &extra); err != nil {
			panic("server: invalid embedded catalog_private.json: " + err.Error())
		}
		c = append(c, extra...)
	}
	for i := range c {
		c[i].FillLicence()
	}
	modelcat.ResolveBases(c)
	return c
}()

// Catalog is the model catalog this program embeds, for what runs without a server (the command line).
func Catalog() []modelcat.Entry { return append([]modelcat.Entry(nil), catalog...) }

// The recipe a file carries names its models by file name; the catalog is what knows their SHA-256 and the licence that needs an acceptance (see
// internal/project/recipe). It is set here so that the command line and the server both write it.
func init() {
	type info struct{ sha, licence string }
	byFile := map[string]info{}
	for _, e := range catalog {
		for _, f := range e.Files {
			name := f.Name
			if i := strings.LastIndexByte(name, '/'); i >= 0 {
				name = name[i+1:]
			}
			byFile[name] = info{sha: f.SHA256, licence: e.LicenceID}
		}
	}
	recipe.ModelInfo = func(file string) (string, string) {
		i := byFile[file]
		return i.sha, i.licence
	}
}
