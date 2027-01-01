package server

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Every route that can be given a picture or a video says here what the age check has to do with it (openspec change check-age-of-uploads, D7). A new
// one fails this test until somebody answers:
//
//   - gated: what it makes reaches an engine that creates or changes a person, and that engine asks for the proof (internal/architecture lists them);
//   - kept:  it only stores the file; an engine that reads it later asks then;
//   - reads: it only reads the file (to describe it, to measure it, to take a movement from it), or uses it as it is: nobody is made or changed.
var ageRoutes = map[string]string{
	"POST /api/generations":                 "gated: the pipeline checks the start, end and reference pictures and videos before animating",
	"POST /api/image-edits":                 "gated: the pipeline checks the picture before it is redrawn",
	"POST /api/video-edits":                 "gated: motion-control and extend check what is sent; scale, interpolate, reframe, remove-background and depth make nobody",
	"POST /api/models3d/generations":        "gated: the picture is checked before the 3D model is made",
	"PUT /api/projects/{id}/sources/{name}": "kept",
	"PUT /api/projects/{id}/songs/{track}/{variant}/chop/cast/{name}/reference": "kept: the videoclip redraws it through the pipeline",
	"PUT /api/projects/{id}/story/cast/{name}/reference":                        "kept: the story redraws it through the pipeline",
	"POST /api/import/drop":                                "kept",
	"POST /api/import/confirm":                             "kept: what an import brings is checked when it is generated",
	"POST /api/import/package/confirm":                     "kept: what an import brings is checked when it is generated",
	"POST /api/import/package/preview":                     "reads",
	"POST /api/import/preview":                             "reads: a dataset naming pictures",
	"POST /api/import/file":                                "reads: how a file was made",
	"POST /api/import/shot-prompt":                         "reads: the words of a prompt; the pictures are checked when generated",
	"PUT /api/music-motion/pieces/{id}/script":             "reads: a piece shows the file as it is",
	"POST /api/music-motion/pieces/{id}/preview":           "reads: a piece shows the file as it is",
	"PUT /api/music-motion/pieces/{id}/backgrounds/{name}": "reads: a piece shows the file as it is",
	"PUT /api/music-motion/pieces/{id}/models/{name}":      "reads: a 3D model",
	"POST /api/models3d/packs/import":                      "reads: 3D models",
	"POST /api/music-motion/part-drafts":                   "reads: as before this change",
	"POST /api/music-motion/references":                    "reads: a reference of style",
	"POST /api/music/kits/{kit}/sounds":                    "reads: sounds",
	"PUT /api/voices/chatbox/{id}":                         "reads: a voice",
	"POST /api/transcribe":                                 "reads: speech",
	"POST /api/assist/listen":                              "reads: speech",
	"POST /api/assist":                                     "reads: words about a picture",
	"POST /api/describe":                                   "reads: the describe check is its own",
	"POST /api/assist/request":                             "reads: the describe check is its own",
	"POST /api/assist/dataset":                             "reads: the describe check is its own",
	"POST /api/assist/shot-prompt/from-video":              "reads: the describe check is its own",
	"POST /api/motions":                                    "reads: a movement is taken from the video",
}

// takesMedia says whether an operation can be given a picture or a video: a body that is not JSON (a file, a form), or a field that is a file or is named
// like one.
func takesMedia(doc map[string]any, op map[string]any) bool {
	resolve := func(v any) map[string]any {
		for {
			m, _ := v.(map[string]any)
			ref, ok := m["$ref"].(string)
			if !ok {
				return m
			}
			var node any = doc
			for _, k := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
				node = node.(map[string]any)[k]
			}
			v = node
		}
	}
	media := []string{"image", "images", "picture", "pictures", "photo", "video", "subject_image", "end_image", "reference_images"}
	var fields func(v any, depth int) bool
	fields = func(v any, depth int) bool {
		s := resolve(v)
		for _, k := range []string{"allOf", "oneOf", "anyOf"} {
			list, _ := s[k].([]any)
			for _, x := range list {
				if fields(x, depth) {
					return true
				}
			}
		}
		props, _ := s["properties"].(map[string]any)
		for name, p := range props {
			sub := resolve(p)
			items := resolve(sub["items"])
			if sub["format"] == "binary" || items["format"] == "binary" || slices.Contains(media, name) || depth < 2 && fields(p, depth+1) {
				return true
			}
		}
		return s["items"] != nil && depth < 2 && fields(s["items"], depth+1)
	}
	content, _ := resolve(op["requestBody"])["content"].(map[string]any)
	for kind, c := range content {
		if kind != "application/json" { // a file as it is, or a form with one
			return true
		}
		if m, _ := c.(map[string]any); fields(m["schema"], 0) {
			return true
		}
	}
	return false
}

func TestEveryRouteThatTakesAPictureSaysWhatTheAgeCheckDoesWithIt(t *testing.T) {
	var doc map[string]any
	if err := yaml.Unmarshal(openapiYAML, &doc); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for path, item := range doc["paths"].(map[string]any) {
		for method, v := range item.(map[string]any) {
			op, ok := v.(map[string]any)
			if method != "post" && method != "put" && method != "patch" || !ok || !takesMedia(doc, op) {
				continue
			}
			found[strings.ToUpper(method)+" "+path] = true
		}
	}
	var missing []string
	for route := range found {
		why := ageRoutes[route]
		kind, _, _ := strings.Cut(why, ":")
		if kind != "gated" && kind != "kept" && kind != "reads" {
			missing = append(missing, route)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("these routes can be given a picture or a video and do not say what the age check does with it (ageRoutes):\n%s", strings.Join(missing, "\n"))
	}
	for route := range ageRoutes {
		if !found[route] {
			t.Errorf("%s is in ageRoutes and is not a route that takes a picture or a video any more", route)
		}
	}
}
