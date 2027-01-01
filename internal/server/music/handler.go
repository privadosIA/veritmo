// Package music is the family of songs and the music studio: the music-motion API and the drafts of its parts, the
// waveform of a song and its analysis, listening, dictation, loudness, the recognition of a song (Whisper, CLAP and
// MuQ), the music generators HeartMuLa and DiffRhythm2 and the sound classifier CLAP as engines with the start and
// stop of their containers, and the vision service engine of the video-edit tools.
package music

import (
	"context"
	"net/http"
	"sync"
	"time"
	"veritmo/internal/assets3d"
	"veritmo/internal/assistant/assist"

	"veritmo/internal/music/director"
	"veritmo/internal/music/heartmula"
	"veritmo/internal/music/kit"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/sched"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
	"veritmo/internal/server/assistant"
	"veritmo/internal/server/generation"
	"veritmo/internal/server/models"
	"veritmo/internal/server/workspace"
	"veritmo/internal/speech/chatbox"
	"veritmo/internal/video/motion"
)

// Host is what the family needs from the server beyond the families below it.
type Host interface {
	// Workspace, Models, Generation and Assistant are the families below this one.
	Workspace() *workspace.Handler
	Models() *models.Handler
	Generation() *generation.Handler
	Assistant() *assistant.Handler

	// AssetsRoot is the root of the models and the other assets the server keeps (the library of reference voices is in it).
	AssetsRoot() string
	// ProjectsDir is the root of the projects; LookPath finds a program on the PATH; Runner runs ffmpeg and the
	// other commands, EnvRunner the read-only queries of the environment report.
	ProjectsDir() string
	LookPath(name string) (string, error)
	Runner() runner.CommandRunner
	EnvRunner() runner.CommandRunner
	// Services says where the .NET services are and runs them.
	Services() *musicsvc.ServiceHost

	// MemAvailable reads the machine's free memory (nil: /proc/meminfo).
	MemAvailable() sched.AvailableFunc
	// Seams of the motion graphics: the browser that draws them, the model that writes their pages and the function
	// that writes and checks one; each is nil when the real thing is used.
	MotionBrowser() func() (motion.Browser, error)
	MotionWriter() func(ctx context.Context) (motion.Writer, motion.ModelInfo, error)
	// MotionCatalog is the catalog of parts of the music motion engine (the parts that come with the program and the user's).
	MotionCatalog() musicmotion.Catalog

	// ShowsAdult says whether this server keeps and shows content for adults (the content mode `all`): a piece for adults is a 404, and
	// cannot be made, on one that does not.
	ShowsAdult() bool
	// DropsAvailability wraps a handler that changes what the engines report.
	DropsAvailability(h http.HandlerFunc) http.HandlerFunc
}

