# From a story to a film

[Versión en español](STORY_TO_FILM.es.md)

Veritmo can make a short film from a story the way it makes a videoclip from a song: a director (a model, local by default) writes a **treatment** and the **beats**
(what happens in each place, who is there and what they say), a person looks at each step and approves it, and then the pictures, the voices and the music are
made. It is the same director, the same cast pictures and the same editing models as the videoclip of a song (see [MUSIC_MODE.md](MUSIC_MODE.md)); the song flow is
not touched. The ideas of the steps come from [`local-director`](https://github.com/ratneshjha/local-director) (MIT; ideas only, no code).

A story is made **in a video project** (`POST /api/projects` with `output.mode: video`); everything is under `/api/projects/{id}/story` and every route answers the
same object (`StoryView` in [openapi.yaml](../internal/server/openapi.yaml)), whose `next` says the step to take. The files are in the project's `story/` folder.

## The steps

| # | Step | Route | What is made |
|---|---|---|---|
| 1 | Story | `POST /story` `{text, mode, seconds?, language}` | The text is kept and the director writes the **treatment**: logline, look (palette, lens, era, grain), arc, cast (name, gender, description), places and **costumes**. `mode` is `narrative` (as long as the story needs) or `timed` (about `seconds`). |
| 2 | Treatment | `PUT /story/treatment` | The person edits it and approves it (`approved: true`). |
| 3 | Beats | `POST /story/beats`, `PUT /story/beats` | The director writes the beats with their **dialogue**. A speaker who is not in the beat, a line over 220 characters, more than 4 people, or (timed) a length more than 15 % off is asked again once; what stays wrong is in the beat's `review`. Beats with faults cannot be approved. |
| 4 | Cast and costumes | `POST /story/cast/{name}/reference`, `PUT` (own picture), `POST /story/costumes`, `POST /story/cast/approve` | Each member's reference picture; each costume is **the member's reference redrawn in the clothes** with the editing model and the member's own seed, so the face stays theirs. A picture already made is reused. The person approves the cast and its costumes together. |
| 5 | Voices | `GET/POST/PUT /story/voices` | Each member who speaks gets an installed Piper voice of the story's language that matches their gender and that no other member has; the person can change it and listen with `POST /api/tts/preview`. The voices of the library of reference voices (`chatbox:<id>@chatterbox|qwen3`, see [CHATBOX_VOICES.md](CHATBOX_VOICES.md)) are offered apart in `offered.chatbox` and can be chosen for any member, never by the automatic assignment. A voice that is not installed is listed with the request that installs it (`POST /api/downloads {"id"}`). |
| 6 | Prompts | `POST /story/prompts`, `PUT /story/prompts/{scene}`, `POST /story/prompts/{scene}/rewrite` | The image prompt, movement, camera and shot size of each shot, eight at a time. A shot where someone speaks is never wide. |
| 7 | Score | `POST /story/score` | `{generate: true}` makes an instrumental track with the music mode; or `{project, track}`, `{file}`, `{none: true}`. |
| 8 | Film | `POST /story/project` `{dry_run?, subtitles?, lipsync?}` | The project's scenes become the shots. A run of the project then makes the film. |

## How long is a shot

The dialogue sets the time. Every line is spoken once by its voice (kept by what makes it, never spoken twice) and measured. A shot lasts the sum of its lines
plus 0.4 s between lines and 0.6 s at the end; a shot over 10 s is cut at a line boundary (or, inside a long line, at its last pause). A beat with no lines is silent for
its `seconds` (4 s when it says none). The `shots` of the answer have each scene id (`b01`, `b01a`, `b01b`...), its lines and its seconds.

## Costumes: change the clothes, not the face

A costume is `{member, place | from_beat..to_beat, look}` in the treatment. Its picture is drawn from the member's reference picture, not from words, so a member in a
raincoat on the pier is still the same person as in the hallway. If the person changes the member's picture or the clothes, only that costume is drawn again.

## The film

`POST /story/project` writes, into the same project, one scene for each shot:

- the **dialogue** is the scene's audio (`lines` in [SCENES_YAML.md](SCENES_YAML.md#lines-a-conversation-in-a-scene)): each line with its character's voice, laid in time;
- the **picture** is drawn from the shot's prompt, or, where people are on screen, their reference or costume redrawn with the editing model (an editing model that takes
  one reference leaves out the others, and `warnings` says so);
