package server

// core_settings.go: the server's own settings (for now the address of Ollama), kept in
// ~/.config/veritmo/settings.json by internal/platform/settings and taking effect
// without a restart. See specs/ollama-settings.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"veritmo/internal/server/music"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/assistant/describe"
	"veritmo/internal/assistant/llm"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
	"veritmo/internal/server/assistant"
	"veritmo/internal/video/motion"
)

type ollamaSettingsView struct {
	// Host is the address in use, Source where it comes from (setting, env, default).
	Host   string `json:"host"`
	Source string `json:"source"`
	// Remote is true when the address is not this machine: pictures, clips and
	// texts sent to Ollama leave this computer.
	Remote bool `json:"remote"`
	// Saved is the address saved in the settings, or empty.
	Saved string `json:"saved"`
}

func currentOllamaSettings() ollamaSettingsView {
	r := settings.Ollama()
	return ollamaSettingsView{Host: r.Host, Source: r.Source, Remote: r.Remote, Saved: strings.TrimSpace(settings.Load().OllamaHost)}
}

// browserSettingsView is the browser that renders motion graphics.
type browserSettingsView struct {
	// Saved is the path saved in the settings, or empty (search the PATH).
	Saved string `json:"saved"`
	// Found is whether a browser can be used now; Path and Version describe it.
	Found   bool   `json:"found"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	// Error says why none can be used, with how to fix it.
	Error string `json:"error,omitempty"`
}

func currentBrowserSettings() browserSettingsView {
	v := browserSettingsView{Saved: settings.Browser()}
	b, err := motion.Find(v.Saved)
	if err != nil {
		v.Error = err.Error()
		return v
	}
	v.Found, v.Path, v.Version = true, b.Path, b.Version
	return v
}

// motionModelView is the model that writes motion-graphic pages.
type motionModelView struct {
	// Saved is the model saved in the settings, or empty.
	Saved string `json:"saved"`
	// Default is the one used when none is saved (the assistant's).
	Default string `json:"default"`
}

// modelWait is how long the settings wait for an Ollama to say which models it has: one that is there answers at once, on this machine or on the
// network, and saving an address that does not answer should not keep the person waiting.
const modelWait = 2 * time.Second

// modelAsks are the questions of one answer of the settings to the Ollama servers: one that does not answer in time is not waited for again.
type modelAsks struct {
	wait   time.Duration
	silent map[string]bool
}

func (s *Server) modelAsks() *modelAsks {
	wait := s.motionModelTimeout
	if wait == 0 {
		wait = modelWait
	}
	return &modelAsks{wait: wait, silent: map[string]bool{}}
}

// lookup runs ask with the time the server of res still has: none when it already let it run out.
func (a *modelAsks) lookup(res llm.Resolved, ask func(context.Context)) {
	host := ""
	if res.Ollama != nil {
		host = res.Ollama.Host
	}
	ctx, cancel := context.WithTimeout(context.Background(), a.wait)
	defer cancel()
	if a.silent[host] {
		cancel()
	}
	ask(ctx)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		a.silent[host] = true
	}
}

// currentMotionModel says the model that writes the pages and the one that would with none saved. Working out the second
// asks the provider which models it has.
func (s *Server) currentMotionModel(asks *modelAsks) motionModelView {
	def := assist.ModelFromEnv("", os.Getenv)
	if res, err := llm.For(settings.TaskMotionGraphics, ""); err == nil {
		// What would write the pages with none saved: a preferred installed model, the provider's, the assistant's.
		asks.lookup(res, func(ctx context.Context) { def = motion.DefaultModel(ctx, res) })
	}
	return motionModelView{Saved: settings.MotionModel(), Default: def}
}

// shotPromptModelView is the model that writes timed shot prompts.
type shotPromptModelView struct {
	// Saved is the model saved in the settings, or empty.
	Saved string `json:"saved"`
	// Default is the one used when none is saved: gemma4:26b when the provider has it installed, else the assistant's.
	Default string `json:"default"`
	// Preferred is false when Default is the fall-back (the preferred model is not installed): a shot prompt is then written with a warning.
	Preferred bool `json:"preferred"`
}

// currentShotPromptModel says the model that writes shot prompts and the one that would with none saved. Working out the second asks the provider which
// models it has.
func (s *Server) currentShotPromptModel(asks *modelAsks) shotPromptModelView {
	v := shotPromptModelView{Saved: settings.ShotPromptModel(), Default: assist.ModelFromEnv("", os.Getenv)}
	if res, err := llm.For(settings.TaskShotPrompt, ""); err == nil {
		asks.lookup(res, func(ctx context.Context) { v.Default, v.Preferred = assistant.DefaultShotPromptModel(ctx, res) })
	}
	return v
}

// chosenAgeModel is the model chosen to check ages; nil when it is automatic.
func chosenAgeModel() *settings.AgeModelRef {
	if c, ok := settings.ChosenAgeModel(); ok {
		return &c
	}
	return nil
}

// GET /api/settings -> {"ollama": {host, source, remote, saved}, "remote": {"max_calls": N}}
func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	api.WriteJSON(w, http.StatusOK, s.settingsBody())
}

func (s *Server) settingsBody() map[string]any {
	asks := s.modelAsks()
	return map[string]any{"ollama": currentOllamaSettings(), "remote": map[string]int{"max_calls": settings.MaxCalls()}, "browser": currentBrowserSettings(), "motion_model": s.currentMotionModel(asks), "shot_prompt_model": s.currentShotPromptModel(asks), "heartmula": music.CurrentHeartMulaSettings(), "diffrhythm2": music.CurrentDiffRhythm2Settings(), "music_motion": map[string]bool{"review_drafts": settings.ReviewDrafts()}, "model3d": map[string]string{"backend": settings.Model3DBackend(), "backend_source": settings.Model3DBackendSource()}, "metadata": map[string]string{"level": settings.MetadataLevel(), "source": settings.MetadataLevelSource()}, "age_check_model": chosenAgeModel(), "import_hosts": settings.SavedImportHosts(), "import_hosts_builtin": settings.DefaultImportHosts, "import_search": settings.ImportSearch()}
}

// PUT /api/settings {"ollama_host"?: "192.168.1.50:11434", "browser"?: "/usr/bin/chromium"}
// (an empty text removes the setting; at least one key is required)
//
//	-> like GET; 400 with the reason for an invalid address or browser path.
func (s *Server) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OllamaHost *string `json:"ollama_host"`
		Browser    *string `json:"browser"`
		// MotionModel is the model that writes motion-graphic pages ('' removes the setting).
		MotionModel *string `json:"motion_model"`
		// ShotPromptModel is the model that writes timed shot prompts ('' removes the setting: gemma4:26b when it is installed).
		ShotPromptModel *string `json:"shot_prompt_model"`
		// Metadata is how much of its recipe each picture and clip carries: full, dataset, basic or none ('' removes the setting: full).
		Metadata *string `json:"metadata"`
		// ImportHosts are the hosts, besides the built-in ones (import_hosts_builtin), that the models of an opened file may be downloaded from (replaces the list; [] removes it).
		ImportHosts *[]string `json:"import_hosts"`
		// ImportSearch says whether POST /api/import/find may ask Hugging Face where a file that an import needs is (on by default).
		ImportSearch *bool `json:"import_search"`
		// HeartMulaHost is the address of an external HeartMuLa service ('' removes it) and HeartMulaToken its token
		// ('' removes it; absent keeps it); HeartMulaAccept says the user accepts sending lyrics and tags to it.
		HeartMulaHost   *string `json:"heartmula_host"`
		HeartMulaToken  *string `json:"heartmula_token"`
		HeartMulaAccept bool    `json:"heartmula_accept"`
		// The same three for the DiffRhythm2 service (lyrics and style).
		DiffRhythm2Host   *string `json:"diffrhythm2_host"`
		DiffRhythm2Token  *string `json:"diffrhythm2_token"`
		DiffRhythm2Accept bool    `json:"diffrhythm2_accept"`
		// The backend of each generator on this machine: "dotnet" (the service) or "docker" (its container); '' removes the setting (the .NET service).
		HeartMulaBackend   *string `json:"heartmula_backend"`
		DiffRhythm2Backend *string `json:"diffrhythm2_backend"`
		// Model3DBackend is the same for TripoSR, the 3D generator ("dotnet" or "docker"; '' removes the setting).
		Model3DBackend *string `json:"model3d_backend"`
		// MusicMotion holds the settings of the music-motion pieces: review_drafts grades every part draft with the vision model.
		AgeCheckModel *settings.AgeModelRef `json:"age_check_model"`
		MusicMotion   *struct {
			ReviewDrafts *bool `json:"review_drafts"`
		} `json:"music_motion"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if req.OllamaHost == nil && req.Browser == nil && req.MotionModel == nil && req.ShotPromptModel == nil && req.Metadata == nil && req.ImportHosts == nil && req.ImportSearch == nil && req.HeartMulaHost == nil && req.HeartMulaToken == nil && !req.HeartMulaAccept && req.DiffRhythm2Host == nil && req.DiffRhythm2Token == nil && !req.DiffRhythm2Accept && req.HeartMulaBackend == nil && req.DiffRhythm2Backend == nil && req.Model3DBackend == nil && req.AgeCheckModel == nil && (req.MusicMotion == nil || req.MusicMotion.ReviewDrafts == nil) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "ollama_host, browser, motion_model, heartmula_host or diffrhythm2_host is required (a value, or an empty text to remove the setting)")
		return
	}
	var heartHost, heartToken *string
	if req.HeartMulaHost != nil {
		host := ""
		if strings.TrimSpace(*req.HeartMulaHost) != "" {
			addr, err := settings.ValidateHeartMulaAddress(*req.HeartMulaHost)
			if err != nil {
				api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
				return
			}
			host = addr
		}
		heartHost = &host
	}
	if req.HeartMulaToken != nil {
		tok := strings.TrimSpace(*req.HeartMulaToken)
		if len(tok) > 500 {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the token is too long")
			return
		}
		heartToken = &tok
	}
	var drHost, drToken *string
	if req.DiffRhythm2Host != nil {
		host := ""
		if strings.TrimSpace(*req.DiffRhythm2Host) != "" {
			addr, err := settings.ValidateDiffRhythm2Address(*req.DiffRhythm2Host)
			if err != nil {
				api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
				return
			}
			host = addr
		}
		drHost = &host
	}
	if req.DiffRhythm2Token != nil {
		tok := strings.TrimSpace(*req.DiffRhythm2Token)
		if len(tok) > 500 {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the token is too long")
			return
		}
		drToken = &tok
	}
	backends := map[string]*string{"heartmula": req.HeartMulaBackend, "diffrhythm2": req.DiffRhythm2Backend}
	chosen := map[string]string{}
	for _, name := range []string{"heartmula", "diffrhythm2"} {
		raw := backends[name]
		if raw == nil {
			continue
		}
		b := ""
		if strings.TrimSpace(*raw) != "" {
			v, err := settings.ValidateMusicBackend(*raw)
			if err != nil {
				api.WriteJSON(w, http.StatusUnprocessableEntity, api.APIError{Error: api.APIErrorBody{Code: api.CodeValidation, Message: name + "_backend: " + err.Error()}})
				return
			}
			b = v
		}
		if berr := s.music.PrepareBackend(r.Context(), name, b); berr != nil {
			code := api.CodeValidation
			if berr.Status == http.StatusConflict {
				code = api.CodeConflict
			} else if berr.Status >= 500 {
				code = api.CodeInternal
			}
			api.WriteJSON(w, berr.Status, api.APIError{Error: api.APIErrorBody{Code: code, Message: berr.Msg, Reason: berr.Reason}})
			return
		}
		chosen[name] = b
	}
	model3dBackend, setModel3D := "", false
	if req.Model3DBackend != nil {
		if strings.TrimSpace(*req.Model3DBackend) != "" {
			v, err := settings.ValidateMusicBackend(*req.Model3DBackend)
			if err != nil {
				api.WriteJSON(w, http.StatusUnprocessableEntity, api.APIError{Error: api.APIErrorBody{Code: api.CodeValidation, Message: "model3d_backend: " + err.Error()}})
				return
			}
			model3dBackend = v
		}
		if berr := s.models3d.PrepareBackend(r.Context(), model3dBackend); berr != nil {
			code := api.CodeValidation
			if berr.Status == http.StatusConflict {
				code = api.CodeConflict
			} else if berr.Status >= 500 {
				code = api.CodeInternal
			}
			api.WriteJSON(w, berr.Status, api.APIError{Error: api.APIErrorBody{Code: code, Message: berr.Msg, Reason: berr.Reason}})
			return
		}
		setModel3D = true
	}
	if req.AgeCheckModel != nil && req.AgeCheckModel.Model != "" && !s.mayChooseAgeModel(w, r, *req.AgeCheckModel) {
		return
	}
	f := settings.Load()
	if req.OllamaHost != nil {
		if strings.TrimSpace(*req.OllamaHost) == "" {
			f.OllamaHost = ""
		} else {
			addr, err := settings.ValidateAddress(*req.OllamaHost)
			if err != nil {
				api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
				return
			}
			f.OllamaHost = addr
		}
	}
	if req.MotionModel != nil {
		m, err := settings.ValidateModel(*req.MotionModel)
		if err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
			return
		}
		f.MotionModel = m
	}
	if req.ShotPromptModel != nil {
		m, err := settings.ValidateModel(*req.ShotPromptModel)
		if err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
			return
		}
		f.ShotPromptModel = m
	}
	if req.Metadata != nil {
		level := strings.TrimSpace(*req.Metadata)
		if level != "" && !settings.ValidMetadata(level) {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("metadata must be full, dataset, basic or none, got %q", level))
			return
		}
		f.Metadata = level
	}
	if req.ImportHosts != nil {
		var hosts []string
		for _, h := range *req.ImportHosts {
			h = strings.ToLower(strings.TrimSpace(h))
			if h == "" || strings.ContainsAny(h, "/:@ ") || !strings.Contains(h, ".") {
				api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("import_hosts must be host names such as models.example.org, got %q", h))
				return
			}
			if !settings.UsableImportHost(h) {
				api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "Veritmo does not download from Civitai")
				return
			}
			hosts = append(hosts, h)
		}
		f.ImportHosts = hosts
	}
	if req.ImportSearch != nil {
		f.NoImportSearch = !*req.ImportSearch
	}
	if req.MusicMotion != nil && req.MusicMotion.ReviewDrafts != nil {
		f.ReviewDrafts = *req.MusicMotion.ReviewDrafts
	}
	if req.Browser != nil {
		path := strings.TrimSpace(*req.Browser)
		if path != "" {
			if _, err := motion.Find(path); err != nil {
				api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
				return
			}
		}
		f.Browser = path
	}
	if err := settings.Save(f); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot save the settings: %v", err))
		return
	}
	if heartHost != nil || heartToken != nil {
		host, token := settings.HeartMula()
		if heartHost != nil {
			host = *heartHost
		}
		if heartToken != nil {
			token = *heartToken
		}
		if err := settings.SetHeartMula(host, token); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot save the settings: %v", err))
			return
		}
	}
	if req.HeartMulaAccept {
		if err := settings.AcknowledgeHeartMula(); err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
			return
		}
	}
	if drHost != nil || drToken != nil {
		host, token := settings.DiffRhythm2()
		if drHost != nil {
			host = *drHost
		}
		if drToken != nil {
			token = *drToken
		}
		if err := settings.SetDiffRhythm2(host, token); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot save the settings: %v", err))
			return
		}
	}
	if req.DiffRhythm2Accept {
		if err := settings.AcknowledgeDiffRhythm2(); err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
			return
		}
	}
	for name, b := range chosen {
		if err := settings.SetMusicBackend(name, b); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot save the settings: %v", err))
			return
		}
	}
	if len(chosen) > 0 {
		s.music.BumpEngines()
	}
	if setModel3D {
		if err := settings.SetModel3DBackend(model3dBackend); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot save the settings: %v", err))
			return
		}
	}
	if req.AgeCheckModel != nil {
		if err := settings.SetAgeModel(*req.AgeCheckModel); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot save the settings: %v", err))
			return
		}
	}
	api.WriteJSON(w, http.StatusOK, s.settingsBody())
}

