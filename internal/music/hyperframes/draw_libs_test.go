package hyperframes

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// A block that needs a library that is not installed is not drawn without it: the failure names the library and no thumbnail is kept.
func TestABlockWithoutItsLibraryIsNotDrawn(t *testing.T) {
	const lib = "https://cdn.jsdelivr.net/npm/d3@7.9.0/dist/d3.min.js"
	d, name := chromeDrawer(t, movingBlock+`<script src="`+lib+`"></script>`)
	d.LibsDir = t.TempDir()
	_, err := d.Thumbnail(context.Background(), name)
	if !errors.Is(err, ErrLibs) || !strings.Contains(err.Error(), lib) {
		t.Errorf("the thumbnail: %v", err)
	}
	if _, ok := d.Store.Thumb(name); ok {
		t.Error("a thumbnail drawn without the library was kept")
	}
}
