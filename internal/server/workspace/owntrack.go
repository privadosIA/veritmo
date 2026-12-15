package workspace

// owntrack.go adds a track to the definition of a music project (the song the person brought: see config.Track.OwnSong).

import (
	"fmt"
	"net/http"

	"gopkg.in/yaml.v3"

	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
)

// AddTrack appends a track to the tracks of the definition of a music project, keeping what the text had (comments, order), after checking the whole
// definition as a run would. It answers the definition it replaced, so that a caller whose next step fails can put it back, or a *LaunchError (409
// for an id in use, 422 for what the definition would not accept) and changes nothing.
func (h *Handler) AddTrack(id string, t config.Track) (previous []byte, lerr *LaunchError) {
	old, err := h.ProjectDefinition(id)
	if err != nil {
		return nil, internalError(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(old, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, &LaunchError{Status: http.StatusConflict, Code: api.CodeConflict, Msg: "the definition of the project is not valid, so a track cannot be added to it"}
	}
	root := doc.Content[0]
	var tracks *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "tracks" {
			tracks = root.Content[i+1]
		}
	}
	if tracks == nil || tracks.Kind != yaml.SequenceNode {
		return nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: "the project has no tracks: it is not a music project"}
	}
	for _, item := range tracks.Content {
		for i := 0; i+1 < len(item.Content); i += 2 {
			if item.Content[i].Value == "id" && item.Content[i+1].Value == t.ID {
				return nil, &LaunchError{Status: http.StatusConflict, Code: api.CodeConflict, Msg: fmt.Sprintf("the project already has a track %q", t.ID)}
			}
		}
	}
	var node yaml.Node
	if err := node.Encode(t); err != nil {
		return nil, internalError(err)
	}
	tracks.Content = append(tracks.Content, &node)
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, internalError(err)
	}
	cfg, err := config.LoadBytes(out)
	if err != nil {
		return nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
	}
	if err := h.validateInDir(cfg, h.ProjectDir(id)); err != nil {
		return nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
	}
	if err := h.SaveProjectDefinition(id, out, "own song"); err != nil {
		return nil, internalError(err)
	}
	return old, nil
}