// Handler serves the endpoints of the family. The exported function fields are test seams: nil uses the real thing.
type Handler struct {
	host Host
	// models3d is the library of 3D model packs (nil until the server gives it): a model of it can be added to a piece.
	models3d *assets3d.Library
	// whisperDir is the folder of the Whisper models (see SetWhisperDir).
	whisperDir string
	// demucsDir is the folder of the weights of the voice separator (see SetDemucsDir).
	demucsDir string
	// peaks and loudness remember what the waveform and the loudness of a file said while the file does not change.
	peaks    peaksCache
	loudness loudnessCache
	// proposalPoll and proposalMaxWait are how a proposal in the background waits for the runs to end (zero: 2 seconds
	// and 15 minutes); tests shorten them.
	proposalPoll, proposalMaxWait time.Duration
	ws                            *workspace.Handler
	models                        *models.Handler
	gen                           *generation.Handler
	assistant                     *assistant.Handler

	// engines caches GET /api/music/engines. HeartMulaRunner runs nvidia-smi for it (nil uses the environment
	// runner); HeartMulaWeights, ClapWeights, DiffRhythm2Weights and VideoVisionWeights are where the weights are
	// (empty: the default under models/). Test seams.
	engines            engineCache
	containers         containerCtl
	installs           installJobs
	heartMulaRunner    runner.CommandRunner
	heartMulaWeights   string
	clapWeights        string
	diffRhythm2Weights string
	videoVisionWeights string
	lipsyncWeights     string
	chatboxWeights     string
	// chatbox is the library of reference voices (made the first time it is asked for).
	chatbox     *chatbox.Library
	chatboxOnce sync.Once
	// kits is the folder of the kits of one-shots of the song patterns (made the first time it is asked for).
	kits     *kit.Store
	kitsOnce sync.Once
	// grids remembers the beat grid of the songs the patterns are laid on.
	grids gridCache
	// soundSeam makes the audio of a prompt for a sound of a kit (nil: Stable Audio 3 through audiocpp_cli) and kitPrompts writes the prompt of each kind of a
	// whole kit (nil: the assistant). Test seams.
	soundSeam  soundMaker
	kitPrompts func(ctx context.Context, style string, kinds []string, model string) (assist.KitPrompts, error)

	// hfDir and hfLibs are where the HyperFrames blocks and their libraries are kept (empty: HYPERFRAMES_DIR or hyperframes/, and
	// third_party/hyperframes-libs). Test seams.
	hfDir, hfLibs string

	proposals proposalJobs
	sceneJobs sceneJobs
	planning  planningState
	films     filmJobs
	gestures  gestureJobs
	previews  gesturePreviews
	// gestureEngine says what engine writes movements and what of it is missing (nil: kimodo.cpp as this machine has it), and gesturePicture draws
	// the picture of the page of a movement (nil: in the browser). Test seams.
	gestureEngine  func() (gestures.Engine, []string)
	gesturePicture func(ctx context.Context, page motion.Page, out string) error
	drafts         draftState
	learnings      learningState
	// castPicture draws a picture of a prompt for the reference of a cast member and retouchDefaults gives the editing model of a project with continuity cast
	// (nil: the image models of this machine, through the generation family). Test seams.
	castPicture     func(ctx context.Context, prompt, negative string, seed int64, model string) ([]byte, string, error)
	retouchDefaults func(engine string) (*config.Retouch, error)
	// storyRedraw redraws a reference picture as an instruction says, with the editing model of an engine (nil: the generation family's RedrawPicture); it makes the
	// costumes of a story's cast. A test seam.
	storyRedraw func(ctx context.Context, reference []byte, instruction string, seed int64, engine string) ([]byte, error)
	// draftDescriber describes a picture for a draft (nil: the routed vision model). A test seam.
	draftDescriber   func(ctx context.Context, picture []byte) (string, error)
	draftVisionCheck func(ctx context.Context) string
	// clips remembers what ffprobe said about the backgrounds of the pieces while their files do not change; generationVideoSeam is the
	// path of the video of a finished generation (nil: the generation API's). A test seam.
	clips               clipInfoCache
	generationVideoSeam func(id string) (string, bool, error)
	// clipFrameSeam takes the picture of a video at a second (nil: ffmpeg). A test seam.
	clipFrameSeam func(ctx context.Context, path string, at float64, w, h int) ([]byte, error)
	// reviewVisionSeam is the vision model that reviews drafts and pieces (nil: the one the check task is routed to). A test seam.
	reviewVisionSeam func(ctx context.Context) (musicmotion.Vision, error)
	// directorSeam is the model that writes the treatment and the prompts of the pieces of a chopped song (nil: the assistant routed to its task). A test seam.
	directorSeam func(ctx context.Context, model string) (director.Chatter, error)
	// directorModels lists the models installed in Ollama for the options offered to the director (nil: Ollama itself). A test seam.
	directorModels func(ctx context.Context) ([]assist.ModelInfo, error)
}

// New makes the handler of the family on top of the host.
func New(host Host) *Handler {
	h := &Handler{previews: gesturePreviews{turn: make(chan struct{}, 1)}, host: host, ws: host.Workspace(), models: host.Models(), gen: host.Generation(), assistant: host.Assistant(), whisperDir: defaultWhisperDir, demucsDir: defaultDemucsDir}
	h.ws.OnStorageChanged(h.pieceStorageChanged)
	h.ws.OnRunChanged(h.pieceRunChanged)
	h.MarkInterrupted()
	h.RebuildPieceStates()
	h.draftStore() // opens the drafts and marks the ones that were being written when the server stopped
	h.learningStore()
	h.assistant.RefStore() // the same for the learnings that were running and the references that were being analysed
	return h
}