// mayChooseAgeModel says whether a model can be chosen to check ages: it passed the test and, on another computer, the person accepted sending pictures
// there. It answers the error itself.
func (s *Server) mayChooseAgeModel(w http.ResponseWriter, r *http.Request, ref settings.AgeModelRef) bool {
	err := describe.CheckAgeCandidate(ref.Provider, ref.Model)
	if err == nil && ref.ProviderID() != settings.BuiltinID {
		_, err = llm.Direct(llm.TaskAgeCheck, ref.ProviderID())
	}
	if err != nil {
		if !api.WriteRoutingError(w, err) {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		}
		return false
	}
	for _, m := range describe.FromEnv().AgeModelList(r.Context()) {
		if m.Provider == ref.ProviderID() && m.Model == ref.Model && m.VerifiedBy != "" {
			return true
		}
	}
	api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("%s has not passed the age test: verify it first (POST /api/assist/age-models/verify)", ref.Model))
	return false
}

// POST /api/settings/ollama/test {"host"?: "..."}  (default: the address in use)
//
//	-> {ok, host, remote, version?, models?: [{name, vision}], error?}
//
// An address nobody answers on is a normal answer (ok false), not an error status.
// Nothing of the user's is sent: only the version, tags and show requests of Ollama.
func (s *Server) handleOllamaTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Host string `json:"host"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil && err != io.EOF {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
			return
		}
	}
	host := settings.OllamaURL()
	if strings.TrimSpace(req.Host) != "" {
		addr, err := settings.ValidateAddress(req.Host)
		if err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
			return
		}
		host = addr
	}
	api.WriteJSON(w, http.StatusOK, api.ProbeOllama(r.Context(), host))
}
