# Request for the dashboards: a film made from a story

> **For the dashboard side** (the *full* dashboard and the *video* one). Server side: OpenSpec change `add-story-to-film`. The contract is in
> `internal/server/openapi.yaml` (tag **Story**, `/api/projects/{id}/story...`, schema `StoryView`); the explanation is in
> [docs/STORY_TO_FILM.md](../STORY_TO_FILM.md) ([español](../STORY_TO_FILM.es.md)). Nothing here changes the song videoclip.
> Real answers of the server (a scripted model, fake Piper and editing engine) are in `docs/requests/samples/story-*.json`.

A story is told as text and goes through the same steps as the videoclip of a song, each one looked at and approved by the person. It is made **in a video project**
(`POST /api/projects` with `output.mode: video`; any other mode answers `422`). **Every route answers the same object** (`StoryView`), whose `next` says which step
to show: `story`, `treatment`, `approve-treatment`, `beats`, `approve-beats`, `cast`, `costumes`, `voices`, `prompts` or `project`. Draw the screen from it; no
screen needs to remember where it was.

Every route that writes (the director, the redrawing of pictures) can take minutes: show `working` (what a model is writing now) from `GET .../story`, and do not
offer a second write while it is there (`409`).

## 1. The story and the length

`POST /api/projects/{id}/story` `{text, mode, seconds?, language, idea?, provider?, model?}`