- the **score** goes under it as `bgm`, lowered while someone speaks;
- `subtitles: true` puts the dialogue on the screen (`dialogue.ass` in the sources);
- `lipsync: true` asks for the lip sync where it can be done, to the shot's own dialogue ([LIPSYNC.md](LIPSYNC.md)). The service follows one face and cannot choose which: a shot with two
  voices, or with faces it cannot tell apart, is **left as it is** and the review says so; a close-up is not lip-synced either (the lip sync shows its faults there).
- `speech: "model"` has the **video model say the lines** instead of the voices of the cast (see [the model speaks](#the-model-speaks)).
- `animation_engine` (`ltx-2.3` or `minimax-h3`) chooses the model that moves the pictures, so the project's configuration does not have to be edited first. Without it the project's own animation is kept. The answer names the engine used (`animation_engine`), also in a `dry_run`; an engine that is not installed is a `422` with its name and any other word a `400`. Changing the engine starts from that engine's own settings (the model files and LoRAs of the other one are not carried over); naming the engine the project already has keeps its settings. MiniMax H3 only animates: with `speech: "model"` it is refused (`409`), and `animation_engine: "ltx-2.3"` switches a project that animated with it.

Everything must be approved and, unless the model speaks, every speaker must have an installed voice (`409` says what is missing). `dry_run` answers the film without making it. The definition
the project had is kept as a version.

## The score

With no music engine (or without its models) nothing is made and `score.left` says why: **the film is made without music, and says so**. The score of `{generate: true}`
is a track of the project `<id>-score`; the film uses it once its run has ended (`score.run_id`), and `score_left_out` says so when it has not.

## What was measured, and what was not

The steps, the timing, the checks, the voices by gender, the costumes, the film and its refusals are tested with a scripted model, a fake Piper and ffprobe and a fake editing
engine. A film was also made once by hand with the real engines (2026-12-16, an RTX 4070 and an RTX 5060 Ti, the director `gemma4:26b` on Ollama): a story of two characters and
two places, 62 s of dialogue written, 56.2 s of film at 1280x720.

| Step | Real result |
|---|---|
| Treatment and beats (`gemma4:26b`) | The director's beats added up to 45 s for the 60 s asked, asked again once and still short: it is a fault of the plan, and the person added dialogue until it fitted (62 s planned, 56 s measured with the voices) |
| Voices (Piper, `es_AR-daniela-high` and `es_ES-sharvard-medium`) | Each line spoken once (12 lines), the shots cut by their real lengths (6.2 to 10.2 s) |
| Reference pictures | 26 s each (SDXL Juggernaut). **A man was drawn as a woman**: the description did not say so and the story's gender was not in the prompt; fixed (`FoldGenders`) |
| Costumes (Qwen-Image-Edit Q4) | 558 s for two. The face, hair and build stay, the clothes change |
| Score (`ace-lm` + `ace-synth`) | 12 s for 58.2 s of instrumental music; the film mixes it under the dialogue |
| The film (8 shots, still pictures redrawn with Qwen-Image-Edit, subtitles, lip sync) | 15 min 48 s in all; the lip sync (MuseTalk) took 14 to 23 s a shot |

Two more things the film showed, both fixed: a shot where one person speaks and a second is on screen (even if the editing model redraws only one face) is not lip-synced, and
with two cards the lip sync service, which does one clip at a time, answered `409` to the second shot of a run: that shot keeps its clip and a second run (everything else is
cached) lip-syncs it. The lip sync stays experimental: a close-up shows its faults, so a close-up is not lip-synced (the warning says to ask for a medium shot) and in this film the single-speaker shots were rewritten as medium shots.

A voice's gender comes from the catalog (`gender` of a voice entry) or its own card, never from its name: where neither says, the voice is *unspecified* and is only
given to a member whose gender the story does not state. The stills have no animation: add `defaults.animate` to the project before making the film to animate each shot.

## Starting again

`DELETE /api/projects/{id}/story` throws the whole story away (text, treatment, beats, voices, prompts, score, the pictures of the cast and of the costumes and the lines spoken) so that the project can
start from a blank one: `GET .../story` answers `next: story` with no `input`. What the story already made stays (the project's scenes, their `sources/` and the song of the score, a project of its own).
`204` whether there was a story or not, `409` while a model is writing it, `404`/`422` as the other routes.

## Listing the stories

A project that has a story is listed with `kind: "story"` (`GET /api/projects` and `GET /api/storage`), and `GET /api/projects?kind=story` keeps only those, so a dashboard can offer "my stories" apart from the other video projects. The kind is derived from the project's `story/` folder: it appears when the story is written or when a package that brings one is imported, it stays through every save of the project, and it goes when `DELETE .../story` throws the story away. A duplicate of the project does not carry the story (its folder is not copied) and so is not one. The project stays a `video` project with its own `client`.

## Moving a film: the package

`GET /api/projects/{id}/export?format=zip` carries the story of a film with it: `story/story.json` (the treatment, the beats, the approvals, the voices, the director's prompts of each shot, the score and
the measured lines) and the pictures of the cast and of the costumes (`story/cast/`, `story/costumes/`), next to `scenes.yaml` and `sources/`. The spoken lines (`story/lines/`) are a cache and stay out: the voices
step makes them again. Importing the package (`POST /api/import/package/preview`, then `/confirm`) gives the story back, at the step it was: the film can be edited and made again, not only run.
What the story names that belongs to the source project is made portable: a score that was a song of another project becomes the package's own music file (the film's `bgm`), or the film goes without music and the
report says so; a voice this machine does not have is listed in `story.missing_voices` and the voices step offers installed ones. A story that cannot be read whole is a `problem` of the preview, and the project
is made without it. The dataset format cannot carry a story (`X-Export-Notes` says so).

## The model speaks

The Piper voices are clear but cold, and the lip sync that goes with them is experimental and shows. `speech: "model"` makes the
film another way: **LTX 2.3 says each line itself**, so the voice, the expression and the mouth come out of one clip and no lip sync is needed.

- The project's animation becomes LTX 2.3 with `model_audio` and `model_audio_speech` (see [SCENES_YAML.md](SCENES_YAML.md#faster-video-with-audio-ltx-23)); the model must be installed (`422` otherwise).
- Each line is a clip of its own, from the shot's picture, asked as *the movement of the shot, then «The woman Marta says clearly in Spanish, with feeling: "…"»* (the language is the story's `language`; only Spanish has been measured): the speaker is named with
  what the story says of them, because a shot may show two people. A silent shot is a clip of its seconds.
- A clip lasts what its words need (about 2.5 words a second and 1.2 s more: the voice starts after a moment and a word after the last is cut), on the engine's frames (8k+1). A line that does not
  fit in 185 frames (7.7 s: measured on a 16 GB card at 768x416, 177 and 185 frames start and 193 or more fail while the weights are prepared) is cut at its pauses, in several clips
  (`b01-1`, `b01-2`).
- No voice is needed (the voices step can be skipped), `lipsync` is ignored (the warnings say so), and the subtitles are laid on the clips (the voice is taken to start half a second in).
- It costs time: about 45 s of the card for each second of film (a 7 s clip took 320 s on an RTX 5060 Ti), against the seconds of the voices. The faces are a little less steady than a
  redrawn still, and the reds come out saturated in the one clip looked at (not measured further).
