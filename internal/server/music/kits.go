package music

// kits.go: the kits of one-shots of the song patterns (openspec change add-song-patterns). A kit is a named set of short sounds kept in the assets folder
// (music-kits/<kit>/); any song can use any kit. Here: the kits, their sounds and the upload of a sound. The sounds made by a model and the kit cut from a
// song come with the routes of the next task.

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/music/kit"
	"veritmo/internal/server/api"
)

// maxKitUpload is the most a file of a sound can weigh: five seconds of any common format are far under it.
const maxKitUpload = 8 << 20

// kitStore is the folder of the kits.
func (h *Handler) kitStore() *kit.Store {
	h.kitsOnce.Do(func() { h.kits = &kit.Store{Dir: filepath.Join(h.host.AssetsRoot(), "music-kits")} })
	return h.kits
}

// kitError writes the answer a store error deserves.
func kitError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, kit.ErrNotFound):
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, err.Error())
	case errors.Is(err, kit.ErrExists):
		api.WriteError(w, http.StatusConflict, api.CodeConflict, err.Error())
	case errors.Is(err, kit.ErrName), errors.Is(err, kit.ErrFull):
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
	default:
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
	}
}

// KitList is the answer of GET /api/music/kits.
type KitList struct {
	Kits []kit.Kit `json:"kits"`
}

// GET /api/music/kits
func (h *Handler) handleKitsList(w http.ResponseWriter, r *http.Request) {
	kits, err := h.kitStore().List()
	if err != nil {
		kitError(w, err)
		return
	}
	for i := range kits {
		kits[i].Sounds = licensedSounds(kits[i].Sorted())
	}
	api.WriteJSON(w, http.StatusOK, KitList{Kits: kits})
}

// KitCreate is the body of POST /api/music/kits.
type KitCreate struct {
	Name string `json:"name"`
}

// POST /api/music/kits  {"name"}
func (h *Handler) handleKitCreate(w http.ResponseWriter, r *http.Request) {
	var in KitCreate
	if !api.DecodeJSONLimited(w, r, &in, 4096) {
		return
	}
	k, err := h.kitStore().Create(in.Name)
	if err != nil {
		kitError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, k)
}

// GET /api/music/kits/{kit}
func (h *Handler) handleKitGet(w http.ResponseWriter, r *http.Request) {
	k, err := h.kitStore().Get(r.PathValue("kit"))
	if err != nil {
		kitError(w, err)
		return
	}
	k.Sounds = licensedSounds(k.Sorted())
	api.WriteJSON(w, http.StatusOK, k)
}

// DELETE /api/music/kits/{kit}
func (h *Handler) handleKitDelete(w http.ResponseWriter, r *http.Request) {
	if err := h.kitStore().Delete(r.PathValue("kit")); err != nil {
		kitError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/music/kits/{kit}/sounds  multipart: file, name, kind?, replace?
//
// The file (WAV, MP3 or FLAC; any audio ffmpeg reads) lasts up to 5 seconds; it is cut to its hit as its kind asks, faded and evened. 409 when the kit has a
// sound of the name and `replace` is not "true"; 422 for a name or kind that cannot be, a file that is not audio or is longer than 5 s, or one with no hit in it.
func (h *Handler) handleKitSoundUpload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("kit")
	if _, err := h.kitStore().Get(name); err != nil {
		kitError(w, err)
		return
	}
	api.RaiseBodyLimit(w, r, maxKitUpload+(1<<20))
	r.Body = http.MaxBytesReader(w, r.Body, maxKitUpload+(1<<20))
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("the body must be multipart/form-data with the file (up to %d MB): %v", maxKitUpload>>20, err))
		return
	}
	defer r.MultipartForm.RemoveAll()
	invalid := func(msg string) { api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, msg) }
	kind, err := kit.ParseKind(strings.TrimSpace(r.FormValue("kind")))
	if err != nil {
		invalid(err.Error())
		return
	}
	sound := strings.TrimSpace(r.FormValue("name"))
	if err := kit.CheckName(sound); err != nil {
		invalid("name: " + err.Error())
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the form has no file (the audio of the sound)")
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxKitUpload+1))
	if err != nil || len(raw) > maxKitUpload {
		api.WriteError(w, http.StatusRequestEntityTooLarge, api.CodeInvalid, fmt.Sprintf("the file is bigger than %d MB", maxKitUpload>>20))
		return
	}
	tmp, err := os.CreateTemp("", "kitsound-*")
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(raw)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, werr.Error())
		return
	}
	x, err := kit.Decode(r.Context(), h.host.Runner(), tmp.Name(), kit.MaxUploadSecond)
	if err != nil {
		invalid(err.Error())
		return
	}
	p, err := kit.Upload(x, sound, kind)
	if err != nil {
		invalid(err.Error())
		return
	}
	replace := strings.EqualFold(strings.TrimSpace(r.FormValue("replace")), "true")
	_, existed := func() (kit.Sound, bool) { k, _ := h.kitStore().Get(name); return k.Sound(sound) }()
	s, err := h.kitStore().AddSound(name, p, replace)
	if err != nil {
		kitError(w, err)
		return
	}
	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}
	api.WriteJSON(w, status, licensedSound(s))
}

// GET /api/music/kits/{kit}/sounds/{sound}/audio
func (h *Handler) handleKitSoundAudio(w http.ResponseWriter, r *http.Request) {
	path, err := h.kitStore().AudioPath(r.PathValue("kit"), r.PathValue("sound"))
	if err != nil {
		kitError(w, err)
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	http.ServeFile(w, r, path)
}

// DELETE /api/music/kits/{kit}/sounds/{sound}
func (h *Handler) handleKitSoundDelete(w http.ResponseWriter, r *http.Request) {
	if err := h.kitStore().DeleteSound(r.PathValue("kit"), r.PathValue("sound")); err != nil {
		kitError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
