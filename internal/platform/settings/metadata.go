package settings

import (
	"strings"

	"veritmo/internal/platform/edition"
)

// metadata.go: how much of its recipe every picture and clip this server makes carries (see internal/project/recipe, change embed-generation-recipe).

// The levels, from the most to the least written. They are the ones of the recipe package, repeated here because settings is below it.
const (
	MetadataFull    = "full"    // parameters, dataset entry and recipe
	MetadataDataset = "dataset" // parameters and dataset entry
	MetadataBasic   = "basic"   // parameters only
	MetadataNone    = "none"    // nothing
)

// ValidMetadata reports whether s is a level.
func ValidMetadata(s string) bool {
	switch s {
	case MetadataFull, MetadataDataset, MetadataBasic, MetadataNone:
		return true
	}
	return false
}

// MetadataLevel is the level of this server: the saved one, else full (as ComfyUI does: a file carries what it was made from).
func MetadataLevel() string {
	if l := Load().Metadata; ValidMetadata(l) {
		return l
	}
	return MetadataFull
}

// MetadataLevelSource says where MetadataLevel gets the level from: FromSetting when one is saved, FromDefault otherwise.
func MetadataLevelSource() string {
	if ValidMetadata(Load().Metadata) {
		return FromSetting
	}
	return FromDefault
}

// SetMetadataLevel saves the level (already validated with ValidMetadata); an empty one removes the setting.
func SetMetadataLevel(level string) error {
	mu.Lock()
	defer mu.Unlock()
	f, rerr := ReadFile() // a source that cannot be read is not "no settings": saving would erase them
	if rerr != nil {
		return rerr
	}
	f.Metadata = level
	return Save(f)
}

// DefaultImportHosts are the hosts a model file opened for its recipe may come from, besides the ones the person adds (huggingface.co also serves its files from
// its own content hosts, which the download follows). Civitai is one only in an edition that downloads from it: the list says what really works.
var DefaultImportHosts = defaultImportHosts()

func defaultImportHosts() []string {
	if edition.CivitaiEnabled() {
		return []string{"huggingface.co", "hf.co", "civitai.com", "github.com"}
	}
	return []string{"huggingface.co", "hf.co", "github.com"}
}

// UsableImportHost says whether this edition ever downloads from a host: without Civitai, not from its hosts even when the person added one.
func UsableImportHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return edition.CivitaiEnabled() || (host != "civitai.com" && !strings.HasSuffix(host, ".civitai.com"))
}

// SavedImportHosts are the hosts the person added (what `import_hosts` of the settings holds), without the built-in ones.
func SavedImportHosts() []string {
	out := []string{}
	for _, h := range Load().ImportHosts {
		if UsableImportHost(h) {
			out = append(out, h)
		}
	}
	return out
}

// ImportHosts is the list of hosts an address in a recipe or a ComfyUI workflow is accepted from: the built-in ones and the saved ones.
func ImportHosts() []string {
	return append(append([]string(nil), DefaultImportHosts...), SavedImportHosts()...)
}