// Register registers the endpoints of the family.
func (h *Handler) Register(handle api.HandleFunc) {
	// music-motion: the pieces and the drafts of their parts
	// hyperframes: the catalog of whole blocks
	handle("GET /api/hyperframes/blocks", h.handleHFBlocks)
	handle("POST /api/hyperframes/blocks/import", h.handleHFImport)
	handle("GET /api/hyperframes/blocks/{name}", h.handleHFBlockGet)
	handle("PUT /api/hyperframes/blocks/{name}", h.handleHFBlockPut)
	handle("DELETE /api/hyperframes/blocks/{name}", h.handleHFBlockDelete)
	handle("GET /api/hyperframes/blocks/{name}/thumbnail", h.handleHFBlockThumbnail)
	handle("GET /api/hyperframes/blocks/{name}/frame", h.handleHFBlockFrame)
	handle("POST /api/hyperframes/blocks/{name}/preview", h.handleHFBlockPreview)
	handle("POST /api/hyperframes/blocks/{name}/check", h.handleHFBlockCheck)
	handle("POST /api/hyperframes/blocks/{name}/render", h.handleHFBlockRender)
	handle("GET /api/hyperframes/clips/{file}", h.handleHFClip)
	handle("GET /api/music-motion/catalog", h.handleMusicMotionCatalog)
	// the movements written by the person
	handle("POST /api/music-motion/gestures", h.handleGesturePost)
	handle("GET /api/music-motion/gestures", h.handleGestureList)
	handle("GET /api/music-motion/gestures/jobs/{id}", h.handleGestureJob)
	handle("DELETE /api/music-motion/gestures/jobs/{id}", h.handleGestureJobDelete)
	handle("GET /api/music-motion/gestures/jobs/{id}/attempts/{n}/preview", h.handleGesturePreview)
	handle("POST /api/music-motion/gestures/jobs/{id}/attempts/{n}/keep", h.handleGestureKeep)
	handle("GET /api/music-motion/gestures/kept/{id}", h.handleGestureGet)
	handle("PATCH /api/music-motion/gestures/kept/{id}", h.handleGesturePatch)
	handle("DELETE /api/music-motion/gestures/kept/{id}", h.handleGestureDelete)
	handle("GET /api/music-motion/gestures/kept/{id}/export", h.handleGestureExport)
	handle("GET /api/music-motion/gestures/kept/{id}/preview", h.handleKeptPreview)
	handle("POST /api/music-motion/gestures/import", h.handleGestureImport)
	handle("POST /api/assist/plan", h.handleAssistPlan)
	handle("POST /api/assist/dataset", h.handleAssistDataset)
	handle("POST /api/assist/shot-prompt", h.handleAssistShotPrompt)
	handle("POST /api/assist/shot-prompt/from-video", h.handleAssistShotPromptFromVideo)
	handle("GET /api/music-motion/parts", h.handleMusicMotionPartsList)
	handle("POST /api/music-motion/parts", h.handleMusicMotionPartPost)
	handle("GET /api/music-motion/parts/{name}", h.handleMusicMotionPartGet)
	handle("PUT /api/music-motion/parts/{name}", h.handleMusicMotionPartPut)
	handle("DELETE /api/music-motion/parts/{name}", h.handleMusicMotionPartDelete)
	handle("GET /api/music-motion/looks/{name}/still", h.handleLookStill)
	handle("GET /api/music-motion/looks/{name}/gestures/{gesture}/preview", h.handleHousePreview)
	handle("PUT /api/music-motion/pieces/{id}/look", h.handleMusicMotionSetLook)
	handle("GET /api/music-motion/looks/{name}", h.handleLook)
	handle("POST /api/music-motion/pieces/{id}/film", h.handleFilmPost)
	handle("DELETE /api/music-motion/pieces/{id}/film", h.handleFilmDelete)
	handle("POST /api/music-motion/pieces/{id}/editable-copy", h.handleFilmCopy)
	handle("GET /api/music-motion/pieces/{id}/excerpts", h.handleFilmExcerpts)
	handle("POST /api/music-motion/pieces/{id}/version", h.handleFilmVersion)
	handle("GET /api/music-motion/pieces/{id}/film-plan", h.handleFilmPlanGet)
	handle("PUT /api/music-motion/pieces/{id}/film-plan", h.handleFilmPlanPut)
	handle("POST /api/music-motion/pieces/{id}/film-plan", h.handleFilmPlanPost)
	handle("POST /api/music-motion/pieces/{id}/film-plan/preview", h.handleFilmPlanPreview)
	handle("POST /api/music-motion/pieces/{id}/film-plan/scenes/{n}/suggest", h.handleFilmSuggest)
	handle("POST /api/music-motion/pieces", h.handleMusicMotionCreate)
	handle("GET /api/music-motion/pieces", h.handleMusicMotionList)
	handle("GET /api/music-motion/pieces/counts", h.handleMusicMotionCounts)
	handle("GET /api/music-motion/pieces/{id}", h.handleMusicMotionGet)
	handle("PUT /api/music-motion/pieces/{id}/design", h.handleMusicMotionSetDesign)
	handle("PUT /api/music-motion/pieces/{id}/script", h.notForFilms(h.handleMusicMotionSetScript))
	handle("POST /api/music-motion/pieces/{id}/script/{piece}/blender", h.notForFilms(h.handlePieceBlenderWrite))
	handle("POST /api/music-motion/pieces/{id}/script/{piece}/blender/frame", h.handlePieceBlenderFrame)
	handle("GET /api/music-motion/pieces/{id}/models", h.handlePieceModelsList)
	handle("POST /api/music-motion/pieces/{id}/models", h.notForFilms(h.handlePieceModelAdd))
	handle("PUT /api/music-motion/pieces/{id}/models/{name}", h.handlePieceModelPut)
	handle("DELETE /api/music-motion/pieces/{id}/models/{name}", h.handlePieceModelDelete)
	handle("GET /api/music-motion/pieces/{id}/backgrounds", h.handlePieceBackgroundsList)
	handle("POST /api/music-motion/pieces/{id}/backgrounds", h.notForFilms(h.handlePieceBackgroundAdd))
	handle("PUT /api/music-motion/pieces/{id}/backgrounds/{name}", h.handlePieceBackgroundPut)
	handle("DELETE /api/music-motion/pieces/{id}/backgrounds/{name}", h.handlePieceBackgroundDelete)
	handle("GET /api/music-motion/pieces/{id}/backgrounds/{name}/file", h.handlePieceBackgroundFile)
	handle("GET /api/music-motion/pieces/{id}/backgrounds/{name}/frame", h.handlePieceBackgroundFrame)
	handle("GET /api/music-motion/pieces/{id}/backgrounds/{name}/thumbs", h.handlePieceBackgroundThumbs)
	handle("POST /api/music-motion/pieces/{id}/video/split", h.notForFilms(h.handleVideoSplit))
	handle("POST /api/music-motion/pieces/{id}/video/join", h.notForFilms(h.handleVideoJoin))
	handle("POST /api/music-motion/pieces/{id}/video/from-project", h.notForFilms(h.handleVideoFromProject))
	handle("POST /api/music-motion/pieces/{id}/preview", h.handleMusicMotionPreview)
	handle("GET /api/music-motion/pieces/{id}/frame", h.handleMusicMotionFrame)
	handle("GET /api/music-motion/library/characters", h.handleLibraryCharacters)
	handle("POST /api/music-motion/library/characters", h.libraryPost(characterKind()))
	handle("PUT /api/music-motion/library/characters/{name}", h.libraryPut(characterKind()))
	handle("DELETE /api/music-motion/library/characters/{name}", h.libraryDelete(characterKind()))
	handle("GET /api/music-motion/library/backgrounds", h.handleLibraryBackgrounds)
	handle("POST /api/music-motion/library/backgrounds", h.libraryPost(backgroundKind()))
	handle("PUT /api/music-motion/library/backgrounds/{name}", h.libraryPut(backgroundKind()))
	handle("DELETE /api/music-motion/library/backgrounds/{name}", h.libraryDelete(backgroundKind()))
	handle("GET /api/music-motion/library/characters/{name}", h.handleLibraryCharacter)
	handle("GET /api/music-motion/library/backgrounds/{name}", h.handleLibraryBackground)
	handle("POST /api/music-motion/pieces/{id}/propose", h.notForFilms(h.handleMusicMotionPropose))
	handle("POST /api/music-motion/pieces/{id}/review", h.notForFilms(h.handlePieceReview))
	handle("POST /api/music-motion/pieces/{id}/scenes", h.notForFilms(h.handleScenesStart))
	handle("DELETE /api/music-motion/pieces/{id}/scenes", h.notForFilms(h.handleScenesCancel))
	handle("POST /api/music-motion/pieces/{id}/scenes/approve", h.notForFilms(h.handleScenesApprove))
	handle("POST /api/music-motion/pieces/{id}/render", h.handleMusicMotionRender)
	handle("POST /api/music-motion/pieces/{id}/transcribe", h.handleMusicMotionTranscribe)
	handle("PATCH /api/music-motion/pieces/{id}/words", h.handleMusicMotionWords)
	handle("DELETE /api/music-motion/pieces/{id}", h.handleMusicMotionDelete)
	handle("PATCH /api/music-motion/pieces/{id}", h.handleMusicMotionPatch)
	handle("POST /api/music-motion/part-drafts", h.handleDraftCreate)
	handle("GET /api/music-motion/part-drafts", h.handleDraftList)
	handle("GET /api/music-motion/part-drafts/{id}", h.handleDraftGet)
	handle("PUT /api/music-motion/part-drafts/{id}", h.handleDraftPut)
	handle("DELETE /api/music-motion/part-drafts/{id}", h.handleDraftDelete)
	handle("POST /api/music-motion/part-drafts/{id}/retry", h.handleDraftRetry)
	handle("POST /api/music-motion/part-drafts/{id}/approve", h.handleDraftApprove)
	handle("GET /api/music-motion/part-drafts/{id}/preview/{name}", h.handleDraftPreview)
	handle("POST /api/music-motion/references/{id}/learn", h.handleLearn)
	handle("GET /api/music-motion/learnings", h.handleLearningList)
	handle("GET /api/music-motion/learnings/{id}", h.handleLearningGet)
	handle("DELETE /api/music-motion/learnings/{id}", h.handleLearningDelete)

	// music: the waveform of a song and its analysis
	handle("GET /api/projects/{id}/peaks", h.handlePeaks)
	handle("POST /api/projects/{id}/transcribe", h.handleTranscribe)
	handle("POST /api/transcribe", h.handleDictation)
	handle("POST /api/assist/listen", h.handleListenSong)
	handle("GET /api/music/recognizers", h.handleRecognizers)
	handle("POST /api/projects/{id}/recognize", h.handleRecognize)
	handle("POST /api/projects/{id}/measure", h.handleMeasure)
	handle("POST /api/projects/{id}/shot-check", h.handleShotCheck)
	handle("GET /api/projects/{id}/loudness", h.handleLoudness)
	handle("POST /api/projects/{id}/songs/own", h.handleSongOwn)
	handle("POST /api/projects/{id}/songs/own-video", h.handleSongOwnVideo)
	handle("DELETE /api/projects/{id}/songs/{track}/{variant}", h.handleSongDelete)
	handle("PUT /api/projects/{id}/songs/{track}/best", h.handleSongBest)
	handle("GET /api/projects/{id}/mixes/{mix}/stems", h.handleMixStems)
	// song-parts: the parts of a song as a stem player shows them
	handle("POST /api/projects/{id}/songs/{track}/parts", h.handlePartsPost)
	handle("GET /api/projects/{id}/songs/{track}/parts", h.handlePartsGet)
	handle("PATCH /api/projects/{id}/songs/{track}/parts/mix", h.handlePartsMixPatch)
	handle("GET /api/projects/{id}/songs/{track}/parts/estimate", h.handlePartsEstimate)
	handle("POST /api/projects/{id}/songs/{track}/parts/{part}/change", h.handlePartChange)
	// one pattern for each part the engine takes: a {part} wildcard would also match "chop" and conflict with DELETE .../{variant}/chop
	for _, stem := range config.MusicStems {
		handle("DELETE /api/projects/{id}/songs/{track}/parts/"+stem, h.handlePartDelete(stem))
	}
	handle("PUT /api/projects/{id}/songs/{track}/parts/{part}/current", h.handlePartCurrent)
	handle("POST /api/projects/{id}/songs/{track}/parts/{part}/takes/{take}/keep", h.handlePartTakeKeep)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/keep", h.handleSongKeep)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop", h.handleSongChop)
	handle("DELETE /api/projects/{id}/songs/{track}/{variant}/chop", h.handleSongChopDelete)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop/edit", h.handleSongChopEdit)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop/lines", h.handleSongChopLines)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop/project", h.handleSongProject)
	handle("POST /api/projects/{id}/lyrics", h.handleProjectLyrics)
	handle("GET /api/projects/{id}/songs/{track}/{variant}/chop/direction", h.handleSongDirection)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop/treatment", h.handleSongTreatmentWrite)
	handle("PUT /api/projects/{id}/songs/{track}/{variant}/chop/treatment", h.handleSongTreatmentSave)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop/cast/{name}/reference", h.handleCastReferenceGenerate)
	handle("PUT /api/projects/{id}/songs/{track}/{variant}/chop/cast/{name}/reference", h.handleCastReferenceUpload)
	handle("GET /api/projects/{id}/songs/{track}/{variant}/chop/cast/{name}/reference", h.handleCastReferenceGet)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop/cast/approve", h.handleCastApprove)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop/prompts", h.handleSongPromptsWrite)
	handle("PUT /api/projects/{id}/songs/{track}/{variant}/chop/prompts/{n}", h.handleSongPromptsEdit)
	handle("POST /api/projects/{id}/songs/{track}/{variant}/chop/prompts/{n}/rewrite", h.handleSongPromptsRewrite)

	// story-film: from a story to a film
	handle("POST /api/projects/{id}/story", h.ws.WithStorySync(h.handleStoryWrite))
	handle("GET /api/projects/{id}/story", h.handleStoryGet)
	handle("DELETE /api/projects/{id}/story", h.ws.WithStorySync(h.handleStoryDelete))
	handle("PUT /api/projects/{id}/story/treatment", h.ws.WithStorySync(h.handleStoryTreatmentSave))
	handle("POST /api/projects/{id}/story/beats", h.ws.WithStorySync(h.handleStoryBeatsWrite))
	handle("PUT /api/projects/{id}/story/beats", h.ws.WithStorySync(h.handleStoryBeatsSave))
	handle("GET /api/projects/{id}/story/voices", h.handleStoryVoicesGet)
	handle("POST /api/projects/{id}/story/voices", h.ws.WithStorySync(h.handleStoryVoicesAssign))
	handle("PUT /api/projects/{id}/story/voices", h.ws.WithStorySync(h.handleStoryVoicesSave))
	handle("POST /api/projects/{id}/story/cast/{name}/reference", h.ws.WithStorySync(h.handleStoryReferenceGenerate))
	handle("PUT /api/projects/{id}/story/cast/{name}/reference", h.ws.WithStorySync(h.handleStoryReferenceUpload))
	handle("GET /api/projects/{id}/story/cast/{name}/reference", h.handleStoryReferenceGet)
	handle("POST /api/projects/{id}/story/cast/approve", h.ws.WithStorySync(h.handleStoryCastApprove))
	handle("POST /api/projects/{id}/story/costumes", h.ws.WithStorySync(h.handleStoryCostumes))
	handle("GET /api/projects/{id}/story/costumes/{file}", h.handleStoryCostumeGet)
	handle("POST /api/projects/{id}/story/prompts", h.ws.WithStorySync(h.handleStoryPromptsWrite))
	handle("PUT /api/projects/{id}/story/prompts/{scene}", h.ws.WithStorySync(h.handleStoryPromptsEdit))
	handle("POST /api/projects/{id}/story/prompts/{scene}/rewrite", h.ws.WithStorySync(h.handleStoryPromptsRewrite))
	handle("POST /api/projects/{id}/story/score", h.ws.WithStorySync(h.handleStoryScore))
	handle("POST /api/projects/{id}/story/project", h.ws.WithStorySync(h.handleStoryProject))

	// chatbox-voices: the library of reference voices (Chatterbox, Qwen3-TTS)
	handle("GET /api/voices/chatbox", h.handleChatboxVoices)
	handle("PUT /api/voices/chatbox/{id}", h.handleChatboxVoicePut)
	handle("DELETE /api/voices/chatbox/{id}", h.handleChatboxVoiceDelete)

	// song-patterns: the kits of one-shots
	handle("GET /api/music/kits", h.handleKitsList)
	handle("POST /api/music/kits", h.handleKitCreate)
	handle("GET /api/music/kits/{kit}", h.handleKitGet)
	handle("DELETE /api/music/kits/{kit}", h.handleKitDelete)
	handle("POST /api/music/kits/{kit}/generate", h.handleKitGenerate)
	handle("POST /api/music/kits/{kit}/sounds", h.handleKitSoundUpload)
	handle("POST /api/music/kits/{kit}/sounds/generate", h.handleKitSoundGenerate)
	handle("POST /api/projects/{id}/songs/{track}/kit", h.handleSongKit)
	handle("DELETE /api/projects/{id}/songs/{track}/parts", h.handlePartsDeleteAll)
	handle("GET /api/projects/{id}/songs/{track}/patterns", h.handlePatternsList)
	handle("GET /api/projects/{id}/songs/{track}/patterns/{pattern}", h.handlePatternGet)
	handle("PUT /api/projects/{id}/songs/{track}/patterns/{pattern}", h.handlePatternPut)
	// the delete names the pattern in the query: DELETE .../patterns/{pattern} would clash with DELETE .../{variant}/chop (a song whose take is called "patterns")
	handle("DELETE /api/projects/{id}/songs/{track}/patterns", h.handlePatternDelete)
	handle("GET /api/projects/{id}/songs/{track}/patterns/{pattern}/grid", h.handlePatternGrid)
	handle("POST /api/projects/{id}/songs/{track}/patterns/{pattern}/render", h.handlePatternRender)
	handle("GET /api/music/kits/{kit}/sounds/{sound}/audio", h.handleKitSoundAudio)
	handle("DELETE /api/music/kits/{kit}/sounds/{sound}", h.handleKitSoundDelete)

	// heartmula-engine
	handle("GET /api/music/engines", h.handleMusicEngines)
	handle("POST /api/music/engines/{engine}/start", h.handleEngineStart)
	handle("POST /api/music/engines/{engine}/stop", h.handleEngineStop)
	handle("POST /api/music/engines/{engine}/install", h.handleEngineInstall)
	handle("GET /api/music/installs", h.handleInstallsList)
	handle("GET /api/music/installs/{id}", h.handleInstallGet)
	handle("POST /api/music/installs/{id}/cancel", h.handleInstallCancel)
	handle("GET /api/music/installs/{id}/events", h.handleInstallEvents)
	handle("POST /api/settings/heartmula/test", h.handleHeartMulaTest)
	// diffrhythm2-engine
	handle("POST /api/settings/diffrhythm2/test", h.handleDiffRhythm2Test)
}