| What | Where |
|---|---|
| A big text area (up to 20000 characters) | `text` |
| **Length**: *as long as the story needs* / *about N seconds* (10 to 600) | `mode`: `narrative` / `timed` + `seconds` |
| **Language the characters speak** (it chooses their voices; the same list as the project's voices) | `language`: `es`, `es_ES`, `en`, `en_US`... |
| The model that writes (the assistant's provider picker, as for the videoclip) | `provider`, `model` |

The answer has the treatment written, **not approved**. Show it as the videoclip's treatment, with the story's additions (`sample`: `samples/story-treatment.json`):

- the **cast** with `gender` (`female`, `male` or empty), name and description, editable;
- the **places** (`places`) and the **costumes** (`costumes`: `{member, place | from_beat + to_beat, look}`): a table "who wears what, where";
- the look, the arc and the logline.

Edit with `PUT .../story/treatment` (send the treatment back, with `approved: true` when the person accepts it). A change of the cast or the costumes takes the approval of the pictures
(`cast_approved`) back; a member kept by name keeps its picture.

## 2. The beats and their dialogue

`POST .../story/beats` writes them (needs the approved treatment). Show each beat as a card: the place, who is in it (chips), the action and its **lines** (speaker + text, editable), or its
`seconds` when it has no lines. `PUT .../story/beats` `{beats, approved?}` saves the person's edit.

- A beat's `review` is a list of faults the checks found (a speaker who is not in the beat, a line that is too long, more than 4 people); show them in the card. `faults` in the answer is
  the same list for the whole story; **disable "Approve" while there are faults** (the server answers `422` if it is asked anyway).
- With `mode: timed` the plan says in `note` when its length is off the asked one; `seconds` in the answer is the length of the film as planned now.
- `shots` is how those beats are cut into scenes (`scene` id, `place_name`, `who`, `lines`, `seconds`); show them under each beat, and update them after any change.

Sample: `samples/story-beats.json`.

## 3. The cast and its costumes

For each member: **Draw** (`POST .../story/cast/{name}/reference` with an optional `prompt`, `seed`, `model`), **Upload** (`PUT` the picture as the body) and a thumbnail (`GET` the same path).
Then **Make the costumes** (`POST .../story/costumes`): each costume of the treatment becomes a picture, shown with `GET .../story/costumes/{file}` (`file` is the `reference` of the costume in the
treatment). The server reuses what it made before; it only redraws a costume when the member's picture or the clothes changed. `warnings` names the members that have no picture yet.

Show the cast and the costumes in one grid and one **Approve** button (`POST .../story/cast/approve`); it answers `422`, naming what is missing, until every member and costume has a picture
(`samples/story-costumes.json`). Any later change takes the approval back (`cast_approved: false`).

## 4. The voices

`POST .../story/voices` gives each member who speaks a voice (needs the approved beats); `GET .../story/voices` and `PUT .../story/voices` `{voices: {"<member>": {voice, speaker?}}}` read and change them
(`samples/story-voices.json`).

| What | Where |
|---|---|
| One row per member: name, gender, **the voice they have** (`voice.voice`, `label`) | `members[]` |
| A **play** button with the member's first line | `POST /api/tts/preview` with `{text: member.sample, voice: member.voice.voice, speaker}` (the route that already plays a voice) |
| The **choices** for a member, apart by gender | `offered.female`, `offered.male`, `offered.unspecified`: show those of the member's gender first, then the *unspecified* ones, and say the card does not give a gender |
| A member with **no voice** of the language installed | `missing[]` + `install[]`: each entry is a voice of the catalog with `install` = the request that installs it (`POST /api/downloads {"id": ...}`). A button **Install this voice** that sends it |
| What was chosen and why | `notes[]` |

The server never guesses a gender from a name. While a speaker has no voice the film cannot be made.

## 5. The prompts of each shot

`POST .../story/prompts` `{only_missing?, only_review?}` writes them for the shots (`shots[].scene` is the key into `prompts`): `image_prompt`, `video_prompt`, `camera`, `shot_size`, `cast`, `by`
(`director`, `fallback`, `user`) and `review`. Edit one with `PUT .../story/prompts/{scene}`, or ask for another with `POST .../story/prompts/{scene}/rewrite` `{instruction}` ("closer on her face").
Show a shot with `by: fallback` or a `review` with a badge and offer **Write again** (`only_review`). A shot where someone speaks is never wide: the server refuses it, you need not.

## 6. The score

`POST .../story/score`: **Generate music** `{generate: true}` / **Use a song** `{project, track, variant?}` / **Use a file** `{file}` (a music file already in the project's sources) / **No music** `{none: true}`.

- A generated score is a track of the project `score.project` and its run is `score.run_id`: link to the run. The film uses the song when the run has ended.
- **Without a music engine the server does not fail**: `score.left` says why (`samples/story-score-left-out.json`). Show it as a note ("no music engine here: the film will be made without music") and let the person go on.

## 7. Make the film

`POST .../story/project` `{dry_run?, subtitles?, lipsync?, speech?, image_model?, retouch_engine?}`: checkboxes **Subtitles** and **Lip sync (experimental)** and a choice **Who speaks**: `voices` (the voices of the cast, the default) or `model` (the video model, LTX 2.3: slower, with its own voice and mouth; with it the voices step is not needed and Lip sync is disabled), and the image model / editing engine pickers the
videoclip already has (`image_models` of `GET /api/generation/options`). Use `dry_run: true` first and enable **Make the film** only when it answers `200`; the answer has the scenes, the seconds,
`warnings` (an editing model that takes one reference leaves out the other person in a shot; a shot with two speakers, a second face on screen or a close-up is left without lip sync; the score that was left out) and `shots`
(`samples/story-film.json`).

The project is then an ordinary video project: **run it** as always (`POST /api/projects/{id}/runs`); its scenes have `lines` (the dialogue) and a `retouch` picture. The definition the project had is kept
as a version (the editor's history).

### Update 2026-12-16: the model can say the lines (`speech: "model"`)

Added after the first real film (the Piper voices were cold and the lip sync showed). What the dashboards add, in section 7 only; nothing else of the story flow changes:

- A choice **Who speaks** next to the checkboxes: **The cast's voices** (`speech: "voices"`, the default) and **The video model (slower, more natural)** (`speech: "model"`). With the second: disable **Lip sync** (the server ignores it and says so in `warnings`), and the voices step is not needed to make the film. `next` of the story view still asks for voices until they are chosen: do not hold the **Make the film** button on that when the model speaks.
- It needs LTX 2.3 installed (`422` with its name when it is not; `GET /api/generation/options` already says what is installed) and it is **slow**: about 45 s of the card for each second of film (measured: 77.6 s of film, 14 clips, 61 min on an RTX 5060 Ti). Show that estimate next to the choice and on the run; the answer of the dry run has the `seconds`.
- The answer's `shots` now has one entry per clip (`b01-1`, `b01-2`: a long line is cut at its pauses), so a list of shots may have more rows than beats.
- Known limits to show as a note, not to fix: the clip of a line has one speaker; faces drift a little in some clips, the same action may repeat and the speaker may look toward the other person (the director's prompts, to be tuned later).

### Update 2026-12-16 (2): the story travels in the project package

The package export (`GET /api/projects/{id}/export?format=zip`) now carries `story/` and the import gives the story back: after importing a film package, `GET .../story` answers the story at the step it was. In the
importer's preview (`POST /api/import/package/preview`) a package with a story has `story: {cast, beats, treatment_approved, beats_approved, cast_approved, score, missing_voices}`: show "this package brings a story"
with the cast and the voices that are missing here; a story that cannot be read is in `problems` (the project is made without it). A dataset cannot carry a story (the note is in `X-Export-Notes`).

## What each dashboard does

- **The full dashboard**: all the steps, in a wizard whose current step is `next`.
- **The video dashboard**: the same steps, with the step list at the side and the film's preview; it may hide the cast's `reference_prompt`, `model` and `seed` choices behind "advanced".

Both need the texts in **Spanish and English** (the server's messages are English; the screens are yours).
