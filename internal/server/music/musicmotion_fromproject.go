package music

// musicmotion_fromproject.go: the clips of a videoclip project become the video track of a music-motion piece of the same song (spec music-videoclip, "The
// clips can fill a music-motion piece"): one item per shot with the shot's start and end, so the typography of the piece is drawn over them.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/server/api"
)

// videoclipClipName is the name a shot's clip has in the sources of the piece: the project and the scene, so another project's clips never collide.
func videoclipClipName(project, scene string) string { return project + "-" + scene + ".mp4" }

// POST /api/music-motion/pieces/{id}/video/from-project   {"project": "<videoclip project>", "replace"?: bool}
//
// The project is one made by `POST .../chop/project` of the same song, with its clips rendered. Each clip of its generated pieces is copied into the piece
// (named <project>-<scene>.mp4) and the video track gets one item per clip, at the clip's place in the song; an item of the same id is replaced, so the call
// can be repeated after the project is rendered again, and `replace` clears the other items first. Answers the saved script as `PUT .../script` does. `422`
// names the clips that are not made yet, or a project that was not made from this cut of the song.
func (h *Handler) handleVideoFromProject(w http.ResponseWriter, r *http.Request) {
	info, ok := h.pieceFromPath(w, r)
	if !ok || h.refuseIfRendering(w, info) {
		return
	}
	var req struct {
		Project string `json:"project"`
		Replace bool   `json:"replace"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if !api.ProjectIDPattern.MatchString(req.Project) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid project id %q", req.Project))
		return
	}
	cfg, err := h.ws.ProjectConfig(req.Project)
	if err != nil || cfg == nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("project %q not found", req.Project))
		return
	}
	chopDir, ok := h.ws.ConfinedArtifactPath(info.Project, chopFolder(info.TrackID, info.Variant))
	if !ok {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid folder")
		return
	}
	manifest, err := chop.ReadManifest(chopDir)
	if err != nil {
		api.Refuse(w, "the song of this piece has not been chopped: chop it and make the videoclip project from that cut")
		return
	}
	shots, err := clipproject.Shots(*cfg, manifest)
	if err != nil {
		api.Refuse(w, "%v", err)
		return
	}
	if len(shots) == 0 {
		api.Refuse(w, "project %q makes no clips: only the generated pieces of a videoclip project are clips", req.Project)
		return
	}
	// every clip must be made before anything is copied
	srcs := make([]string, len(shots))
	var missing []string
	for i, s := range shots {
		path, ok := h.ws.ConfinedArtifactPath(req.Project, "cache/scene_"+s.Scene+".mp4")
		if fi, err := os.Stat(path); !ok || err != nil || !fi.Mode().IsRegular() {
			missing = append(missing, s.Scene)
			continue
		}
		srcs[i] = path
	}
	if len(missing) > 0 {
		api.Refuse(w, "the clips of %s are not made yet: render project %q first", strings.Join(missing, ", "), req.Project)
		return
	}
	adult := false
	if a, _ := h.ws.ProjectAdult(req.Project); a != nil && *a {
		adult = true
	}
	if adult && !h.host.ShowsAdult() {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeContentNotAllowed, "this server does not keep content for adults")
		return
	}
	script, ok := musicmotion.LoadScriptAt(h.place(info.ID))
	if !ok {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, "the piece has lost its script")
		return
	}
	script, err = script.WithTrack()
	if err != nil {
		api.Refuse(w, "%v", err)
		return
	}
	dir := h.pieceSources(info.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	items := clipproject.TrackItems(shots, func(scene string) string { return videoclipClipName(req.Project, scene) })
	sources := h.readBackgroundSources(info.ID)
	for i, it := range items {
		if !musicmotion.ValidClipName(it.Clip) {
			badClipName(w, it.Clip)
			return
		}
		if err := copyAtomically(srcs[i], filepath.Join(dir, it.Clip)); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot keep the clip of %s: %v", shots[i].Scene, err))
			return
		}
		sources[it.Clip] = "project:" + req.Project + "/" + shots[i].Scene
	}
	if err := h.writeBackgroundSources(info.ID, sources); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	if adult {
		if err := h.markAdult(info); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
	}
	var video []musicmotion.VideoItem
	if !req.Replace {
		for _, it := range script.Video {
			if !slices.ContainsFunc(items, func(n musicmotion.VideoItem) bool { return n.ID == it.ID }) {
				video = append(video, it)
			}
		}
	}
	video = append(video, items...)
	slices.SortStableFunc(video, func(a, b musicmotion.VideoItem) int {
		switch {
		case a.Start < b.Start:
			return -1
		case a.Start > b.Start:
			return 1
		}
		return 0
	})
	script.Video = video
	h.saveScript(w, info, script)
}

// copyAtomically copies a file next to its destination and renames it into place, so a reader never sees half a clip.
func copyAtomically(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, cerr := io.Copy(tmp, in)
	if clerr := tmp.Close(); cerr == nil {
		cerr = clerr
	}
	if cerr != nil {
		return cerr
	}
	return os.Rename(tmp.Name(), dst)
}