// Engines is what the engines report (the environment report and the metrics read it).
func (h *Handler) Engines(ctx context.Context) map[string]heartmula.Availability {
	return h.enginesAnswer(ctx).Engines
}

// BumpEngines drops the cached answer of the engines (the settings or the providers changed).
func (h *Handler) BumpEngines() { h.engines.bump() }

// ContainerPreflight is the check a launch adds: a music generator whose container is stopped cannot be used.
func (h *Handler) ContainerPreflight(cfg *config.Config) *workspace.LaunchError {
	return h.containerPreflight(cfg)
}

// DiffRhythm2CLI is the diffrhythm2 executable published next to the service, or why it is not there.
func (h *Handler) DiffRhythm2CLI() (exe, why string) { return h.diffRhythm2CLI() }

// VisionEngine is the engine that runs the vision service of the video-edit tools.
func (h *Handler) VisionEngine() *musicsvc.Engine {
	eng, _ := h.engineOf(engineVideoVision, false)
	return eng
}

// OverlayVision adds to the availability of the vision service whether its container is up.
func (h *Handler) OverlayVision(a *musicsvc.Availability) { h.overlay(engineVideoVision, a) }

// LipsyncEngine is the engine that runs the experimental lip-sync service.
func (h *Handler) LipsyncEngine() *musicsvc.Engine {
	eng, _ := h.engineOf(engineLipsync, false)
	return eng
}

// OverlayLipsync adds to the availability of the lip-sync service whether it runs.
func (h *Handler) OverlayLipsync(a *musicsvc.Availability) { h.overlay(engineLipsync, a) }

// MotionWriter is the writer of the assistant for the proposals of music motion (nil when no model is available).
func (h *Handler) MotionWriter(ctx context.Context, provider string) (musicmotion.Writer, context.Context) {
	return h.mmWriter(ctx, provider)
}

// WhisperDir is where the Whisper models are.
func (h *Handler) WhisperDir() string { return h.whisperDir }

// WhisperInstalled says whether a Whisper model is there.
func (h *Handler) WhisperInstalled() bool {
	model, _ := h.whisperModel()
	return model != ""
}
