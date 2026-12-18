package workspace

// takes.go marks the best take of a track in the definition of a music project, and makes it the only one (the mixes that played another take are
// moved to it). The text of the definition is edited in place, so what it had (comments, order) stays.

import (
	"fmt"
	"net/http"
	"strconv"

	"gopkg.in/yaml.v3"

	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
)

// MixTouched is a mix whose clips the keeping of a take moved: its id and how many clips changed.
type MixTouched struct {
	ID    string `json:"id"`
	Clips int    `json:"clips"`
}

// mappingGet is the value of a key of a YAML mapping, nil when it has none.
func mappingGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// mappingSet gives a key of a YAML mapping a value, adding the key when the mapping has none.
func mappingSet(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}

func intNode(v int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(v)}
}

// SetBestTake makes the variant (1-based) the best take of the track. With keep it also makes the track keep only that take, and every mix clip that
// names another variant of the track is moved to it (a clip that names none already follows the best take); the mixes touched are answered. The
// text must still load, and nothing changes when it would not. It answers the definition it replaced, so that a
// caller whose next step fails can put it back.
func (h *Handler) SetBestTake(id, trackID string, variant int, keep bool) (previous []byte, touched []MixTouched, lerr *LaunchError) {
	old, err := h.ProjectDefinition(id)
	if err != nil {
		return nil, nil, internalError(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(old, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, &LaunchError{Status: http.StatusConflict, Code: api.CodeConflict, Msg: "the definition of the project is not valid, so a take cannot be chosen in it"}
	}
	root := doc.Content[0]
	tracks := mappingGet(root, "tracks")
	if tracks == nil || tracks.Kind != yaml.SequenceNode {
		return nil, nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: "the project has no tracks: it is not a music project"}
	}
	var track *yaml.Node
	for _, item := range tracks.Content {
		if v := mappingGet(item, "id"); v != nil && v.Value == trackID {
			track = item
		}
	}
	if track == nil {
		return nil, nil, &LaunchError{Status: http.StatusNotFound, Code: api.CodeNotFound, Msg: fmt.Sprintf("the project has no track %q", trackID)}
	}
	mappingSet(track, "best", intNode(variant))
	if keep {
		mappingSet(track, "keep", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
		if mixes := mappingGet(root, "mixes"); mixes != nil && mixes.Kind == yaml.SequenceNode {
			for _, mix := range mixes.Content {
				moved := 0
				if clips := mappingGet(mix, "clips"); clips != nil && clips.Kind == yaml.SequenceNode {
					for _, clip := range clips.Content {
						tr, v := mappingGet(clip, "track"), mappingGet(clip, "variant")
						if tr == nil || tr.Value != trackID || v == nil || v.Value == strconv.Itoa(variant) {
							continue
						}
						mappingSet(clip, "variant", intNode(variant))
						moved++
					}
				}
				if moved > 0 {
					mixID := ""
					if v := mappingGet(mix, "id"); v != nil {
						mixID = v.Value
					}
					touched = append(touched, MixTouched{ID: mixID, Clips: moved})
				}
			}
		}
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, nil, internalError(err)
	}
	// The text must still load, but it is not checked against the files of the folder as a run would: choosing a take is a matter of the songs that
	// exist, and must work on a machine that has no music models installed. The routes check that the variant is one of the track's.
	if _, err := config.LoadBytes(out); err != nil {
		return nil, nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
	}
	reason := "best take"
	if keep {
		reason = "keep one take"
	}
	if err := h.SaveProjectDefinition(id, out, reason); err != nil {
		return nil, nil, internalError(err)
	}
	return old, touched, nil
}
